package usecase

import (
	"context"
	"errors"
	"fmt"
	"remember/internal/cache"
	"remember/internal/domain"
	usecaseMock "remember/internal/usecase/mock"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	logkitMock "github.com/wahrwelt-kit/go-logkit/mock"
	"golang.org/x/crypto/bcrypt"
)

type userUsecaseTestDeps struct {
	repoMock        *usecaseMock.MockUserRepository
	cacheMock       *usecaseMock.MockCache
	publisherMock   *usecaseMock.MockEventPublisher
	invalidatorMock *usecaseMock.MockInvalidator
	loggerMock      *logkitMock.MockLogger
}

func newUserUsecaseDeps(t *testing.T) userUsecaseTestDeps {
	t.Helper()
	t.Parallel()

	repoMock := usecaseMock.NewMockUserRepository(t)
	cacheMock := usecaseMock.NewMockCache(t)
	publisherMock := usecaseMock.NewMockEventPublisher(t)
	invalidatorMock := usecaseMock.NewMockInvalidator(t)
	loggerMock := logkitMock.NewMockLogger(t)

	return userUsecaseTestDeps{
		repoMock:        repoMock,
		cacheMock:       cacheMock,
		publisherMock:   publisherMock,
		invalidatorMock: invalidatorMock,
		loggerMock:      loggerMock,
	}
}

func (d *userUsecaseTestDeps) createUseCase() *userUsecase {
	return NewUserUsecase(
		d.repoMock,
		d.publisherMock,
		d.cacheMock,
		d.invalidatorMock,
		d.loggerMock,
	)
}

func TestUserUsecase_CreateUser_Success(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	var createdUser *domain.User
	d.repoMock.EXPECT().
		Create(ctx, mock.MatchedBy(func(u *domain.User) bool {
			return u != nil &&
				u.Username == "testuser" &&
				u.Email == "test@example.com" &&
				u.PasswordHash != "" &&
				u.PasswordHash != "Password1!" &&
				!u.CreatedAt.IsZero() &&
				!u.UpdatedAt.IsZero()
		})).
		Run(func(ctx context.Context, u *domain.User) {
			createdUser = u
		}).
		Return(nil)

	d.cacheMock.EXPECT().
		Set(ctx, mock.AnythingOfType("string"), mock.Anything, cacheTTL).
		Return(nil).
		Twice()

	d.publisherMock.EXPECT().
		Publish(ctx, "user_events", mock.Anything).
		Return(nil)

	err := d.createUseCase().CreateUser(ctx, "testuser", "test@example.com", "Password1!")
	require.NoError(t, err)

	require.NotNil(t, createdUser)
	require.NoError(t, bcrypt.CompareHashAndPassword(
		[]byte(createdUser.PasswordHash),
		[]byte("Password1!"),
	))
}

func TestUserUsecase_CreateUser_InvalidEmail(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	err := d.createUseCase().CreateUser(ctx, "testuser", "hz-ne-pridumal", "Password1!")

	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid email")

	d.repoMock.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	d.cacheMock.AssertNotCalled(t, "Set", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	d.publisherMock.AssertNotCalled(t, "Publish", mock.Anything, mock.Anything, mock.Anything)
	d.invalidatorMock.AssertNotCalled(t, "Enqueue", mock.Anything)
}

func TestUserUsecase_CreateUser_RepoError(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	d.repoMock.EXPECT().
		Create(ctx, mock.Anything).
		Return(errors.New("repo error"))

	err := d.createUseCase().CreateUser(ctx, "testuser", "test@example.com", "Password1!")

	require.Error(t, err)
	require.Contains(t, err.Error(), "repo error")

	d.cacheMock.AssertNotCalled(t, "Set", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	d.publisherMock.AssertNotCalled(t, "Publish", mock.Anything, mock.Anything, mock.Anything)
	d.invalidatorMock.AssertNotCalled(t, "Enqueue", mock.Anything)
}

func TestUserUsecase_CreateUser_CacheError_DoesNotFail(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	d.repoMock.EXPECT().
		Create(ctx, mock.Anything).
		Return(nil)

	d.cacheMock.EXPECT().
		Set(ctx, mock.Anything, mock.Anything, cacheTTL).
		Return(errors.New("cache error")).
		Twice()

	d.loggerMock.EXPECT().
		Error("user usecase - create user - cache set", mock.Anything).
		Return().
		Twice()

	d.publisherMock.EXPECT().
		Publish(ctx, "user_events", mock.Anything).
		Return(nil)

	err := d.createUseCase().CreateUser(ctx, "testuser", "test@example.com", "Password1!")
	require.NoError(t, err)
}

func TestUserUsecase_CreateUser_PublishError_DoesNotFail(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	d.repoMock.EXPECT().
		Create(ctx, mock.Anything).
		Return(nil)

	d.cacheMock.EXPECT().
		Set(ctx, mock.Anything, mock.Anything, cacheTTL).
		Return(nil).
		Twice()

	d.publisherMock.EXPECT().
		Publish(ctx, "user_events", mock.Anything).
		Return(errors.New("publish error"))

	d.loggerMock.EXPECT().
		Error("user usecase - create user - publish event", mock.Anything).
		Return()

	err := d.createUseCase().CreateUser(ctx, "testuser", "test@example.com", "Password1!")
	require.NoError(t, err)
}

func TestUserUsecase_GetUserByID_CacheHit(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	id := uuid.New()
	expectedUser := &domain.User{
		ID:       id,
		Username: "testuser",
		Email:    "test@example.com",
	}

	d.cacheMock.EXPECT().
		Get(ctx, mock.Anything, mock.Anything).
		Run(func(ctx context.Context, key string, dest any) {
			userPtr := dest.(*domain.User)
			*userPtr = *expectedUser
		}).
		Return(nil)

	user, err := d.createUseCase().GetUserByID(ctx, id)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, id, user.ID)

	d.repoMock.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
	d.cacheMock.AssertNotCalled(t, "Set", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestUserUsecase_GetUserByID_CacheMiss_LoadsRepoAndSetsCache(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	id := uuid.New()
	expectedUser := &domain.User{
		ID:       id,
		Username: "testuser",
		Email:    "test@example.com",
	}

	d.cacheMock.EXPECT().
		Get(ctx, mock.Anything, mock.Anything).
		Return(cache.ErrCacheMiss).
		Twice()

	d.repoMock.EXPECT().
		GetByID(ctx, id).
		Return(expectedUser, nil)

	d.cacheMock.EXPECT().
		Set(ctx, mock.Anything, mock.Anything, cacheTTL).
		Return(nil)

	user, err := d.createUseCase().GetUserByID(ctx, id)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, expectedUser.ID, user.ID)
	require.Equal(t, expectedUser.Username, user.Username)
	require.Equal(t, expectedUser.Email, user.Email)
}

func TestUserUsecase_GetUserByID_RepoError(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	id := uuid.New()

	d.cacheMock.EXPECT().
		Get(ctx, mock.Anything, mock.Anything).
		Return(cache.ErrCacheMiss).
		Twice()

	d.repoMock.EXPECT().
		GetByID(ctx, id).
		Return(nil, errors.New("repo error"))

	user, err := d.createUseCase().GetUserByID(ctx, id)
	require.Error(t, err)
	require.Contains(t, err.Error(), "repo error")
	require.Nil(t, user)

	d.cacheMock.AssertNotCalled(t, "Set", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestUserUsecase_GetUserByID_Singleflight(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	id := uuid.New()
	key := fmt.Sprintf(userByIDKey, id.String())

	expectedUser := &domain.User{
		ID:       id,
		Username: "testuser",
		Email:    "test@example.com",
	}

	uc := d.createUseCase()

	const callers = 20

	var cached atomic.Bool

	d.cacheMock.EXPECT().
		Get(ctx, key, mock.Anything).
		RunAndReturn(func(ctx context.Context, key string, dest any) error {
			if cached.Load() {
				userPtr := dest.(*domain.User)
				*userPtr = *expectedUser
				return nil
			}
			return cache.ErrCacheMiss
		})

	d.cacheMock.EXPECT().
		Set(ctx, key, mock.Anything, cacheTTL).
		Run(func(ctx context.Context, key string, value any, ttl time.Duration) {
			cached.Store(true)
		}).
		Return(nil).
		Once()

	d.repoMock.EXPECT().
		GetByID(ctx, id).
		Run(func(ctx context.Context, id uuid.UUID) {
			time.Sleep(20 * time.Millisecond)
		}).
		Return(expectedUser, nil).
		Once()

	start := make(chan struct{})
	errCh := make(chan error, callers)

	var wg sync.WaitGroup
	wg.Add(callers)

	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()

			<-start

			user, err := uc.GetUserByID(ctx, id)
			if err != nil {
				errCh <- err
				return
			}

			if user.ID != expectedUser.ID {
				errCh <- fmt.Errorf("unexpected user id")
				return
			}
		}()
	}

	close(start)

	wg.Wait()
	close(errCh)

	for err := range errCh {
		require.NoError(t, err)
	}
}

func TestUserUsecase_GetUserByEmail_CacheHit(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	email := "test@example.com"

	expectedUser := domain.User{
		ID:       uuid.New(),
		Username: "testuser",
		Email:    email,
	}

	d.cacheMock.EXPECT().
		Get(ctx, mock.Anything, mock.Anything).
		Run(func(ctx context.Context, key string, dest any) {
			userPtr := dest.(*domain.User)
			*userPtr = expectedUser
		}).
		Return(nil)

	user, err := d.createUseCase().GetUserByEmail(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, expectedUser.ID, user.ID)
	require.Equal(t, expectedUser.Username, user.Username)
	require.Equal(t, expectedUser.Email, user.Email)

	d.repoMock.AssertNotCalled(t, "GetByEmail", mock.Anything, mock.Anything)
	d.cacheMock.AssertNotCalled(t, "Set", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestUserUsecase_GetUserByEmail_CacheMiss_LoadsRepoAndSetsCache(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	email := "test@example.com"

	expectedUser := domain.User{
		ID:       uuid.New(),
		Username: "testuser",
		Email:    email,
	}

	d.cacheMock.EXPECT().
		Get(ctx, mock.Anything, mock.Anything).
		Return(cache.ErrCacheMiss).
		Twice()

	d.repoMock.EXPECT().
		GetByEmail(ctx, email).
		Return(&expectedUser, nil)

	d.cacheMock.EXPECT().
		Set(ctx, mock.Anything, mock.Anything, cacheTTL).
		Return(nil)

	user, err := d.createUseCase().GetUserByEmail(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, expectedUser.ID, user.ID)
	require.Equal(t, expectedUser.Username, user.Username)
	require.Equal(t, expectedUser.Email, user.Email)
}

func TestUserUsecase_GetUserByEmail_RepoError(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	email := "test@example.com"

	d.cacheMock.EXPECT().
		Get(ctx, mock.Anything, mock.Anything).
		Return(cache.ErrCacheMiss).
		Twice()

	d.repoMock.EXPECT().
		GetByEmail(ctx, email).
		Return(nil, errors.New("repo error"))

	user, err := d.createUseCase().GetUserByEmail(ctx, email)
	require.Error(t, err)
	require.Contains(t, err.Error(), "repo error")
	require.Nil(t, user)

	d.cacheMock.AssertNotCalled(t, "Set", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestUserUsecase_GetUserByEmail_SingleFlight(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	email := "test@example.com"
	key := fmt.Sprintf(userByEmailKey, email)

	expectedUser := &domain.User{
		ID:       uuid.New(),
		Username: "testuser",
		Email:    email,
	}

	uc := d.createUseCase()

	const callers = 20

	var cached atomic.Bool

	d.cacheMock.EXPECT().
		Get(ctx, key, mock.Anything).
		RunAndReturn(func(ctx context.Context, key string, dest any) error {
			if cached.Load() {
				userPtr := dest.(*domain.User)
				*userPtr = *expectedUser
				return nil
			}
			return cache.ErrCacheMiss
		})

	d.cacheMock.EXPECT().
		Set(ctx, key, mock.Anything, cacheTTL).
		Run(func(ctx context.Context, key string, value any, ttl time.Duration) {
			cached.Store(true)
		}).
		Return(nil).
		Once()

	d.repoMock.EXPECT().
		GetByEmail(ctx, email).
		Run(func(ctx context.Context, email string) {
			time.Sleep(20 * time.Millisecond)
		}).
		Return(expectedUser, nil).
		Once()

	start := make(chan struct{})
	errCh := make(chan error, callers)

	var wg sync.WaitGroup
	wg.Add(callers)

	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()

			<-start

			user, err := uc.GetUserByEmail(ctx, email)
			if err != nil {
				errCh <- err
				return
			}

			if user.ID != expectedUser.ID {
				errCh <- fmt.Errorf("unexpected user email")
				return
			}
		}()
	}

	close(start)

	wg.Wait()
	close(errCh)

	for err := range errCh {
		require.NoError(t, err)
	}
}

func TestUserUsecase_UpdateUser_InvalidatesKeys(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	id := uuid.New()

	expectedUser := domain.User{
		ID:       id,
		Username: "testuser",
		Email:    "test@example.com",
	}

	updateUserCommand := UpdateUserCommand{
		ID:       id,
		Username: "testuser2",
		Email:    "test2@example.com",
		Password: "Password2!",
	}

	d.repoMock.EXPECT().
		GetByID(ctx, id).
		Return(&expectedUser, nil)

	d.repoMock.EXPECT().
		Update(ctx, mock.Anything).
		Return(nil)

	d.cacheMock.EXPECT().
		Del(ctx, fmt.Sprintf(userByIDKey, id)).
		Return(nil)

	d.cacheMock.EXPECT().
		Del(ctx, fmt.Sprintf(userByEmailKey, expectedUser.Email)).
		Return(nil)

	d.cacheMock.EXPECT().
		Del(ctx, fmt.Sprintf(userByEmailKey, updateUserCommand.Email)).
		Return(nil)

	err := d.createUseCase().UpdateUser(ctx, updateUserCommand)
	require.NoError(t, err)

	d.invalidatorMock.AssertNotCalled(t, "Enqueue", mock.Anything)
}

func TestUserUsecase_UpdateUser_InvalidatesKeys_WhenUserChanges(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	id := uuid.New()
	username := "testuser"
	usernameNew := "testuser2"
	email := "test@example.com"
	emailNew := "test2@example.com"

	expectedUser := domain.User{
		ID:       id,
		Username: username,
		Email:    email,
	}

	updateUserCommand := UpdateUserCommand{
		ID:       id,
		Username: usernameNew,
		Email:    emailNew,
		Password: "Password2!",
	}

	keyID := fmt.Sprintf(userByIDKey, id)
	keyOldEmail := fmt.Sprintf(userByEmailKey, email)
	keyNewEmail := fmt.Sprintf(userByEmailKey, emailNew)

	d.repoMock.EXPECT().
		GetByID(ctx, id).
		Return(&expectedUser, nil)

	d.repoMock.EXPECT().
		Update(ctx, mock.Anything).
		Return(nil)

	d.cacheMock.EXPECT().
		Del(ctx, keyID).
		Return(errors.New("cache error"))

	d.cacheMock.EXPECT().
		Del(ctx, keyNewEmail).
		Return(errors.New("cache error"))

	d.cacheMock.EXPECT().
		Del(ctx, keyOldEmail).
		Return(errors.New("cache error"))

	d.loggerMock.EXPECT().
		Error("user usecase - update user - cache del", mock.Anything).
		Return().
		Times(3)

	d.invalidatorMock.EXPECT().Enqueue(keyID).Return().Once()
	d.invalidatorMock.EXPECT().Enqueue(keyNewEmail).Return().Once()
	d.invalidatorMock.EXPECT().Enqueue(keyOldEmail).Return().Once()

	err := d.createUseCase().UpdateUser(ctx, updateUserCommand)
	require.NoError(t, err)
}

func TestUserUsecase_DeleteUser_DeletesAndInvalidatesKeys(t *testing.T) {
	ctx := context.Background()
	d := newUserUsecaseDeps(t)

	id := uuid.New()

	expectedUser := domain.User{
		ID:       id,
		Username: "testuser",
		Email:    "test@example.com",
	}

	d.repoMock.EXPECT().
		GetByID(ctx, id).
		Return(&expectedUser, nil)

	d.repoMock.EXPECT().
		Delete(ctx, id).
		Return(nil)

	d.cacheMock.EXPECT().
		Del(ctx, fmt.Sprintf(userByIDKey, id)).
		Return(nil)

	d.cacheMock.EXPECT().
		Del(ctx, fmt.Sprintf(userByEmailKey, expectedUser.Email)).
		Return(nil)

	err := d.createUseCase().DeleteUser(ctx, id)
	require.NoError(t, err)

	d.invalidatorMock.AssertNotCalled(t, "Enqueue", mock.Anything)
}

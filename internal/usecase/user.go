package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"remember/internal/cache"
	"remember/internal/domain"
	"remember/internal/repo"
	"remember/pkg/validator"
	"time"

	"github.com/google/uuid"
	"github.com/wahrwelt-kit/go-logkit"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/sync/singleflight"
)

const (
	userByIDKey    = "user:by:id:%s"
	userByEmailKey = "user:email:%s"
	cacheTTL       = 1 * time.Minute
)

type EventPublisher interface {
	Publish(ctx context.Context, channel string, message interface{}) error
}

type UserUsecase interface {
	CreateUser(ctx context.Context, username, email, password string) error
	GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	UpdateUser(ctx context.Context, cmd UpdateUserCommand) error
	DeleteUser(ctx context.Context, id uuid.UUID) error
}

type userUsecase struct {
	userRepo         repo.UserRepository
	eventPublisher   EventPublisher
	cache            cache.Cache
	cacheInvalidator cache.Invalidator
	logger           logkit.Logger
	sf               singleflight.Group
}

func NewUserUsecase(userRepo repo.UserRepository, eventPublisher EventPublisher, cache cache.Cache, cacheInvalidator cache.Invalidator, logger logkit.Logger) *userUsecase {
	return &userUsecase{
		userRepo:         userRepo,
		eventPublisher:   eventPublisher,
		cache:            cache,
		cacheInvalidator: cacheInvalidator,
		logger:           logger,
		sf:               singleflight.Group{},
	}
}

func (u *userUsecase) CreateUser(ctx context.Context, username, email, password string) error {
	if username == "" || email == "" || password == "" {
		return fmt.Errorf("user usecase - create user: username, email and password are required")
	}

	if !validator.ValidateEmail(email) {
		return fmt.Errorf("user usecase - create user: invalid email")
	}

	if !validator.ValidateUsername(username) {
		return fmt.Errorf("user usecase - create user: invalid username")
	}

	if !validator.ValidatePassword(password) {
		return fmt.Errorf("user usecase - create user: invalid password")
	}

	now := time.Now().UTC()

	user := &domain.User{
		ID:        uuid.New(),
		Username:  username,
		Email:     email,
		CreatedAt: now,
		UpdatedAt: now,
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("user usecase - create user: generate password hash: %w", err)
	}
	user.PasswordHash = string(hash)

	err = u.userRepo.Create(ctx, user)
	if err != nil {
		return fmt.Errorf("user usecase - create user - repository create: %w", err)
	}

	err = u.cache.Set(ctx, fmt.Sprintf(userByIDKey, user.ID.String()), user, cacheTTL)
	if err != nil {
		u.logger.Error("user usecase - create user - cache set", logkit.Fields{
			"error": err,
			"key":   fmt.Sprintf(userByIDKey, user.ID.String()),
		})
	}

	err = u.cache.Set(ctx, fmt.Sprintf(userByEmailKey, user.Email), user, cacheTTL)
	if err != nil {
		u.logger.Error("user usecase - create user - cache set", logkit.Fields{
			"error": err,
			"key":   fmt.Sprintf(userByEmailKey, user.Email),
		})
	}

	// Публикуем событие после успешного создания
	event := map[string]string{
		"event_type": "user_created",
		"username":   username,
		"email":      email,
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("user usecase - create user - marshal event: %w", err)
	}

	// мы не возвращаем ошибку, если Publish упал
	// Юзер уже создан в БД, поэтому ельзя откатывать бизнес-логику из-за того,
	// что отвалилась система аналитики/уведомлений
	if err := u.eventPublisher.Publish(ctx, "user_events", string(payload)); err != nil {
		u.logger.Error("user usecase - create user - publish event", logkit.Fields{
			"error": err,
		})
	}

	return nil
}

// я не буду в хелпер этот бойлерплейт выносить
func (u *userUsecase) GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	key := fmt.Sprintf(userByIDKey, id.String())

	var cachedUser domain.User
	err := u.cache.Get(ctx, key, &cachedUser)
	if err == nil {
		return &cachedUser, nil
	}

	if !errors.Is(err, cache.ErrCacheMiss) {
		u.logger.Error("user usecase - get user by id - cache get", logkit.Fields{
			"error": err,
			"key":   key,
		})
	}

	value, err, _ := u.sf.Do(key, func() (any, error) {
		var cachedUser domain.User
		err := u.cache.Get(ctx, key, &cachedUser)
		if err == nil {
			return &cachedUser, nil
		}

		if !errors.Is(err, cache.ErrCacheMiss) {
			u.logger.Error("user usecase - get user by id - cache get", logkit.Fields{
				"error": err,
				"key":   key,
			})
		}

		user, err := u.userRepo.GetByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("user usecase - get user by id - repository get by id: %w", err)
		}
		if err := u.cache.Set(ctx, key, user, cacheTTL); err != nil {
			u.logger.Error("user usecase - get user by id - cache set", logkit.Fields{
				"error": err,
				"key":   key,
			})
		}
		return user, nil
	})
	if err != nil {
		return nil, fmt.Errorf("user usecase - get user by id - singleflight do: %w", err)
	}
	user, ok := value.(*domain.User)
	if !ok {
		return nil, fmt.Errorf("user usecase - get user by id - invalid singleflight value type")
	}

	return user, nil
}

// same, что и в прошлом методе, только для email
func (u *userUsecase) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	key := fmt.Sprintf(userByEmailKey, email)

	var cachedUser domain.User
	err := u.cache.Get(ctx, key, &cachedUser)
	if err == nil {
		return &cachedUser, nil
	}

	if !errors.Is(err, cache.ErrCacheMiss) {
		u.logger.Error("user usecase - get user by email - cache get", logkit.Fields{
			"error": err,
			"key":   key,
		})
	}

	value, err, _ := u.sf.Do(key, func() (any, error) {
		var cachedUser domain.User
		err := u.cache.Get(ctx, key, &cachedUser)
		if err == nil {
			return &cachedUser, nil
		}

		if !errors.Is(err, cache.ErrCacheMiss) {
			u.logger.Error("user usecase - get user by email - cache get", logkit.Fields{
				"error": err,
				"key":   key,
			})
		}

		user, err := u.userRepo.GetByEmail(ctx, email)
		if err != nil {
			return nil, fmt.Errorf("user usecase - get user by email - repository get by email: %w", err)
		}

		if err := u.cache.Set(ctx, key, user, cacheTTL); err != nil {
			u.logger.Error("user usecase - get user by email - cache set", logkit.Fields{
				"error": err,
				"key":   key,
			})
		}

		return user, nil
	})
	if err != nil {
		return nil, fmt.Errorf("user usecase - get user by email - singleflight do: %w", err)
	}
	user, ok := value.(*domain.User)
	if !ok {
		return nil, fmt.Errorf("user usecase - get user by email - invalid singleflight value type")
	}

	return user, nil
}

type UpdateUserCommand struct {
	ID       uuid.UUID
	Username string
	Email    string
	Password string
}

func (u *userUsecase) UpdateUser(ctx context.Context, cmd UpdateUserCommand) error {
	user, err := u.userRepo.GetByID(ctx, cmd.ID)
	if err != nil {
		return err
	}
	if cmd.Username != "" {
		user.Username = cmd.Username
	}

	oldEmail := user.Email
	if cmd.Email != "" {
		user.Email = cmd.Email
	}

	if cmd.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(cmd.Password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("user usecase - update user - generate password hash: %w", err)
		}
		user.PasswordHash = string(hash)
	}

	if err = u.userRepo.Update(ctx, user); err != nil {
		return fmt.Errorf("user usecase - update user - repository update: %w", err)
	}

	keyID := fmt.Sprintf(userByIDKey, user.ID)

	err = u.cache.Del(ctx, keyID)
	if err != nil {
		u.logger.Error("user usecase - update user - cache del", logkit.Fields{
			"error": err,
			"key":   keyID,
		})
		u.cacheInvalidator.Enqueue(keyID)
	}

	keyNewEmail := fmt.Sprintf(userByEmailKey, user.Email)

	err = u.cache.Del(ctx, keyNewEmail)
	if err != nil {
		u.logger.Error("user usecase - update user - cache del", logkit.Fields{
			"error": err,
			"key":   keyNewEmail,
		})
		u.cacheInvalidator.Enqueue(keyNewEmail)
	}

	keyOldEmail := fmt.Sprintf(userByEmailKey, oldEmail)

	if oldEmail != user.Email {
		err = u.cache.Del(ctx, keyOldEmail)
		if err != nil {
			u.logger.Error("user usecase - update user - cache del", logkit.Fields{
				"error": err,
				"key":   keyOldEmail,
			})
			u.cacheInvalidator.Enqueue(keyOldEmail)
		}
	}

	return nil
}

func (u *userUsecase) DeleteUser(ctx context.Context, id uuid.UUID) error {
	user, err := u.userRepo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("user usecase - delete user - repository get by id: %w", err)
	}

	key := fmt.Sprintf(userByIDKey, id.String())

	err = u.userRepo.Delete(ctx, id)
	if err != nil {
		return fmt.Errorf("user usecase - delete user - repository delete: %w", err)
	}

	err = u.cache.Del(ctx, key)
	if err != nil {
		u.logger.Error("user usecase - delete user - cache del", logkit.Fields{
			"error": err,
			"id":    id.String(),
		})
		u.cacheInvalidator.Enqueue(key)
	}

	keyEmail := fmt.Sprintf(userByEmailKey, user.Email)

	err = u.cache.Del(ctx, keyEmail)
	if err != nil {
		u.logger.Error("user usecase - delete user - cache del", logkit.Fields{
			"error": err,
			"key":   keyEmail,
		})
		u.cacheInvalidator.Enqueue(keyEmail)
	}

	return nil
}

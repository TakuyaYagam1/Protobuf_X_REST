//go:build integration

package integrationtest

import (
	"context"
	"remember/internal/domain"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func createUser(t *testing.T) *domain.User {
	t.Helper()

	user := &domain.User{
		ID:           uuid.New(),
		Username:     "testuser",
		Email:        "test@example.com",
		PasswordHash: "password",
	}

	return user
}

func requireUserChangelogCount(t *testing.T, ctx context.Context, db *testContainerPostgres, userID uuid.UUID, expected int64) {
	t.Helper()

	var count int64
	err := db.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM user_changelog
		WHERE user_id = $1
	`, userID).Scan(&count)

	require.NoError(t, err)
	require.Equal(t, expected, count)
}

func requireUserChangelog(t *testing.T, ctx context.Context, db *testContainerPostgres, userID uuid.UUID, action domain.UserAction, expectedChanges string) {
	t.Helper()

	var changes string
	err := db.pool.QueryRow(ctx, `
		SELECT changes::text
		FROM user_changelog
		WHERE user_id = $1 AND action = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, userID, string(action)).Scan(&changes)

	require.NoError(t, err)
	require.JSONEq(t, expectedChanges, changes)
}

func TestUserRepo_Create(t *testing.T) {
	ctx := context.Background()
	db := setupPostgres(t)
	user := createUser(t)

	err := db.repo.Create(ctx, user)
	require.NoError(t, err)

	requireUserChangelogCount(t, ctx, db, user.ID, 1)
	requireUserChangelog(t, ctx, db, user.ID, domain.UserActionCreated, `{}`)
}

func TestUserRepo_CreateAndGetByID(t *testing.T) {
	ctx := context.Background()
	db := setupPostgres(t)
	createdUser := createUser(t)

	err := db.repo.Create(ctx, createdUser)
	require.NoError(t, err)

	gotUser, err := db.repo.GetByID(ctx, createdUser.ID)
	require.NoError(t, err)

	require.Equal(t, createdUser.ID, gotUser.ID)
	require.Equal(t, createdUser.Username, gotUser.Username)
	require.Equal(t, createdUser.Email, gotUser.Email)
	require.Equal(t, createdUser.PasswordHash, gotUser.PasswordHash)
}

func TestUserRepo_CreateAndGetByEmail(t *testing.T) {
	ctx := context.Background()
	db := setupPostgres(t)
	createdUser := createUser(t)

	err := db.repo.Create(ctx, createdUser)
	require.NoError(t, err)

	gotUser, err := db.repo.GetByEmail(ctx, createdUser.Email)
	require.NoError(t, err)
	require.Equal(t, createdUser.ID, gotUser.ID)
	require.Equal(t, createdUser.Username, gotUser.Username)
	require.Equal(t, createdUser.Email, gotUser.Email)
	require.Equal(t, createdUser.PasswordHash, gotUser.PasswordHash)
}

func TestUserRepo_Create_Update_GetByID(t *testing.T) {
	ctx := context.Background()
	db := setupPostgres(t)
	createdUser := createUser(t)

	err := db.repo.Create(ctx, createdUser)
	require.NoError(t, err)

	updatedUser := &domain.User{
		ID:           createdUser.ID,
		Username:     "testuser2",
		Email:        "test2@example.com",
		PasswordHash: "password2",
	}

	err = db.repo.Update(ctx, updatedUser)
	require.NoError(t, err)

	gotUser, err := db.repo.GetByID(ctx, updatedUser.ID)
	require.NoError(t, err)
	require.Equal(t, updatedUser.ID, gotUser.ID)
	require.Equal(t, updatedUser.Username, gotUser.Username)
	require.Equal(t, updatedUser.Email, gotUser.Email)
	require.Equal(t, updatedUser.PasswordHash, gotUser.PasswordHash)

	requireUserChangelogCount(t, ctx, db, updatedUser.ID, 2)
	requireUserChangelog(t, ctx, db, updatedUser.ID, domain.UserActionCreated, `{}`)
	requireUserChangelog(t, ctx, db, updatedUser.ID, domain.UserActionUpdated, `{
		"username": {
			"old": "testuser",
			"new": "testuser2"
		},
		"email": {
			"old": "test@example.com",
			"new": "test2@example.com"
		},
		"password_hash": {
			"old": "***",
			"new": "***"
		}
	}`)
}

func TestUserRepo_Create_Delete_GetByEmail(t *testing.T) {
	ctx := context.Background()
	db := setupPostgres(t)
	createdUser := createUser(t)

	err := db.repo.Create(ctx, createdUser)
	require.NoError(t, err)

	err = db.repo.Delete(ctx, createdUser.ID)
	require.NoError(t, err)

	_, err = db.repo.GetByEmail(ctx, createdUser.Email)
	require.Error(t, err)
	require.ErrorIs(t, err, domain.ErrUserNotFound)

	requireUserChangelogCount(t, ctx, db, createdUser.ID, 2)
	requireUserChangelog(t, ctx, db, createdUser.ID, domain.UserActionCreated, `{}`)
	requireUserChangelog(t, ctx, db, createdUser.ID, domain.UserActionDeleted, `{}`)
}

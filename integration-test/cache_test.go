//go:build integration

package integrationtest

import (
	"context"
	"errors"
	internalCache "remember/internal/cache"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type cacheUser struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"password_hash"`
}

func newCacheUser() *cacheUser {
	return &cacheUser{
		ID:           uuid.New(),
		Username:     "testuser",
		Email:        "test@example.com",
		PasswordHash: "password",
	}
}

func TestCache_Set_Get(t *testing.T) {
	ctx := context.Background()
	redis := setupCache(t)

	expectedUser := newCacheUser()
	key := "user:by:id:" + expectedUser.ID.String()

	err := redis.cache.Set(ctx, key, expectedUser, time.Minute)
	require.NoError(t, err)

	var gotUser cacheUser
	err = redis.cache.Get(ctx, key, &gotUser)
	require.NoError(t, err)

	require.Equal(t, expectedUser.ID, gotUser.ID)
	require.Equal(t, expectedUser.Username, gotUser.Username)
	require.Equal(t, expectedUser.Email, gotUser.Email)
	require.Equal(t, expectedUser.PasswordHash, gotUser.PasswordHash)
}

func TestCache_Get_Miss(t *testing.T) {
	ctx := context.Background()
	redis := setupCache(t)

	var gotUser cacheUser
	err := redis.cache.Get(ctx, "missing:key", &gotUser)

	require.ErrorIs(t, err, internalCache.ErrCacheMiss)
}

func TestCache_Del(t *testing.T) {
	ctx := context.Background()
	redis := setupCache(t)

	expectedUser := newCacheUser()
	key := "user:by:id:" + expectedUser.ID.String()

	err := redis.cache.Set(ctx, key, expectedUser, time.Minute)
	require.NoError(t, err)

	err = redis.cache.Del(ctx, key)
	require.NoError(t, err)

	var gotUser cacheUser
	err = redis.cache.Get(ctx, key, &gotUser)
	require.ErrorIs(t, err, internalCache.ErrCacheMiss)
}

func TestCache_TTL(t *testing.T) {
	ctx := context.Background()
	redis := setupCache(t)

	expectedUser := newCacheUser()
	key := "user:by:id:" + expectedUser.ID.String()

	err := redis.cache.Set(ctx, key, expectedUser, 50*time.Millisecond)
	require.NoError(t, err)

	var gotUser cacheUser
	err = redis.cache.Get(ctx, key, &gotUser)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		var expiredUser cacheUser
		err := redis.cache.Get(ctx, key, &expiredUser)
		return errors.Is(err, internalCache.ErrCacheMiss)
	}, 2*time.Second, 20*time.Millisecond)
}

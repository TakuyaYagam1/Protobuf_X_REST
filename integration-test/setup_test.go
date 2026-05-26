//go:build integration

package integrationtest

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"remember/internal/cache"
	"remember/internal/repo/persistent"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	redisContainer "github.com/testcontainers/testcontainers-go/modules/redis"
	tcnetwork "github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

type testContainerPostgres struct {
	pool *pgxpool.Pool
	repo *persistent.UserRepository
}

func setupPostgres(t *testing.T) *testContainerPostgres {
	t.Helper()

	ctx := context.Background()

	network, err := tcnetwork.New(ctx, tcnetwork.WithDriver("bridge"))
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, network.Remove(context.Background()))
	})

	container, err := postgres.Run(
		ctx,
		"postgres:18",
		postgres.WithDatabase("remember_test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		tcnetwork.WithNetwork([]string{"postgres"}, network),
		testcontainers.WithWaitStrategy(
			wait.ForListeningPort("5432/tcp").WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, container.Terminate(context.Background()))
	})

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	runLiquibase(ctx, t, network)

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)

	t.Cleanup(pool.Close)

	return &testContainerPostgres{
		pool: pool,
		repo: persistent.NewUserRepo(pool),
	}
}

func runLiquibase(ctx context.Context, t *testing.T, network *testcontainers.DockerNetwork) {
	t.Helper()

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		Started: true,
		ContainerRequest: testcontainers.ContainerRequest{
			Image: "liquibase/liquibase:4.31.0",
			Cmd: []string{
				"--search-path=/liquibase",
				"--url=jdbc:postgresql://postgres:5432/remember_test",
				"--username=test",
				"--password=test",
				"--changelog-file=changelog-master.xml",
				"update",
			},
			Files:    migrationFiles(t),
			Networks: []string{network.Name},
			WaitingFor: wait.ForExit().
				WithExitTimeout(60 * time.Second),
		},
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, container.Terminate(context.Background()))
	})

	state, err := container.State(ctx)
	require.NoError(t, err)

	if state.ExitCode != 0 {
		logs, err := container.Logs(ctx)
		require.NoError(t, err)
		defer logs.Close()

		output, err := io.ReadAll(logs)
		require.NoError(t, err)

		require.FailNow(t, fmt.Sprintf("liquibase exited with code %d", state.ExitCode), string(output))
	}
}

func migrationsPath(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)

	path, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", "migrations"))
	require.NoError(t, err)

	return path
}

func migrationFiles(t *testing.T) []testcontainers.ContainerFile {
	t.Helper()

	path := migrationsPath(t)
	entries, err := os.ReadDir(path)
	require.NoError(t, err)

	files := make([]testcontainers.ContainerFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		files = append(files, testcontainers.ContainerFile{
			HostFilePath:      filepath.Join(path, entry.Name()),
			ContainerFilePath: filepath.Join("/liquibase", entry.Name()),
			FileMode:          0o644,
		})
	}

	return files
}

type testContainerCache struct {
	client *redis.Client
	cache  cache.Cache
}

func setupCache(t *testing.T) *testContainerCache {
	t.Helper()

	ctx := context.Background()

	container, err := redisContainer.Run(
		ctx,
		"redis:latest",
	)
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, container.Terminate(context.Background()))
	})

	addr, err := container.ConnectionString(ctx)
	require.NoError(t, err)

	opts, err := redis.ParseURL(addr)
	require.NoError(t, err)

	client := redis.NewClient(opts)

	err = client.Ping(ctx).Err()
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, client.Close())
	})

	return &testContainerCache{
		client: client,
		cache:  cache.NewCache(client),
	}
}

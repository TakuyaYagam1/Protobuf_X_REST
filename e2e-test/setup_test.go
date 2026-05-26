//go:build e2e

package e2etest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"remember/config"
	"remember/internal/app"
	"remember/internal/repo/persistent"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	redisContainer "github.com/testcontainers/testcontainers-go/modules/redis"
	tcnetwork "github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/wahrwelt-kit/go-logkit"
)

type e2eEnv struct {
	baseURL  string
	wsURL    string
	userRepo *persistent.UserRepository
}

func setupE2E(t *testing.T) *e2eEnv {
	t.Helper()

	ctx := context.Background()

	network, err := tcnetwork.New(ctx, tcnetwork.WithDriver("bridge"))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, network.Remove(context.Background()))
	})

	postgresContainer, err := postgres.Run(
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
		require.NoError(t, postgresContainer.Terminate(context.Background()))
	})

	dbDSN, err := postgresContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	runE2ELiquibase(ctx, t, network)

	dbPool, err := pgxpool.New(ctx, dbDSN)
	require.NoError(t, err)
	t.Cleanup(dbPool.Close)

	redisContainer, err := redisContainer.Run(ctx, "redis:7-alpine")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, redisContainer.Terminate(context.Background()))
	})

	redisURL, err := redisContainer.ConnectionString(ctx)
	require.NoError(t, err)

	redisOpts, err := redis.ParseURL(redisURL)
	require.NoError(t, err)

	redisClient := redis.NewClient(redisOpts)
	require.NoError(t, redisClient.Ping(ctx).Err())
	t.Cleanup(func() {
		require.NoError(t, redisClient.Close())
	})

	port := freeTCPPort(t)
	cfg := &config.Config{
		HTTP: config.HTTP{
			Port:            port,
			ReadTimeout:     5 * time.Second,
			WriteTimeout:    5 * time.Second,
			ShutdownTimeout: 5 * time.Second,
		},
		DB: config.DB{
			DSN:  dbDSN,
			Host: "127.0.0.1",
			Port: 5432,
			Name: "remember_test",
			User: "test",
			Pass: "test",
		},
		Redis: config.Redis{
			Addr: redisOpts.Addr,
			DB:   redisOpts.DB,
		},
	}

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	startE2EApp(t, cfg, baseURL)

	return &e2eEnv{
		baseURL:  baseURL,
		wsURL:    fmt.Sprintf("ws://127.0.0.1:%d/ws/events", port),
		userRepo: persistent.NewUserRepo(dbPool),
	}
}

func startE2EApp(t *testing.T, cfg *config.Config, baseURL string) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)

	go func() {
		errCh <- app.Run(ctx, cfg, logkit.Noop())
	}()

	healthClient := &http.Client{Timeout: 200 * time.Millisecond}
	require.Eventually(t, func() bool {
		select {
		case err := <-errCh:
			require.NoError(t, err)
			return false
		default:
		}

		resp, err := healthClient.Get(baseURL + "/health")
		if err != nil {
			return false
		}
		defer resp.Body.Close()

		return resp.StatusCode == http.StatusOK
	}, 10*time.Second, 100*time.Millisecond)

	t.Cleanup(func() {
		cancel()

		select {
		case err := <-errCh:
			if err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, context.Canceled) {
				require.NoError(t, err)
			}
		case <-time.After(5 * time.Second):
			require.Fail(t, "app did not stop after context cancellation")
		}
	})
}

func runE2ELiquibase(ctx context.Context, t *testing.T, network *testcontainers.DockerNetwork) {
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
			Files:    e2eMigrationFiles(t),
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

func e2eMigrationFiles(t *testing.T) []testcontainers.ContainerFile {
	t.Helper()

	migrationsDir := e2eMigrationsPath(t)
	entries, err := os.ReadDir(migrationsDir)
	require.NoError(t, err)

	files := make([]testcontainers.ContainerFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		files = append(files, testcontainers.ContainerFile{
			HostFilePath:      filepath.Join(migrationsDir, entry.Name()),
			ContainerFilePath: path.Join("/liquibase", entry.Name()),
			FileMode:          0o644,
		})
	}

	return files
}

func e2eMigrationsPath(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)

	migrationsDir, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", "migrations"))
	require.NoError(t, err)

	return migrationsDir
}

func freeTCPPort(t *testing.T) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	addr, ok := listener.Addr().(*net.TCPAddr)
	require.True(t, ok)

	return addr.Port
}

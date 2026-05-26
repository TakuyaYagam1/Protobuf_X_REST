package app

import (
	"context"
	"fmt"
	"net/http"
	"remember/config"
	"remember/internal/cache"
	"remember/internal/handler"
	"remember/internal/repo/persistent"
	"remember/internal/usecase"
	"remember/internal/websocket"
	"remember/pkg/postgres"
	redisPkg "remember/pkg/redis"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/oklog/run"
	gokitmw "github.com/wahrwelt-kit/go-httpkit/httputil/middleware"
	"github.com/wahrwelt-kit/go-logkit"
)

func Run(ctx context.Context, config *config.Config, logger logkit.Logger) error {
	db, err := postgres.New(ctx, config)
	if err != nil {
		return fmt.Errorf("app - postgres - new: %w", err)
	}
	defer db.Close()

	client, err := redisPkg.New(ctx, config)
	if err != nil {
		return fmt.Errorf("app - redis - new: %w", err)
	}
	defer func() {
		_ = client.Close()
	}()

	// redis pubsub
	redisPubSub := redisPkg.NewPubSub(client)
	cacheStorage := cache.NewCache(client)
	invalidator := cache.NewRetryInvalidator(cacheStorage, logger)

	// websocket
	websocketHub := websocket.NewHub()
	wsHandler := handler.NewWsHandler(websocketHub, logger)

	// Repositories
	userPostgresRepo := persistent.NewUserRepo(db)

	// Usecases
	userUsecase := usecase.NewUserUsecase(userPostgresRepo, redisPubSub, cacheStorage, invalidator, logger)

	// Handlers
	userHandler := handler.NewUserHandler(userUsecase)

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(cors.Default())
	router.Use(GinLoggerAdapter(gokitmw.Logger(logger, config.HTTP.TrustedProxyCIDRs)))

	handler.SetupRouter(router, userHandler, wsHandler)

	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", config.HTTP.Port),
		Handler:      router,
		ReadTimeout:  config.HTTP.ReadTimeout,
		WriteTimeout: config.HTTP.WriteTimeout,
	}

	var g run.Group

	g.Add(func() error {
		logger.Info("Starting HTTP server", map[string]any{"port": config.HTTP.Port})
		return server.ListenAndServe()
	}, func(err error) {
		logger.Info("Shutting down HTTP server")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), config.HTTP.ShutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.WithError(err).Error("Server forced to shutdown")
			_ = server.Close()
		}
	})

	ctx, cancel := context.WithCancel(ctx)
	g.Add(func() error {
		<-ctx.Done()
		return nil
	}, func(err error) {
		cancel()
	})

	g.Add(func() error {
		logger.Info("Starting Redis Subscriber for 'user_events'")

		// Подписываемся на канал
		msgCh := redisPubSub.Subscribe(ctx, "user_events")

		for {
			select {
			case <-ctx.Done():
				logger.Info("Stopping Redis Subscriber")
				return nil
			case msg, ok := <-msgCh:
				if !ok {
					return nil
				}
				logger.Info("Received EVENT from PubSub!", logkit.Fields{
					"channel":     msg.Channel,
					"payload":     msg.Payload,
					"received_at": time.Now().UTC(),
				})

				if err := websocketHub.Broadcast(ctx, []byte(msg.Payload)); err != nil {
					logger.WithError(err).Error("failed to broadcast event to websocket")
				}
			}
		}
	}, func(err error) {
		// Функция отмены ничего не делает, т.к. select завершится по ctx.Done()
	})

	g.Add(func() error {
		return invalidator.Run(ctx)
	}, func(err error) {
		cancel()
	})

	g.Add(func() error {
		return websocketHub.Run(ctx)
	}, func(err error) {
		cancel()
	})

	return g.Run()
}

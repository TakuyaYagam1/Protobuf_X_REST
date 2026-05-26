package main

import (
	"context"
	"os" // <-- Добавлен импорт os
	"remember/config"
	"remember/internal/app"

	"github.com/wahrwelt-kit/go-logkit"
)

func main() {
	logger, err := logkit.New(
		logkit.WithLevel(logkit.InfoLevel),
		logkit.WithOutput(logkit.ConsoleOutput),
		logkit.WithServiceName("remember"),
	)
	if err != nil {
		os.Exit(1)
	}

	config, err := config.Load()
	if err != nil {
		logger.Error("main - config - load", logkit.Fields{
			"error": err,
		})
		os.Exit(1)
	}

	if err := app.Run(context.Background(), config, logger); err != nil {
		logger.Error("main - app - run", logkit.Fields{
			"error": err,
		})
		os.Exit(1)
	}
}

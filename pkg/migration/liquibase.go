package migration

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"remember/config"
	"time"

	"github.com/wahrwelt-kit/go-logkit"
)

func RunMigration(ctx context.Context, config *config.Config, logger logkit.Logger) error {
	migrateCtx, cancel := context.WithTimeout(ctx, 1*time.Minute)
	defer cancel()

	changelogPath := "migrations/changelog-master.xml"

	jdbcURL := fmt.Sprintf("jdbc:postgresql://%s:%d/%s",
		config.DB.Host,
		config.DB.Port,
		config.DB.Name,
	)

	cmd := exec.CommandContext(migrateCtx, "liquibase",
		"--changelog-file="+changelogPath,
		"--url="+jdbcURL,
		"--username="+config.DB.User,
		"--password="+config.DB.Pass,
		"update",
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	logger.Info("Starting Liquibase database migrations...")

	err := cmd.Run()
	if err != nil {
		if migrateCtx.Err() == context.DeadlineExceeded {
			logger.Error("Liquibase migration timed out", logkit.Fields{
				"error": migrateCtx.Err(),
			})
			return fmt.Errorf("liquibase migration timed out: %w", migrateCtx.Err())
		}
		logger.Error("Liquibase migration execution failed", logkit.Fields{
			"error": err.Error(),
		})
		return fmt.Errorf("liquibase migration execution failed: %w", err)
	}

	logger.Info("Database migrations applied successfully!")
	return nil
}

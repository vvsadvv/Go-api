package db

import (
	"context"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"org-structure-api/internal/config"
)

func OpenPostgres(ctx context.Context, cfg config.Config) (*gorm.DB, error) {
	var lastErr error
	deadline := time.Now().Add(cfg.DBRetryTimeout)

	for {
		database, err := gorm.Open(postgres.Open(cfg.DatabaseDSN), &gorm.Config{})
		if err == nil {
			sqlDB, sqlErr := database.DB()
			if sqlErr == nil {
				sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
				sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
				sqlDB.SetConnMaxLifetime(30 * time.Minute)

				if pingErr := sqlDB.PingContext(ctx); pingErr == nil {
					return database, nil
				} else {
					lastErr = pingErr
				}
			} else {
				lastErr = sqlErr
			}
		} else {
			lastErr = err
		}

		if time.Now().After(deadline) {
			return nil, lastErr
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

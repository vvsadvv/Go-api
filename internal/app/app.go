package app

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"org-structure-api/internal/config"
	"org-structure-api/internal/db"
	"org-structure-api/internal/handler"
	"org-structure-api/internal/repository"
	"org-structure-api/internal/service"
)

type App struct {
	server *http.Server
	sqlDB  *sql.DB
}

func New(cfg config.Config, logger *slog.Logger) (*App, error) {
	database, err := db.OpenPostgres(context.Background(), cfg)
	if err != nil {
		return nil, err
	}

	sqlDB, err := database.DB()
	if err != nil {
		return nil, err
	}

	repo := repository.NewOrganizationRepository(database)
	svc := service.NewOrganizationService(repo)
	router := handler.NewRouter(logger, svc)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return &App{
		server: server,
		sqlDB:  sqlDB,
	}, nil
}

func (a *App) Run() error {
	return a.server.ListenAndServe()
}

func (a *App) Shutdown(ctx context.Context) error {
	if err := a.server.Shutdown(ctx); err != nil {
		return err
	}

	return a.sqlDB.Close()
}

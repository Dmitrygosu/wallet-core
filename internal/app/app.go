// Package app wires the service together and runs the HTTP server.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/auth"
	"github.com/Dmitrygosu/wallet-core/internal/bootstrap"
	"github.com/Dmitrygosu/wallet-core/internal/config"
	delivery "github.com/Dmitrygosu/wallet-core/internal/delivery/http"
)

const shutdownTimeout = 10 * time.Second

type App struct {
	cfg    *config.Config
	logger *zap.Logger
}

func New(cfg *config.Config, logger *zap.Logger) *App {
	return &App{cfg: cfg, logger: logger}
}

// Run serves HTTP until ctx is cancelled or SIGINT/SIGTERM arrives, then
// stops accepting connections and lets in-flight requests finish.
func (a *App) Run(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := bootstrap.InitDB(ctx, a.cfg)
	if err != nil {
		return fmt.Errorf("app: init db: %w", err)
	}
	defer pool.Close()

	if err := bootstrap.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("app: %w", err)
	}

	server := &http.Server{
		Addr:    ":" + a.cfg.HTTP.Port,
		Handler: a.router(pool),
		// Without a header timeout a slow client can hold connections forever (Slowloris).
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		a.logger.Info("Starting HTTP server", zap.String("addr", server.Addr))
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("app: http server: %w", err)
	case <-ctx.Done():
		a.logger.Info("Shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("app: shutdown: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("app: http server: %w", err)
	}
	return nil
}

func (a *App) router(pool *pgxpool.Pool) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery(), delivery.LoggerMiddleware(a.logger))

	delivery.RegisterHealthRoutes(router, pool)

	verifier := auth.NewVerifier([]byte(a.cfg.Auth.JWTSecret), a.cfg.Auth.Audience)
	delivery.NewHandler(walletservice.New(pool)).RegisterRoutes(router, delivery.AuthMiddleware(verifier))
	return router
}

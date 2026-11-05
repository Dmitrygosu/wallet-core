package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/auth"
	"github.com/Dmitrygosu/wallet-core/internal/bootstrap"
	"github.com/Dmitrygosu/wallet-core/internal/config"
	delivery "github.com/Dmitrygosu/wallet-core/internal/delivery/http"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type App struct {
	cfg        *config.Config
	logger     *zap.Logger
	httpServer *http.Server
	pgPool     *pgxpool.Pool
}

func New(cfg *config.Config, logger *zap.Logger) *App {
	return &App{
		cfg:    cfg,
		logger: logger,
	}
}

func (a *App) Run(ctx context.Context) error {
	pool, err := bootstrap.InitDB(ctx, a.cfg)
	if err != nil {
		return fmt.Errorf("app: init db: %w", err)
	}
	a.pgPool = pool
	defer pool.Close()

	if err := bootstrap.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("app: %w", err)
	}

	service := walletservice.New(pool)
	handler := delivery.NewHandler(service)
	verifier := auth.NewVerifier([]byte(a.cfg.Auth.JWTSecret), a.cfg.Auth.Audience)

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(delivery.LoggerMiddleware(a.logger))

	handler.RegisterRoutes(router, delivery.AuthMiddleware(verifier))

	a.httpServer = &http.Server{
		Addr:    ":" + a.cfg.HTTP.Port,
		Handler: router,
	}

	go func() {
		a.logger.Info("Starting HTTP server", zap.String("port", a.cfg.HTTP.Port))
		if err := a.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			a.logger.Fatal("HTTP server failed", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	
	select {
	case <-ctx.Done():
		a.logger.Info("Context cancelled")
	case sig := <-quit:
		a.logger.Info("Received signal", zap.String("signal", sig.String()))
	}

	a.logger.Info("Shutting down...")
	
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := a.httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server shutdown: %w", err)
	}

	return nil
}

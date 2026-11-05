package main

import (
	"context"
	"log"

	"github.com/Dmitrygosu/wallet-core/internal/app"
	"github.com/Dmitrygosu/wallet-core/internal/config"
	"github.com/Dmitrygosu/wallet-core/pkg/logger"
	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Config load failed: %v", err)
	}

	l := logger.New(cfg.Logger.Level)
	defer func() { _ = l.Sync() }()

	a := app.New(cfg, l)

	if err := a.Run(context.Background()); err != nil {
		l.Fatal("Application failed", zap.Error(err))
	}
}

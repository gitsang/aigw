package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gitsang/aigw/internal/config"
	"github.com/gitsang/aigw/internal/crypto"
	"github.com/gitsang/aigw/internal/lock"
	"github.com/gitsang/aigw/internal/migrate"
	"github.com/gitsang/aigw/internal/server"
	"github.com/gitsang/aigw/internal/store"
)

func main() {
	defaultConfigPath := os.Getenv("AIGW_CONFIG")
	if defaultConfigPath == "" {
		defaultConfigPath = "config/aigw.yaml"
	}
	configPath := flag.String("config", defaultConfigPath, "path to config file")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Error("load config", "error", err)
		os.Exit(1)
	}
	secretCipher, err := crypto.New(cfg.Security.EncryptionKey)
	if err != nil {
		log.Error("initialize encryption", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.Database.URL, cfg.Database.MaxConns, cfg.Database.MinConns, secretCipher)
	if err != nil {
		log.Error("connect database", "error", err)
		os.Exit(1)
	}
	defer st.Close()
	repos, err := store.NewMigrationRepositories(ctx, st)
	if err != nil {
		log.Error("initialize migration repositories", "error", err)
		os.Exit(1)
	}
	migrator := migrate.New(
		migrate.WithLogHandler(log.Handler()),
		migrate.WithRepositories(repos),
		migrate.WithLock(lock.NewPostgres(st.Pool())),
	)
	if cfg.Database.Migrate {
		if err := migrator.Migrate(ctx); err != nil {
			log.Error("migrate database", "error", err)
			os.Exit(1)
		}
		log.Info("database schema is up to date")
	} else {
		log.Warn("database migrations skipped: database.migrate is disabled")
	}

	srv := server.New(cfg, st, log, repos)
	if err := srv.ListenAndServe(ctx); err != nil {
		log.Error("http server", "error", err)
		os.Exit(1)
	}
	log.Info("shutdown complete")
}

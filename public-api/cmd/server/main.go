package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/99-backend-exercise/public-api/internal/client"
	"github.com/99-backend-exercise/public-api/internal/config"
	"github.com/99-backend-exercise/public-api/internal/handler"
	"github.com/99-backend-exercise/public-api/internal/service"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		slog.New(slog.NewTextHandler(os.Stdout, nil)).Error("failed to load configuration", slog.String("error", err.Error()))
		return err
	}

	logLevel := slog.LevelInfo
	if cfg.Debug {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel}))

	httpClient := client.NewHTTPClient(cfg.HTTPTimeout)
	listingClient := client.NewHTTPListingClient(cfg.ListingServiceURL, httpClient)
	userClient := client.NewHTTPUserClient(cfg.UserServiceURL, httpClient)

	publicSvc := service.NewPublicService(listingClient, userClient, logger)
	e := handler.NewServer(publicSvc, logger, cfg.Debug)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           e,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting public api",
			slog.Int("port", cfg.Port),
			slog.String("listing_service_url", cfg.ListingServiceURL),
			slog.String("user_service_url", cfg.UserServiceURL),
			slog.Duration("http_timeout", cfg.HTTPTimeout),
			slog.Bool("debug", cfg.Debug),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		logger.Error("server error", slog.String("error", err.Error()))
		return err
	case <-ctx.Done():
		logger.Info("shutting down public api")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", slog.String("error", err.Error()))
		return err
	}
	logger.Info("public api stopped cleanly")
	return nil
}

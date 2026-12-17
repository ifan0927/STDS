// Command server runs the STDS backend.
//
// Configuration comes from the environment (see .env.example):
//
//	APP_ENV                 development, test, or production (default production)
//	APP_BASE_URL            public URL of the frontend, e.g. http://localhost:4200
//	DATABASE_URL            PostgreSQL connection string
//	PORT                    listen port (default 8080)
//	GOOGLE_CLIENT_ID        OAuth client
//	GOOGLE_CLIENT_SECRET    OAuth client secret
//	GOOGLE_ALLOWED_DOMAINS  comma-separated Workspace domains allowed to log in
//	BOOTSTRAP_ADMIN_EMAILS  comma-separated emails; the first of them to log in becomes admin, once ever
//	TOKEN_ENCRYPTION_KEY    base64 32-byte key for stored refresh tokens
//	AUTH_TEST_LOGIN         "true" enables the test login double (testlogin builds, non-production only)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	platformapi "stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/google"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/platform/infrastructure/secretbox"
	"stds/backend/internal/server"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	appEnv := envOr("APP_ENV", "production")
	testLogin := os.Getenv("AUTH_TEST_LOGIN") == "true"
	if err := server.CheckTestLogin(appEnv, testLogin); err != nil {
		return err
	}
	baseURL := strings.TrimRight(os.Getenv("APP_BASE_URL"), "/")
	allowed := splitList(os.Getenv("GOOGLE_ALLOWED_DOMAINS"))
	if err := require(map[string]string{
		"APP_BASE_URL": baseURL, "DATABASE_URL": os.Getenv("DATABASE_URL"),
		"GOOGLE_CLIENT_ID": os.Getenv("GOOGLE_CLIENT_ID"), "GOOGLE_CLIENT_SECRET": os.Getenv("GOOGLE_CLIENT_SECRET"),
		"GOOGLE_ALLOWED_DOMAINS": strings.Join(allowed, ","), "TOKEN_ENCRYPTION_KEY": os.Getenv("TOKEN_ENCRYPTION_KEY"),
	}); err != nil {
		return err
	}

	box, err := secretbox.FromBase64(os.Getenv("TOKEN_ENCRYPTION_KEY"))
	if err != nil {
		return fmt.Errorf("TOKEN_ENCRYPTION_KEY: %w", err)
	}
	pool, err := postgres.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	provider, err := google.New(ctx, google.Config{
		ClientID:       os.Getenv("GOOGLE_CLIENT_ID"),
		ClientSecret:   os.Getenv("GOOGLE_CLIENT_SECRET"),
		RedirectURL:    baseURL + "/auth/callback",
		AllowedDomains: allowed,
	})
	if err != nil {
		return err
	}

	deps := &usecase.Deps{Tx: postgres.TxRunner{Pool: pool}, Audit: postgres.AuditWriter{Pool: pool}, Clock: time.Now}
	handler, err := server.New(server.Config{
		Logger:      logger,
		Deps:        deps,
		Idempotency: postgres.IdempotencyStore{Pool: pool},
		Ready:       pool.Ping,
		Auth: &platformapi.Auth{
			Config: platformapi.AuthConfig{
				BaseURL:         baseURL,
				AllowedDomains:  allowed,
				BootstrapAdmins: splitList(os.Getenv("BOOTSTRAP_ADMIN_EMAILS")),
			},
			Provider: provider,
			Store:    postgres.AuthStore{Pool: pool, Box: box},
			Tx:       deps.Tx,
			Audit:    deps.Audit,
			Clock:    time.Now,
			Logger:   logger,
		},
		TestLogin: testLogin,
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.Info("listening", "addr", srv.Addr, "app_env", appEnv, "test_login", testLogin)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func require(vars map[string]string) error {
	var missing []string
	for k, v := range vars {
		if v == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return errors.New("missing environment variables: " + strings.Join(missing, ", "))
	}
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

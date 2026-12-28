// Command server runs the STDS backend.
//
// Configuration comes from the environment (see .env.example):
//
//	APP_ENV                 development, test, or production (default production)
//	APP_BASE_URL            public URL of the frontend, e.g. http://localhost:4200
//	DATABASE_URL            PostgreSQL connection string
//	PORT                    listen port (default 8080)
//	LISTEN_HOST             listen address, e.g. 127.0.0.1 (default: all interfaces)
//	GOOGLE_CLIENT_ID        OAuth client
//	GOOGLE_CLIENT_SECRET    OAuth client secret
//	GOOGLE_ALLOWED_DOMAINS  comma-separated Workspace domains allowed to log in
//	BOOTSTRAP_ADMIN_EMAILS  comma-separated emails; the first of them to log in becomes admin, once ever
//	TOKEN_ENCRYPTION_KEY    base64 32-byte key for stored refresh tokens
//	IDENTITY_ENCRYPTION_KEY base64 32-byte key for stored identity numbers
//	IDENTITY_LOOKUP_KEY     base64 32-byte key for identity number lookups (all three keys must differ)
//	AUTH_TEST_LOGIN         "true" enables the test login double (testlogin builds, non-production only)
//	STATIC_DIR              built frontend to serve (optional; e.g. frontend/dist/stds/browser)
//
// With the test login double enabled, the Google settings may be left out
// together: the server then runs without Google login (end-to-end tests).
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	leasingpg "stds/backend/internal/leasing/infrastructure/postgres"
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/google"
	"stds/backend/internal/platform/infrastructure/postgres"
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
	baseURL := strings.TrimRight(os.Getenv("APP_BASE_URL"), "/")
	allowed := splitList(os.Getenv("GOOGLE_ALLOWED_DOMAINS"))
	clientID, clientSecret := os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET")
	required := map[string]string{
		"APP_BASE_URL": baseURL, "DATABASE_URL": os.Getenv("DATABASE_URL"),
		"GOOGLE_ALLOWED_DOMAINS": strings.Join(allowed, ","),
	}
	// Google is required unless only the test login double is used; server.New
	// allows that only in testlogin builds with APP_ENV development or test.
	useGoogle := !testLogin || clientID != "" || clientSecret != ""
	if useGoogle {
		required["GOOGLE_CLIENT_ID"], required["GOOGLE_CLIENT_SECRET"] = clientID, clientSecret
	}
	if err := require(required); err != nil {
		return err
	}

	box, identityNumbers, err := loadProtectors()
	if err != nil {
		return err
	}
	pool, err := postgres.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	var provider platformapp.IdentityProvider // nil: no Google login
	if useGoogle {
		if provider, err = google.New(ctx, google.Config{
			ClientID:       clientID,
			ClientSecret:   clientSecret,
			RedirectURL:    baseURL + "/auth/callback",
			AllowedDomains: allowed,
		}); err != nil {
			return err
		}
	}

	deps := usecase.NewDeps(postgres.TxRunner{Pool: pool}, postgres.AuditWriter{Pool: pool}, postgres.IdempotencyStore{}, time.Now)
	handler, err := server.New(server.Config{
		Logger:          logger,
		Deps:            deps,
		AllowedDomains:  allowed,
		Facilities:      leasingpg.FacilityStore{Pool: pool},
		Parties:         leasingpg.PartyStore{Pool: pool},
		IdentityNumbers: identityNumbers,
		Properties:      leasingpg.PropertyStore{Pool: pool},
		Rooms:           leasingpg.RoomStore{Pool: pool},
		Leases:          leasingpg.LeaseStore{Pool: pool},
		Users:           postgres.UserStore{Pool: pool},
		Ready:           pool.Ping,
		Login: &server.LoginConfig{
			BaseURL:         baseURL,
			BootstrapAdmins: splitList(os.Getenv("BOOTSTRAP_ADMIN_EMAILS")),
			Provider:        provider,
			Store:           postgres.AuthStore{Pool: pool, Box: box},
		},
		AppEnv:    appEnv,
		TestLogin: testLogin,
		StaticDir: os.Getenv("STATIC_DIR"),
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort(os.Getenv("LISTEN_HOST"), envOr("PORT", "8080")),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.Info("listening", "addr", srv.Addr, "app_env", appEnv, "test_login", testLogin, "google_login", useGoogle)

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

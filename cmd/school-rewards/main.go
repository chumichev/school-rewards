// Command school-rewards runs the whole app: API, embedded web UI and background jobs.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/chumichev/school-rewards/internal/api"
	"github.com/chumichev/school-rewards/internal/app"
	"github.com/chumichev/school-rewards/internal/clock"
	"github.com/chumichev/school-rewards/internal/config"
	"github.com/chumichev/school-rewards/internal/db"
	"github.com/chumichev/school-rewards/internal/push"
	"github.com/chumichev/school-rewards/internal/scheduler"
	"github.com/chumichev/school-rewards/internal/secrets"
	"github.com/chumichev/school-rewards/web"
)

// version is set at build time.
var version = "dev"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if len(os.Args) > 1 && os.Args[1] == "reset-password" {
		os.Exit(resetPassword(os.Args[2:]))
	}
	restart, err := run()
	if err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
	if restart {
		// Docker's restart policy brings the app back up with the restored data.
		slog.Info("exiting for restart")
		os.Exit(3)
	}
}

func run() (restart bool, err error) {
	slog.Info("starting school-rewards", "version", version)
	cfg, err := config.FromEnv()
	if err != nil {
		return false, err
	}
	for _, d := range []string{cfg.DataDir, filepath.Join(cfg.DataDir, "files"), filepath.Join(cfg.DataDir, "keys")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return false, err
		}
	}
	if applied, err := app.ApplyPendingRestore(cfg.DataDir); err != nil {
		return false, fmt.Errorf("restore from backup: %w", err)
	} else if applied {
		slog.Warn("data restored from backup; previous data kept in data/before-restore-*")
	}
	box, err := secrets.LoadOrCreate(filepath.Join(cfg.DataDir, "keys", "secret.key"))
	if err != nil {
		return false, err
	}
	database, err := db.Open(filepath.Join(cfg.DataDir, "app.db"))
	if err != nil {
		return false, err
	}
	defer database.Close()

	clk := clock.New(cfg.Location)
	a := app.New(database, clk, box, cfg.DataDir)
	a.Version = version
	a.PublicURL = cfg.PublicURL
	subscriber := "mailto:admin@localhost"
	if cfg.PublicURL != "" {
		subscriber = cfg.PublicURL
	}
	pushSvc, err := push.New(context.Background(), a, subscriber)
	if err != nil {
		return false, fmt.Errorf("push: %w", err)
	}
	a.Notifier = pushSvc
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.Restart = func() { restart = true; cancel() }

	scheduler.Start(ctx, time.Minute,
		scheduler.Job{Name: "cleanup", Run: a.CleanupExpired},
		scheduler.Job{Name: "backup", Run: a.BackupIfDue},
		scheduler.Job{Name: "digest", Run: a.DigestIfDue},
		scheduler.Job{Name: "year-reminder", Run: a.YearReminderIfDue},
	)

	srv := api.New(a, web.Dist(), cfg.PublicURL, cfg.TrustProxy, api.Services{Push: pushSvc})
	err = serve(ctx, cfg, srv)
	return restart, err
}

func serve(ctx context.Context, cfg *config.Config, h http.Handler) error {
	httpSrv := &http.Server{Addr: cfg.Addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 2)
	if cfg.TLSMode == "autocert" {
		m := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			HostPolicy: autocert.HostWhitelist(cfg.Domain),
			Cache:      autocert.DirCache(filepath.Join(cfg.DataDir, "keys", "acme")),
		}
		tlsSrv := &http.Server{Addr: ":443", Handler: h, ReadHeaderTimeout: 10 * time.Second,
			TLSConfig: &tls.Config{GetCertificate: m.GetCertificate, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1", "acme-tls/1"}}}
		// Port 80 answers ACME challenges and redirects everything else to HTTPS.
		httpSrv.Addr = ":80"
		httpSrv.Handler = m.HTTPHandler(nil)
		go func() { errc <- tlsSrv.ListenAndServeTLS("", "") }()
		defer shutdown(tlsSrv)
		slog.Info("listening", "https", cfg.Domain)
	}
	go func() { errc <- httpSrv.ListenAndServe() }()
	defer shutdown(httpSrv)
	slog.Info("listening", "addr", httpSrv.Addr)
	select {
	case <-ctx.Done():
		return nil
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func shutdown(s *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.Shutdown(ctx)
}

// healthcheck is used by the Docker HEALTHCHECK (distroless images have no curl).
// resetPassword prints a one-time password reset link. It is the way back in
// when the only admin has forgotten their password:
//
//	docker exec school-rewards /school-rewards reset-password you@example.com
//
// Without an e-mail it lists the accounts that sign in with a password.
func resetPassword(args []string) int {
	cfg, err := config.FromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	box, err := secrets.LoadOrCreate(filepath.Join(cfg.DataDir, "keys", "secret.key"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	database, err := db.Open(filepath.Join(cfg.DataDir, "app.db"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer database.Close()
	a := app.New(database, clock.New(cfg.Location), box, cfg.DataDir)
	ctx := context.Background()
	if len(args) != 1 {
		list, err := a.AdultAccounts(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("Использование: school-rewards reset-password <email>")
		fmt.Println("Учётные записи с паролем:")
		for _, u := range list {
			off := ""
			if u.Disabled {
				off = " (отключена)"
			}
			fmt.Printf("  %s  %s, %s%s\n", u.Email, u.Name, u.Role, off)
		}
		return 2
	}
	base := cfg.PublicURL
	if base == "" {
		base = "http://<адрес-приложения>"
	}
	link, err := a.EmergencyResetLink(ctx, args[0], base)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("Ссылка для нового пароля (одноразовая, действует 24 часа):")
	fmt.Println(link)
	return 0
}

func healthcheck() int {
	addr := os.Getenv("SR_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if addr[0] == ':' {
		addr = "127.0.0.1" + addr
	}
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + addr + "/api/health")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return 1
	}
	return 0
}

// Package app holds the domain logic: users and roles, catalogs with versions,
// grades and payouts with the edit window, audit log, analytics queries.
package app

import (
	"context"
	"database/sql"
	"time"

	"github.com/chumichev/school-rewards/internal/clock"
	"github.com/chumichev/school-rewards/internal/mailer"
	"github.com/chumichev/school-rewards/internal/secrets"
)

type App struct {
	DB      *sql.DB
	Clock   *clock.Clock
	Secrets *secrets.Box
	DataDir string

	// PublicURL is the external base URL used in e-mailed links (may be empty).
	PublicURL string
	// Version is the build version, recorded in backups.
	Version string
	// Notifier delivers push notifications; nil until push is configured.
	Notifier Notifier
	// Restart asks the process to restart (used after staging a restore).
	Restart func()

	// MailSender delivers e-mail; nil means real SMTP. Replaced in tests.
	MailSender func(context.Context, mailer.Config, mailer.Message) error
}

func New(db *sql.DB, c *clock.Clock, box *secrets.Box, dataDir string) *App {
	return &App{DB: db, Clock: c, Secrets: box, DataDir: dataDir}
}

// now returns the current instant formatted for storage.
func (a *App) now() string { return a.Clock.Now().UTC().Format(time.RFC3339) }

// tx runs fn inside a transaction.
func (a *App) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	t, err := a.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(t); err != nil {
		t.Rollback()
		return err
	}
	return t.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

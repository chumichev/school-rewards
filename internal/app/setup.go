package app

import (
	"context"
	"database/sql"
)

// NeedsSetup reports whether the first-run wizard must run (no users yet).
func (a *App) NeedsSetup(ctx context.Context) (bool, error) {
	var n int
	err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n == 0, err
}

type SetupInput struct {
	Admin struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	} `json:"admin"`
	Currency         string       `json:"currency"`
	CurrencyPosition string       `json:"currency_position"`
	Children         []NewChild   `json:"children"`
	Subjects         []NewSubject `json:"subjects"`
}

// Setup runs the first-run wizard (ТЗ §9): first admin, currency, children, subjects.
// It works only while there are no users and returns a session for the new admin.
func (a *App) Setup(ctx context.Context, in SetupInput, userAgent string) (*User, *Session, error) {
	var adminID int64
	var sess *Session
	err := a.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return Conflict("already_set_up", "Приложение уже настроено")
		}
		name, err := normName(in.Admin.Name)
		if err != nil {
			return err
		}
		email, err := normEmail(in.Admin.Email)
		if err != nil {
			return err
		}
		if email == nil {
			return Invalid("email_required", "Укажите почту админа")
		}
		if err := validPassword(in.Admin.Password); err != nil {
			return err
		}
		h, err := HashSecret(in.Admin.Password)
		if err != nil {
			return err
		}
		now := a.now()
		res, err := tx.ExecContext(ctx, `INSERT INTO users(role, name, email, password_hash, notify_email, created_at, updated_at) VALUES ('admin',?,?,?,1,?,?)`,
			name, email, h, now, now)
		if err != nil {
			return err
		}
		adminID, _ = res.LastInsertId()
		admin := &User{ID: adminID, Role: RoleAdmin, Name: name}
		if err := a.audit(ctx, tx, admin, "user", adminID, "create", 0, nil, map[string]any{"role": RoleAdmin, "name": name, "email": email, "setup": true}); err != nil {
			return err
		}

		g := DefaultGeneral()
		if in.Currency != "" {
			g.Currency = in.Currency
		}
		if in.CurrencyPosition != "" {
			g.CurrencyPosition = in.CurrencyPosition
		}
		if err := g.validate(); err != nil {
			return err
		}
		if err := a.putSetting(ctx, tx, "general", g); err != nil {
			return err
		}
		if err := a.seedCatalogs(ctx, tx, admin); err != nil {
			return err
		}
		for _, c := range in.Children {
			if _, err := a.createChildTx(ctx, tx, admin, c); err != nil {
				return err
			}
		}
		for _, s := range in.Subjects {
			if _, err := a.createSubjectTx(ctx, tx, admin, s); err != nil {
				return err
			}
		}
		sess, err = a.createSession(ctx, tx, adminID, userAgent)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	u, err := a.userByID(ctx, a.DB, adminID)
	return u, sess, err
}

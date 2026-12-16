package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

const (
	SessionTTL      = 30 * 24 * time.Hour
	maxFailedLogins = 5
	lockoutDuration = 15 * time.Minute
)

type Session struct {
	Token     string // raw token, only known right after login
	CSRF      string
	UserID    int64
	ExpiresAt time.Time
	// Renewed is set when the sliding expiry moved; the cookie should be re-issued.
	Renewed bool
}

var errBadLogin = &Error{KindUnauthorized, "bad_credentials", "Неверный логин или пароль"}

// Login checks an e-mail/login with a password or PIN and opens a session.
// After maxFailedLogins failures the account is locked for lockoutDuration (ТЗ §2, §9).
func (a *App) Login(ctx context.Context, ident, secret, userAgent string) (*User, *Session, error) {
	ident = strings.TrimSpace(ident)
	if ident == "" || secret == "" {
		return nil, nil, errBadLogin
	}
	u, err := scanUser(a.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE email = ?1 OR login = ?1`, ident))
	if errors.Is(err, sql.ErrNoRows) {
		// Spend comparable time so the response doesn't reveal whether the account exists.
		VerifySecret("$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g", secret)
		return nil, nil, errBadLogin
	}
	if err != nil {
		return nil, nil, err
	}
	now := a.Clock.Now().UTC()
	if u.lockedUntil.Valid {
		if until, err := time.Parse(time.RFC3339, u.lockedUntil.String); err == nil && now.Before(until) {
			return nil, nil, &Error{KindTooMany, "account_locked", "Слишком много неудачных попыток. Попробуйте через 15 минут"}
		}
	}
	ok := (u.passwordHash != "" && VerifySecret(u.passwordHash, secret)) ||
		(u.pinHash != "" && VerifySecret(u.pinHash, secret))
	if !ok || u.Disabled {
		if !ok {
			fails := u.failedLogins + 1
			var lock any
			if fails >= maxFailedLogins {
				lock = now.Add(lockoutDuration).Format(time.RFC3339)
				fails = 0
			}
			a.DB.ExecContext(ctx, `UPDATE users SET failed_logins=?, locked_until=? WHERE id=?`, fails, lock, u.ID)
		}
		return nil, nil, errBadLogin
	}
	if _, err := a.DB.ExecContext(ctx, `UPDATE users SET failed_logins=0, locked_until=NULL WHERE id=?`, u.ID); err != nil {
		return nil, nil, err
	}
	s, err := a.createSession(ctx, a.DB, u.ID, userAgent)
	if err != nil {
		return nil, nil, err
	}
	u, err = a.userByID(ctx, a.DB, u.ID)
	return u, s, err
}

func (a *App) createSession(ctx context.Context, ex execer, userID int64, userAgent string) (*Session, error) {
	tok, hash, err := randomToken()
	if err != nil {
		return nil, err
	}
	csrf, _, err := randomToken()
	if err != nil {
		return nil, err
	}
	now := a.Clock.Now().UTC()
	exp := now.Add(SessionTTL)
	if len(userAgent) > 200 {
		userAgent = userAgent[:200]
	}
	_, err = ex.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, csrf_token, created_at, expires_at, user_agent) VALUES (?,?,?,?,?,?)`,
		hash, userID, csrf, now.Format(time.RFC3339), exp.Format(time.RFC3339), userAgent)
	if err != nil {
		return nil, err
	}
	return &Session{Token: tok, CSRF: csrf, UserID: userID, ExpiresAt: exp}, nil
}

// SessionUser resolves a session token to its active user.
func (a *App) SessionUser(ctx context.Context, token string) (*User, *Session, error) {
	if token == "" {
		return nil, nil, nil
	}
	var s Session
	var exp string
	err := a.DB.QueryRowContext(ctx, `SELECT user_id, csrf_token, expires_at FROM sessions WHERE token_hash=?`, hashToken(token)).Scan(&s.UserID, &s.CSRF, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	s.ExpiresAt, _ = time.Parse(time.RFC3339, exp)
	if a.Clock.Now().After(s.ExpiresAt) {
		a.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, hashToken(token))
		return nil, nil, nil
	}
	u, err := a.userByID(ctx, a.DB, s.UserID)
	if err != nil {
		if _, ok := AsError(err); ok {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if u.Disabled {
		return nil, nil, nil
	}
	s.Token = token
	// Sliding expiry: active sessions are renewed at most once a day.
	now := a.Clock.Now().UTC()
	if s.ExpiresAt.Sub(now) < SessionTTL-24*time.Hour {
		s.ExpiresAt = now.Add(SessionTTL)
		if _, err := a.DB.ExecContext(ctx, `UPDATE sessions SET expires_at=? WHERE token_hash=?`, s.ExpiresAt.Format(time.RFC3339), hashToken(token)); err != nil {
			return nil, nil, err
		}
		s.Renewed = true
	}
	return u, &s, nil
}

func (a *App) Logout(ctx context.Context, token string) error {
	_, err := a.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, hashToken(token))
	return err
}

// CleanupExpired removes stale sessions and tokens; called by the scheduler.
func (a *App) CleanupExpired(ctx context.Context) error {
	now := a.now()
	for _, q := range []string{
		`DELETE FROM sessions WHERE expires_at < ?`,
		`DELETE FROM password_resets WHERE expires_at < ?`,
	} {
		if _, err := a.DB.ExecContext(ctx, q, now); err != nil {
			return err
		}
	}
	return nil
}

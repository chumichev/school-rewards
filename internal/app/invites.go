package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	InviteTTL = 7 * 24 * time.Hour
	ResetTTL  = 24 * time.Hour
)

type Invite struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	Role      string  `json:"role"`
	ChildIDs  []int64 `json:"child_ids"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt string  `json:"expires_at"`
	UsedAt    *string `json:"used_at"`
	RevokedAt *string `json:"revoked_at"`
	SentAt    *string `json:"sent_at"`
	Status    string  `json:"status"` // pending | used | revoked | expired
}

// InviteResult is returned to the admin; Link lets them pass the invite on by hand
// when SMTP isn't configured or the letter failed (ТЗ §8.2).
type InviteResult struct {
	Invite    *Invite `json:"invite"`
	Link      string  `json:"link"`
	Emailed   bool    `json:"emailed"`
	MailError string  `json:"mail_error,omitempty"`
}

type NewInvite struct {
	Name     string  `json:"name"`
	Email    string  `json:"email"`
	Role     string  `json:"role"`
	ChildIDs []int64 `json:"child_ids"`
}

var roleNames = map[string]string{RoleAdmin: "администратор", RoleParent: "родитель", RoleObserver: "наблюдатель", RoleChild: "ребёнок"}

func (a *App) CreateInvite(ctx context.Context, actor *User, in NewInvite, baseURL string) (*InviteResult, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	name, err := normName(in.Name)
	if err != nil {
		return nil, err
	}
	email, err := normEmail(in.Email)
	if err != nil {
		return nil, err
	}
	if email == nil {
		return nil, Invalid("email_required", "Укажите почту")
	}
	if !validRole(in.Role) {
		return nil, Invalid("bad_role", "Неизвестная роль")
	}
	if in.Role != RoleObserver {
		in.ChildIDs = nil
	}
	if in.ChildIDs == nil {
		in.ChildIDs = []int64{}
	}
	var taken bool
	a.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email=?)`, *email).Scan(&taken)
	if taken {
		return nil, Conflict("email_taken", "Пользователь с такой почтой уже есть")
	}
	for _, c := range in.ChildIDs {
		var role string
		if err := a.DB.QueryRowContext(ctx, `SELECT role FROM users WHERE id=?`, c).Scan(&role); err != nil || role != RoleChild {
			return nil, Invalid("bad_child", "Указан несуществующий ребёнок")
		}
	}
	tok, hash, err := randomToken()
	if err != nil {
		return nil, err
	}
	ids, _ := json.Marshal(in.ChildIDs)
	now := a.Clock.Now().UTC()
	var id int64
	err = a.tx(ctx, func(tx *sql.Tx) error {
		// A new invite to the same address replaces pending ones.
		if _, err := tx.ExecContext(ctx, `UPDATE invites SET revoked_at=? WHERE email=? AND used_at IS NULL AND revoked_at IS NULL`, now.Format(time.RFC3339), *email); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO invites(token_hash, name, email, role, child_ids, created_by, created_at, expires_at) VALUES (?,?,?,?,?,?,?,?)`,
			hash, name, *email, in.Role, string(ids), actor.ID, now.Format(time.RFC3339), now.Add(InviteTTL).Format(time.RFC3339))
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return a.audit(ctx, tx, actor, "invite", id, "create", 0, nil, map[string]any{"name": name, "email": *email, "role": in.Role, "child_ids": in.ChildIDs})
	})
	if err != nil {
		return nil, err
	}
	return a.deliverInvite(ctx, id, tok, baseURL)
}

func (a *App) deliverInvite(ctx context.Context, id int64, tok, baseURL string) (*InviteResult, error) {
	inv, err := a.getInvite(ctx, id)
	if err != nil {
		return nil, err
	}
	r := &InviteResult{Invite: inv, Link: baseURL + "/invite/" + tok}
	if a.MailConfigured(ctx) {
		text := fmt.Sprintf("Здравствуйте, %s!\n\nВас пригласили в семейное приложение учёта оценок. Роль: %s.\n\nЧтобы задать пароль и войти, откройте ссылку:\n%s\n\nСсылка действует 7 дней и сработает один раз.\n",
			inv.Name, roleNames[inv.Role], r.Link)
		if err := a.SendMail(ctx, inv.Email, "Приглашение в приложение «Оценки»", text); err != nil {
			r.MailError = err.Error()
			if e, ok := AsError(err); ok {
				r.MailError = e.Message
			}
		} else {
			r.Emailed = true
			a.DB.ExecContext(ctx, `UPDATE invites SET sent_at=? WHERE id=?`, a.now(), id)
			inv.SentAt = new(string)
			*inv.SentAt = a.now()
		}
	}
	return r, nil
}

func (a *App) getInvite(ctx context.Context, id int64) (*Invite, error) {
	return scanInvite(a.DB.QueryRowContext(ctx, `SELECT id, name, email, role, child_ids, created_at, expires_at, used_at, revoked_at, sent_at FROM invites WHERE id=?`, id), a.Clock.Now())
}

func scanInvite(sc interface{ Scan(...any) error }, now time.Time) (*Invite, error) {
	inv := &Invite{}
	var ids string
	err := sc.Scan(&inv.ID, &inv.Name, &inv.Email, &inv.Role, &ids, &inv.CreatedAt, &inv.ExpiresAt, &inv.UsedAt, &inv.RevokedAt, &inv.SentAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, NotFound("invite_not_found", "Приглашение не найдено")
	}
	if err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(ids), &inv.ChildIDs)
	exp, _ := time.Parse(time.RFC3339, inv.ExpiresAt)
	switch {
	case inv.UsedAt != nil:
		inv.Status = "used"
	case inv.RevokedAt != nil:
		inv.Status = "revoked"
	case now.After(exp):
		inv.Status = "expired"
	default:
		inv.Status = "pending"
	}
	return inv, nil
}

func (a *App) ListInvites(ctx context.Context, actor *User) ([]*Invite, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT id, name, email, role, child_ids, created_at, expires_at, used_at, revoked_at, sent_at FROM invites ORDER BY id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Invite{}
	for rows.Next() {
		inv, err := scanInvite(rows, a.Clock.Now())
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (a *App) RevokeInvite(ctx context.Context, actor *User, id int64) error {
	if !actor.IsAdmin() {
		return ErrForbidden
	}
	res, err := a.DB.ExecContext(ctx, `UPDATE invites SET revoked_at=? WHERE id=? AND used_at IS NULL AND revoked_at IS NULL`, a.now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotFound("invite_not_found", "Активное приглашение не найдено")
	}
	return a.audit(ctx, a.DB, actor, "invite", id, "update", 0, nil, map[string]any{"revoked": true})
}

// ResendInvite issues a fresh link (the old one stops working) with a new 7-day term.
func (a *App) ResendInvite(ctx context.Context, actor *User, id int64, baseURL string) (*InviteResult, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	inv, err := a.getInvite(ctx, id)
	if err != nil {
		return nil, err
	}
	if inv.Status == "used" {
		return nil, Conflict("invite_used", "Приглашение уже использовано")
	}
	tok, hash, err := randomToken()
	if err != nil {
		return nil, err
	}
	now := a.Clock.Now().UTC()
	if _, err := a.DB.ExecContext(ctx, `UPDATE invites SET token_hash=?, expires_at=?, revoked_at=NULL, sent_at=NULL WHERE id=?`,
		hash, now.Add(InviteTTL).Format(time.RFC3339), id); err != nil {
		return nil, err
	}
	a.audit(ctx, a.DB, actor, "invite", id, "update", 0, nil, map[string]any{"resent": true})
	return a.deliverInvite(ctx, id, tok, baseURL)
}

// InviteByToken shows the invite landing page what it needs (name, role).
func (a *App) InviteByToken(ctx context.Context, tok string) (*Invite, error) {
	inv, err := scanInvite(a.DB.QueryRowContext(ctx, `SELECT id, name, email, role, child_ids, created_at, expires_at, used_at, revoked_at, sent_at FROM invites WHERE token_hash=?`, hashToken(tok)), a.Clock.Now())
	if err != nil {
		return nil, err
	}
	if inv.Status != "pending" {
		return nil, Conflict("invite_"+inv.Status, "Ссылка-приглашение больше не действует. Попросите прислать новую")
	}
	return inv, nil
}

// AcceptInvite creates the account with the chosen password and signs the person in.
// The link works once (ТЗ §8.2).
func (a *App) AcceptInvite(ctx context.Context, tok, password, userAgent string) (*User, *Session, error) {
	if err := validPassword(password); err != nil {
		return nil, nil, err
	}
	h, err := HashSecret(password)
	if err != nil {
		return nil, nil, err
	}
	var uid int64
	var sess *Session
	err = a.tx(ctx, func(tx *sql.Tx) error {
		inv, err := scanInvite(tx.QueryRowContext(ctx, `SELECT id, name, email, role, child_ids, created_at, expires_at, used_at, revoked_at, sent_at FROM invites WHERE token_hash=?`, hashToken(tok)), a.Clock.Now())
		if err != nil {
			return err
		}
		if inv.Status != "pending" {
			return Conflict("invite_"+inv.Status, "Ссылка-приглашение больше не действует. Попросите прислать новую")
		}
		now := a.now()
		res, err := tx.ExecContext(ctx, `UPDATE invites SET used_at=? WHERE id=? AND used_at IS NULL`, now, inv.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return Conflict("invite_used", "Приглашение уже использовано")
		}
		res, err = tx.ExecContext(ctx, `INSERT INTO users(role, name, email, password_hash, notify_email, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
			inv.Role, inv.Name, inv.Email, h, boolInt(inv.Role != RoleChild), now, now)
		if isUnique(err) {
			return Conflict("email_taken", "Пользователь с такой почтой уже есть")
		}
		if err != nil {
			return err
		}
		uid, _ = res.LastInsertId()
		if inv.Role == RoleObserver {
			if err := a.setObserverChildren(ctx, tx, uid, inv.ChildIDs); err != nil {
				return err
			}
		}
		u := &User{ID: uid, Role: inv.Role, Name: inv.Name}
		child := int64(0)
		if inv.Role == RoleChild {
			child = uid
		}
		if err := a.audit(ctx, tx, u, "user", uid, "create", child, nil, map[string]any{"role": inv.Role, "name": inv.Name, "email": inv.Email, "invite_id": inv.ID}); err != nil {
			return err
		}
		sess, err = a.createSession(ctx, tx, uid, userAgent)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	u, err := a.userByID(ctx, a.DB, uid)
	return u, sess, err
}

// --- password reset (admin-initiated, ТЗ §8.2) ---

type ResetResult struct {
	Link      string `json:"link"`
	Emailed   bool   `json:"emailed"`
	MailError string `json:"mail_error,omitempty"`
}

func (a *App) SendPasswordReset(ctx context.Context, actor *User, userID int64, baseURL string) (*ResetResult, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	u, err := a.userByID(ctx, a.DB, userID)
	if err != nil {
		return nil, err
	}
	link, err := a.newResetLink(ctx, actor, u, baseURL)
	if err != nil {
		return nil, err
	}
	r := &ResetResult{Link: link}
	if u.Email != nil && a.MailConfigured(ctx) {
		text := fmt.Sprintf("Здравствуйте, %s!\n\nЧтобы задать новый пароль, откройте ссылку:\n%s\n\nСсылка действует 24 часа и сработает один раз. Если вы не просили сброс, просто проигнорируйте письмо.\n", u.Name, r.Link)
		if err := a.SendMail(ctx, *u.Email, "Сброс пароля", text); err != nil {
			r.MailError = err.Error()
		} else {
			r.Emailed = true
		}
	}
	return r, nil
}

// newResetLink stores a one-time reset token for u and returns the link to it.
func (a *App) newResetLink(ctx context.Context, actor, u *User, baseURL string) (string, error) {
	tok, hash, err := randomToken()
	if err != nil {
		return "", err
	}
	now := a.Clock.Now().UTC()
	if _, err := a.DB.ExecContext(ctx, `INSERT INTO password_resets(token_hash, user_id, created_at, expires_at) VALUES (?,?,?,?)`,
		hash, u.ID, now.Format(time.RFC3339), now.Add(ResetTTL).Format(time.RFC3339)); err != nil {
		return "", err
	}
	a.audit(ctx, a.DB, actor, "user", u.ID, "update", 0, nil, map[string]any{"password_reset_sent": true})
	return baseURL + "/reset/" + tok, nil
}

// AdultAccount is a password account as listed by the reset-password command.
type AdultAccount struct {
	Email    string
	Name     string
	Role     string
	Disabled bool
}

// AdultAccounts lists accounts that sign in with e-mail and password.
func (a *App) AdultAccounts(ctx context.Context) ([]AdultAccount, error) {
	rows, err := a.DB.QueryContext(ctx, `SELECT email, name, role, disabled FROM users WHERE email IS NOT NULL AND role<>'child' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdultAccount
	for rows.Next() {
		var x AdultAccount
		if err := rows.Scan(&x.Email, &x.Name, &x.Role, &x.Disabled); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// EmergencyResetLink issues a one-time reset link for the account with this
// e-mail without an acting admin. It backs the server-side reset-password
// command for when the only admin has lost their password.
func (a *App) EmergencyResetLink(ctx context.Context, email, baseURL string) (string, error) {
	var id int64
	err := a.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email=? COLLATE NOCASE AND role<>'child'`, strings.TrimSpace(email)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", NotFound("user_not_found", "Пользователь с такой почтой не найден")
	}
	if err != nil {
		return "", err
	}
	u, err := a.userByID(ctx, a.DB, id)
	if err != nil {
		return "", err
	}
	if u.Disabled {
		return "", Conflict("user_disabled", "Учётная запись отключена")
	}
	return a.newResetLink(ctx, nil, u, baseURL)
}

func (a *App) ResetPassword(ctx context.Context, tok, password, userAgent string) (*User, *Session, error) {
	if err := validPassword(password); err != nil {
		return nil, nil, err
	}
	h, err := HashSecret(password)
	if err != nil {
		return nil, nil, err
	}
	var uid int64
	var sess *Session
	err = a.tx(ctx, func(tx *sql.Tx) error {
		var exp string
		var used sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT user_id, expires_at, used_at FROM password_resets WHERE token_hash=?`, hashToken(tok)).Scan(&uid, &exp, &used)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("reset_not_found", "Ссылка для сброса не найдена")
		}
		if err != nil {
			return err
		}
		t, _ := time.Parse(time.RFC3339, exp)
		if used.Valid || a.Clock.Now().After(t) {
			return Conflict("reset_expired", "Ссылка для сброса больше не действует")
		}
		now := a.now()
		if _, err := tx.ExecContext(ctx, `UPDATE password_resets SET used_at=? WHERE token_hash=?`, now, hashToken(tok)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=?, failed_logins=0, locked_until=NULL, updated_at=? WHERE id=?`, h, now, uid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, uid); err != nil {
			return err
		}
		if err := a.audit(ctx, tx, &User{ID: uid}, "user", uid, "update", 0, nil, map[string]any{"password_reset": true}); err != nil {
			return err
		}
		sess, err = a.createSession(ctx, tx, uid, userAgent)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	u, err := a.userByID(ctx, a.DB, uid)
	return u, sess, err
}

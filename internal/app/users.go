package app

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strings"
)

const (
	RoleAdmin    = "admin"
	RoleParent   = "parent"
	RoleObserver = "observer"
	RoleChild    = "child"
)

func validRole(r string) bool {
	return r == RoleAdmin || r == RoleParent || r == RoleObserver || r == RoleChild
}

type User struct {
	ID           int64   `json:"id"`
	Role         string  `json:"role"`
	Name         string  `json:"name"`
	Email        *string `json:"email"`
	Login        *string `json:"login"`
	AvatarFileID *int64  `json:"avatar_file_id"`
	Disabled     bool    `json:"disabled"`
	NotifyPush   bool    `json:"notify_push"`
	NotifyEmail  bool    `json:"notify_email"`
	NotifyDigest bool    `json:"notify_digest"`
	HasPassword  bool    `json:"has_password"`
	HasPIN       bool    `json:"has_pin"`
	ChildIDs     []int64 `json:"child_ids,omitempty"` // observers: children they may see
	CreatedAt    string  `json:"created_at"`

	passwordHash string
	pinHash      string
	failedLogins int
	lockedUntil  sql.NullString
}

// IsAdmin reports admin rights.
func (u *User) IsAdmin() bool { return u.Role == RoleAdmin }

// IsParent reports parent rights; admins always have them.
func (u *User) IsParent() bool { return u.Role == RoleAdmin || u.Role == RoleParent }

const userCols = `id, role, name, email, login, avatar_file_id, disabled, notify_push, notify_email, notify_digest,
	COALESCE(password_hash,''), COALESCE(pin_hash,''), failed_logins, locked_until, created_at`

func scanUser(sc interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	err := sc.Scan(&u.ID, &u.Role, &u.Name, &u.Email, &u.Login, &u.AvatarFileID, &u.Disabled, &u.NotifyPush, &u.NotifyEmail,
		&u.NotifyDigest, &u.passwordHash, &u.pinHash, &u.failedLogins, &u.lockedUntil, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.HasPassword = u.passwordHash != ""
	u.HasPIN = u.pinHash != ""
	return u, nil
}

func (a *App) userByID(ctx context.Context, ex execer, id int64) (*User, error) {
	u, err := scanUser(ex.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, NotFound("user_not_found", "Пользователь не найден")
	}
	if err != nil {
		return nil, err
	}
	if u.Role == RoleObserver {
		if u.ChildIDs, err = a.observerChildren(ctx, ex, u.ID); err != nil {
			return nil, err
		}
	}
	return u, nil
}

func (a *App) observerChildren(ctx context.Context, ex execer, id int64) ([]int64, error) {
	rows, err := ex.QueryContext(ctx, `SELECT child_id FROM observer_children WHERE observer_id = ? ORDER BY child_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var c int64
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		ids = append(ids, c)
	}
	return ids, rows.Err()
}

// CanViewChild is the single access rule for a child's data and files (ТЗ §2).
func (u *User) CanViewChild(childID int64) bool {
	switch u.Role {
	case RoleAdmin, RoleParent:
		return true
	case RoleChild:
		return u.ID == childID
	case RoleObserver:
		for _, c := range u.ChildIDs {
			if c == childID {
				return true
			}
		}
	}
	return false
}

// requireChild checks that childID is an existing child that u may see.
func (a *App) requireChild(ctx context.Context, u *User, childID int64) error {
	if !u.CanViewChild(childID) {
		return NotFound("child_not_found", "Ребёнок не найден")
	}
	var role string
	err := a.DB.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ?`, childID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) || role != RoleChild {
		return NotFound("child_not_found", "Ребёнок не найден")
	}
	return err
}

// GetUser returns a user visible to the viewer.
func (a *App) GetUser(ctx context.Context, viewer *User, id int64) (*User, error) {
	if viewer.ID != id && !viewer.IsParent() && !(viewer.Role == RoleObserver && viewer.CanViewChild(id)) {
		return nil, NotFound("user_not_found", "Пользователь не найден")
	}
	return a.userByID(ctx, a.DB, id)
}

// ListUsers: admins and parents see everyone; observers see themselves and their children;
// children see themselves.
func (a *App) ListUsers(ctx context.Context, viewer *User) ([]*User, error) {
	rows, err := a.DB.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY role = 'child' DESC, name`)
	if err != nil {
		return nil, err
	}
	var all []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []*User{}
	for _, u := range all {
		if viewer.IsParent() || u.ID == viewer.ID || (u.Role == RoleChild && viewer.CanViewChild(u.ID)) {
			if u.Role == RoleObserver && viewer.IsParent() {
				if u.ChildIDs, err = a.observerChildren(ctx, a.DB, u.ID); err != nil {
					return nil, err
				}
			}
			out = append(out, u)
		}
	}
	return out, nil
}

// ListChildren returns children visible to the viewer.
func (a *App) ListChildren(ctx context.Context, viewer *User) ([]*User, error) {
	all, err := a.ListUsers(ctx, viewer)
	if err != nil {
		return nil, err
	}
	out := []*User{}
	for _, u := range all {
		if u.Role == RoleChild && !u.Disabled {
			out = append(out, u)
		}
	}
	return out, nil
}

// --- creation and changes ---

type NewChild struct {
	Name     string `json:"name"`
	Login    string `json:"login"`
	Email    string `json:"email"`
	PIN      string `json:"pin"`
	Password string `json:"password"`
}

func normEmail(s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return nil, Invalid("bad_email", "Некорректный адрес почты")
	}
	return &s, nil
}

func normLogin(s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if len(s) < 2 || len(s) > 40 || strings.ContainsAny(s, " @/\\") {
		return nil, Invalid("bad_login", "Логин: 2–40 символов, без пробелов и @")
	}
	return &s, nil
}

func normName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > 80 {
		return "", Invalid("bad_name", "Укажите имя (до 80 символов)")
	}
	return s, nil
}

func isUnique(err error) bool { return err != nil && strings.Contains(err.Error(), "UNIQUE") }

// CreateChild lets a parent create a child account directly with a login and PIN or password (ТЗ §8.2).
func (a *App) CreateChild(ctx context.Context, actor *User, in NewChild) (*User, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	var id int64
	err := a.tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = a.createChildTx(ctx, tx, actor, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return a.userByID(ctx, a.DB, id)
}

func (a *App) createChildTx(ctx context.Context, tx *sql.Tx, actor *User, in NewChild) (int64, error) {
	name, err := normName(in.Name)
	if err != nil {
		return 0, err
	}
	login, err := normLogin(in.Login)
	if err != nil {
		return 0, err
	}
	email, err := normEmail(in.Email)
	if err != nil {
		return 0, err
	}
	if login == nil && email == nil {
		return 0, Invalid("login_required", "Задайте ребёнку логин или почту для входа")
	}
	var pw, pin any
	if in.Password != "" {
		if err := validPassword(in.Password); err != nil {
			return 0, err
		}
		h, err := HashSecret(in.Password)
		if err != nil {
			return 0, err
		}
		pw = h
	}
	if in.PIN != "" {
		if err := validPIN(in.PIN); err != nil {
			return 0, err
		}
		h, err := HashSecret(in.PIN)
		if err != nil {
			return 0, err
		}
		pin = h
	}
	if pw == nil && pin == nil {
		return 0, Invalid("secret_required", "Задайте ребёнку PIN или пароль")
	}
	now := a.now()
	res, err := tx.ExecContext(ctx, `INSERT INTO users(role, name, email, login, password_hash, pin_hash, created_at, updated_at) VALUES ('child',?,?,?,?,?,?,?)`,
		name, email, login, pw, pin, now, now)
	if isUnique(err) {
		return 0, Conflict("login_taken", "Такой логин или почта уже заняты")
	}
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, a.audit(ctx, tx, actor, "user", id, "create", id, nil, map[string]any{"role": RoleChild, "name": name, "login": login, "email": email})
}

// UserPatch is an admin/parent change to another user. Nil fields stay unchanged.
type UserPatch struct {
	Name     *string  `json:"name"`
	Email    *string  `json:"email"`
	Login    *string  `json:"login"`
	Role     *string  `json:"role"`
	Disabled *bool    `json:"disabled"`
	ChildIDs *[]int64 `json:"child_ids"`
	PIN      *string  `json:"pin"`
	Password *string  `json:"password"` // temporary password set by admin (ТЗ §8.2)
}

// UpdateUser changes another user. Admins may change anyone; parents only children.
// The last active admin can't be demoted or disabled.
func (a *App) UpdateUser(ctx context.Context, actor *User, id int64, p UserPatch) (*User, error) {
	err := a.tx(ctx, func(tx *sql.Tx) error {
		u, err := a.userByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if !actor.IsAdmin() && !(actor.IsParent() && u.Role == RoleChild) {
			return ErrForbidden
		}
		before := userAuditView(u)
		if p.Name != nil {
			if u.Name, err = normName(*p.Name); err != nil {
				return err
			}
		}
		if p.Email != nil {
			if u.Email, err = normEmail(*p.Email); err != nil {
				return err
			}
		}
		if p.Login != nil {
			if u.Login, err = normLogin(*p.Login); err != nil {
				return err
			}
		}
		if p.Role != nil && *p.Role != u.Role {
			if !actor.IsAdmin() {
				return ErrForbidden
			}
			if !validRole(*p.Role) {
				return Invalid("bad_role", "Неизвестная роль")
			}
			if (u.Role == RoleChild) != (*p.Role == RoleChild) {
				return Invalid("role_change", "Ребёнка нельзя сделать взрослым и наоборот")
			}
			u.Role = *p.Role
		}
		if p.Disabled != nil {
			u.Disabled = *p.Disabled
		}
		if u.Email == nil && u.Login == nil {
			return Invalid("login_required", "Нужен логин или почта для входа")
		}
		if err := a.ensureAdminRemains(ctx, tx, u.ID, u.Role == RoleAdmin && !u.Disabled); err != nil {
			return err
		}
		set := `role=?, name=?, email=?, login=?, disabled=?, updated_at=?`
		args := []any{u.Role, u.Name, u.Email, u.Login, boolInt(u.Disabled), a.now()}
		if p.PIN != nil {
			if err := validPIN(*p.PIN); err != nil {
				return err
			}
			h, err := HashSecret(*p.PIN)
			if err != nil {
				return err
			}
			set += `, pin_hash=?`
			args = append(args, h)
		}
		if p.Password != nil {
			if err := validPassword(*p.Password); err != nil {
				return err
			}
			h, err := HashSecret(*p.Password)
			if err != nil {
				return err
			}
			set += `, password_hash=?, failed_logins=0, locked_until=NULL`
			args = append(args, h)
		}
		args = append(args, id)
		if _, err := tx.ExecContext(ctx, `UPDATE users SET `+set+` WHERE id=?`, args...); err != nil {
			if isUnique(err) {
				return Conflict("login_taken", "Такой логин или почта уже заняты")
			}
			return err
		}
		if u.Disabled || p.Password != nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, id); err != nil {
				return err
			}
		}
		if p.ChildIDs != nil {
			if u.Role != RoleObserver {
				return Invalid("not_observer", "Доступ к детям задаётся только наблюдателю")
			}
			if err := a.setObserverChildren(ctx, tx, id, *p.ChildIDs); err != nil {
				return err
			}
			u.ChildIDs = *p.ChildIDs
		}
		after := userAuditView(u)
		after["pin_changed"] = p.PIN != nil
		after["password_changed"] = p.Password != nil
		child := int64(0)
		if u.Role == RoleChild {
			child = u.ID
		}
		return a.audit(ctx, tx, actor, "user", id, "update", child, before, after)
	})
	if err != nil {
		return nil, err
	}
	return a.userByID(ctx, a.DB, id)
}

func userAuditView(u *User) map[string]any {
	return map[string]any{"role": u.Role, "name": u.Name, "email": u.Email, "login": u.Login, "disabled": u.Disabled, "child_ids": u.ChildIDs}
}

func (a *App) setObserverChildren(ctx context.Context, tx *sql.Tx, observerID int64, ids []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM observer_children WHERE observer_id=?`, observerID); err != nil {
		return err
	}
	for _, c := range ids {
		var role string
		if err := tx.QueryRowContext(ctx, `SELECT role FROM users WHERE id=?`, c).Scan(&role); err != nil || role != RoleChild {
			return Invalid("bad_child", "Указан несуществующий ребёнок")
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO observer_children(observer_id, child_id) VALUES (?,?)`, observerID, c); err != nil {
			return err
		}
	}
	return nil
}

// ensureAdminRemains refuses a change that would leave no active admin.
// stillAdmin says whether user id remains an active admin after the change.
func (a *App) ensureAdminRemains(ctx context.Context, ex execer, id int64, stillAdmin bool) error {
	if stillAdmin {
		return nil
	}
	var others int
	if err := ex.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role='admin' AND disabled=0 AND id<>?`, id).Scan(&others); err != nil {
		return err
	}
	if others == 0 {
		return Conflict("last_admin", "Нельзя понизить, отключить или удалить последнего админа")
	}
	return nil
}

// DeleteUser removes an adult account. Children with grades are disabled instead,
// because their history must stay (ТЗ §5).
func (a *App) DeleteUser(ctx context.Context, actor *User, id int64) error {
	if !actor.IsAdmin() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		u, err := a.userByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := a.ensureAdminRemains(ctx, tx, id, false); err != nil && u.Role == RoleAdmin {
			return err
		}
		var refs int
		tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM grades WHERE child_id=?1 OR created_by=?1) + (SELECT COUNT(*) FROM payouts WHERE child_id=?1 OR created_by=?1) + (SELECT COUNT(*) FROM files WHERE owner_id=?1 OR child_id=?1)`, id).Scan(&refs)
		before := userAuditView(u)
		if refs > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE users SET disabled=1, updated_at=? WHERE id=?`, a.now(), id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, id); err != nil {
				return err
			}
			after := userAuditView(u)
			after["disabled"] = true
			return a.audit(ctx, tx, actor, "user", id, "update", 0, before, after)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id=?`, id); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "user", id, "delete", 0, before, nil)
	})
}

// ProfilePatch is what any user may change about themselves (ТЗ §2).
type ProfilePatch struct {
	Name            *string `json:"name"`
	NotifyPush      *bool   `json:"notify_push"`
	NotifyEmail     *bool   `json:"notify_email"`
	NotifyDigest    *bool   `json:"notify_digest"`
	CurrentPassword string  `json:"current_password"`
	NewPassword     *string `json:"new_password"`
}

func (a *App) UpdateProfile(ctx context.Context, u *User, p ProfilePatch) (*User, error) {
	err := a.tx(ctx, func(tx *sql.Tx) error {
		cur, err := a.userByID(ctx, tx, u.ID)
		if err != nil {
			return err
		}
		if p.Name != nil {
			// Children don't rename themselves; parents manage their accounts.
			if u.Role == RoleChild {
				return ErrForbidden
			}
			if cur.Name, err = normName(*p.Name); err != nil {
				return err
			}
		}
		if p.NotifyPush != nil {
			cur.NotifyPush = *p.NotifyPush
		}
		if p.NotifyEmail != nil {
			cur.NotifyEmail = *p.NotifyEmail
		}
		if p.NotifyDigest != nil {
			cur.NotifyDigest = *p.NotifyDigest
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET name=?, notify_push=?, notify_email=?, notify_digest=?, updated_at=? WHERE id=?`,
			cur.Name, boolInt(cur.NotifyPush), boolInt(cur.NotifyEmail), boolInt(cur.NotifyDigest), a.now(), u.ID); err != nil {
			return err
		}
		if p.NewPassword != nil {
			if cur.passwordHash != "" && !VerifySecret(cur.passwordHash, p.CurrentPassword) {
				return Invalid("wrong_password", "Текущий пароль указан неверно")
			}
			if err := validPassword(*p.NewPassword); err != nil {
				return err
			}
			h, err := HashSecret(*p.NewPassword)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, h, u.ID); err != nil {
				return err
			}
			return a.audit(ctx, tx, u, "user", u.ID, "update", 0, nil, map[string]any{"password_changed": true})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return a.userByID(ctx, a.DB, u.ID)
}

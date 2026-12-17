package app

import (
	"context"
	"database/sql"
	"encoding/json"
)

// execer is satisfied by *sql.DB and *sql.Tx.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// AuditEntry describes one append-only journal record.
type AuditEntry struct {
	ID       int64           `json:"id"`
	At       string          `json:"at"`
	ActorID  *int64          `json:"actor_id"`
	Actor    string          `json:"actor_name,omitempty"`
	Entity   string          `json:"entity"`
	EntityID *int64          `json:"entity_id"`
	Action   string          `json:"action"`
	ChildID  *int64          `json:"child_id"`
	Before   json.RawMessage `json:"before"`
	After    json.RawMessage `json:"after"`
}

// audit appends a journal record. before/after are marshalled to JSON; nil stays NULL.
func (a *App) audit(ctx context.Context, ex execer, actor *User, entity string, entityID int64, action string, childID int64, before, after any) error {
	var actorID, child, eid any
	if actor != nil {
		actorID = actor.ID
	}
	if childID > 0 {
		child = childID
	}
	if entityID > 0 {
		eid = entityID
	}
	enc := func(v any) (any, error) {
		if v == nil {
			return nil, nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	}
	b, err := enc(before)
	if err != nil {
		return err
	}
	af, err := enc(after)
	if err != nil {
		return err
	}
	_, err = ex.ExecContext(ctx, `INSERT INTO audit_log(at, actor_id, entity, entity_id, action, child_id, before, after) VALUES (?,?,?,?,?,?,?,?)`,
		a.now(), actorID, entity, eid, action, child, b, af)
	return err
}

type AuditFilter struct {
	ChildID  int64
	Entity   string
	EntityID int64 // with Entity: the history of one record
	ActorID  int64
	BeforeID int64 // pagination: entries with id < BeforeID
	Limit    int
}

// AuditLog lists journal entries, newest first. Admins and parents only.
func (a *App) AuditLog(ctx context.Context, u *User, f AuditFilter) ([]AuditEntry, error) {
	if !u.IsParent() {
		return nil, ErrForbidden
	}
	q := `SELECT l.id, l.at, l.actor_id, COALESCE(u.name,''), l.entity, l.entity_id, l.action, l.child_id, l.before, l.after
	      FROM audit_log l LEFT JOIN users u ON u.id = l.actor_id WHERE 1=1`
	var args []any
	if f.ChildID > 0 {
		q += ` AND l.child_id = ?`
		args = append(args, f.ChildID)
	}
	if f.Entity != "" {
		q += ` AND l.entity = ?`
		args = append(args, f.Entity)
	}
	if f.EntityID > 0 {
		q += ` AND l.entity_id = ?`
		args = append(args, f.EntityID)
	}
	if f.ActorID > 0 {
		q += ` AND l.actor_id = ?`
		args = append(args, f.ActorID)
	}
	if f.BeforeID > 0 {
		q += ` AND l.id < ?`
		args = append(args, f.BeforeID)
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	q += ` ORDER BY l.id DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := a.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var before, after sql.NullString
		if err := rows.Scan(&e.ID, &e.At, &e.ActorID, &e.Actor, &e.Entity, &e.EntityID, &e.Action, &e.ChildID, &before, &after); err != nil {
			return nil, err
		}
		if before.Valid {
			e.Before = json.RawMessage(before.String)
		}
		if after.Valid {
			e.After = json.RawMessage(after.String)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

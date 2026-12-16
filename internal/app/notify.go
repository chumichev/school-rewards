package app

import (
	"context"
	"log/slog"
)

// Notification is a message to one person, delivered by push and/or e-mail.
type Notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"` // opened on tap, e.g. /analytics?child=3
	Tag   string `json:"tag,omitempty"` // replaces an earlier notification with the same tag
}

// Notifier sends push notifications to a user's subscribed devices.
type Notifier interface {
	Push(ctx context.Context, userID int64, n Notification) (sent int, err error)
}

// AlertAdmins sends a service alert (backup or mail failure) to every active admin:
// push first, e-mail as a fallback (ТЗ §6.2).
func (a *App) AlertAdmins(ctx context.Context, title, body string) {
	rows, err := a.DB.QueryContext(ctx, `SELECT id, COALESCE(email,''), notify_push, notify_email FROM users WHERE role='admin' AND disabled=0`)
	if err != nil {
		slog.Error("alert admins", "err", err)
		return
	}
	type adm struct {
		id           int64
		email        string
		push, email2 bool
	}
	var list []adm
	for rows.Next() {
		var x adm
		if rows.Scan(&x.id, &x.email, &x.push, &x.email2) == nil {
			list = append(list, x)
		}
	}
	rows.Close()
	n := Notification{Title: title, Body: body, URL: "/admin/backups", Tag: "admin-alert"}
	for _, x := range list {
		pushed := 0
		if a.Notifier != nil && x.push {
			pushed, _ = a.Notifier.Push(ctx, x.id, n)
		}
		if pushed == 0 && x.email != "" && a.MailConfigured(ctx) {
			if err := a.SendMail(ctx, x.email, title, body); err != nil {
				slog.Error("alert admins by mail", "err", err)
			}
		}
	}
}

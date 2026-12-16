package app

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/chumichev/school-rewards/internal/analytics"
)

// deliver sends a notification through the channels the person enabled:
// push (main channel) and e-mail (optional, ТЗ §6.2).
func (a *App) deliver(ctx context.Context, userID int64, n Notification) {
	var email string
	var push, mail bool
	if err := a.DB.QueryRowContext(ctx, `SELECT COALESCE(email,''), notify_push, notify_email FROM users WHERE id=? AND disabled=0`, userID).Scan(&email, &push, &mail); err != nil {
		return
	}
	if push && a.Notifier != nil {
		if _, err := a.Notifier.Push(ctx, userID, n); err != nil {
			slog.Warn("digest push", "user", userID, "err", err)
		}
	}
	if mail && email != "" && a.MailConfigured(ctx) {
		body := n.Body
		if n.URL != "" {
			base := a.PublicURL
			body += "\n\nОткрыть: " + base + n.URL
		}
		if err := a.SendMail(ctx, email, n.Title, body); err != nil {
			slog.Warn("digest mail", "user", userID, "err", err)
			a.AlertAdmins(ctx, "Не удалось отправить письмо", err.Error())
		}
	}
}

func (a *App) subjectNames(ctx context.Context) (map[int64]string, error) {
	rows, err := a.DB.QueryContext(ctx, `SELECT id, name FROM subjects`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]string{}
	for rows.Next() {
		var id int64
		var n string
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		m[id] = n
	}
	return m, rows.Err()
}

func fmtAvg(v *float64) string {
	if v == nil {
		return "—"
	}
	return strings.Replace(strconv.FormatFloat(*v, 'f', 1, 64), ".", ",", 1)
}

// DigestMessage renders the weekly digest for one child. ok=false means nothing to send.
func DigestMessage(childName string, forParent bool, items []analytics.Attention, names map[int64]string, cheer bool, childID int64) (Notification, bool) {
	n := Notification{Tag: "digest-" + strconv.FormatInt(childID, 10)}
	if len(items) == 0 {
		if !cheer {
			return n, false
		}
		n.Title = "Итоги недели"
		n.Body = "Отличная неделя: ни один предмет не просел!"
		if forParent {
			n.Title = "Итоги недели: " + childName
			n.Body = childName + ": ни один предмет не просел."
		}
		n.URL = fmt.Sprintf("/analytics?child=%d", childID)
		return n, true
	}
	var lines, ids []string
	for _, it := range items {
		name := names[it.SubjectID]
		var why []string
		if it.Dropped {
			why = append(why, fmt.Sprintf("средний %s, было %s", fmtAvg(it.RecentAvg), fmtAvg(it.PreviousAvg)))
		}
		if it.BelowLow {
			why = append(why, fmt.Sprintf("за четверть %s при цели %s", fmtAvg(it.PeriodAvg), fmtAvg(&it.LowThreshold)))
		}
		lines = append(lines, name+" ("+strings.Join(why, "; ")+")")
		ids = append(ids, strconv.FormatInt(it.SubjectID, 10))
	}
	n.Title = "Итоги недели: что подтянуть"
	n.Body = "Стоит подтянуть: " + strings.Join(lines, ", ")
	if forParent {
		n.Title = "Итоги недели: " + childName
		n.Body = childName + ". " + n.Body
	}
	n.URL = fmt.Sprintf("/analytics?child=%d&subjects=%s", childID, strings.Join(ids, ","))
	return n, true
}

// SendDigest sends the weekly digest (ТЗ §6.1): to each child, and the same per child to
// parents and observers with access (spec open question 7). Each person can opt out.
func (a *App) SendDigest(ctx context.Context) error {
	g, err := a.General(ctx)
	if err != nil {
		return err
	}
	names, err := a.subjectNames(ctx)
	if err != nil {
		return err
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT id, role, name, notify_digest FROM users WHERE disabled=0`)
	if err != nil {
		return err
	}
	type person struct {
		id     int64
		role   string
		name   string
		digest bool
	}
	var people []person
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.id, &p.role, &p.name, &p.digest); err != nil {
			rows.Close()
			return err
		}
		people = append(people, p)
	}
	rows.Close()
	for _, child := range people {
		if child.role != RoleChild {
			continue
		}
		rep, err := a.attention(ctx, child.id)
		if err != nil {
			return err
		}
		if child.digest {
			if n, ok := DigestMessage(child.name, false, rep.Subjects, names, g.DigestCheerEmpty, child.id); ok {
				a.deliver(ctx, child.id, n)
			}
		}
		for _, p := range people {
			if p.role == RoleChild || !p.digest {
				continue
			}
			u, err := a.userByID(ctx, a.DB, p.id)
			if err != nil || !u.CanViewChild(child.id) {
				continue
			}
			if n, ok := DigestMessage(child.name, true, rep.Subjects, names, g.DigestCheerEmpty, child.id); ok {
				a.deliver(ctx, p.id, n)
			}
		}
	}
	return nil
}

// DigestIfDue runs the digest on the configured weekday and time (default Sunday 18:00).
func (a *App) DigestIfDue(ctx context.Context) error {
	g, err := a.General(ctx)
	if err != nil {
		return err
	}
	var st jobState
	if _, err := a.getSetting(ctx, a.DB, "job:digest", &st); err != nil {
		return err
	}
	now := a.Clock.Now().In(a.Clock.Loc)
	if st.LastRun.IsZero() {
		st.LastRun = now
		return a.putSetting(ctx, a.DB, "job:digest", st)
	}
	slot := lastWeekly(now, g.DigestWeekday, g.DigestTime)
	// A digest that is more than a day late is skipped: stale news isn't useful.
	if !dueWeekly(now, g.DigestWeekday, g.DigestTime, st.LastRun) {
		return nil
	}
	st.LastRun = now
	if err := a.putSetting(ctx, a.DB, "job:digest", st); err != nil {
		return err
	}
	if now.Sub(slot) > 24*time.Hour {
		return nil
	}
	return a.SendDigest(ctx)
}

// YearReminderIfDue reminds parents from 15 August if next school year isn't set up (ТЗ §3.2).
func (a *App) YearReminderIfDue(ctx context.Context) error {
	now := a.Clock.Now().In(a.Clock.Loc)
	if now.Month() != time.August || now.Day() < 15 {
		return nil
	}
	sept := fmt.Sprintf("%d-09-01", now.Year())
	if y, err := a.YearAt(ctx, a.DB, sept); err != nil || y != nil {
		return err
	}
	var st struct {
		Year int `json:"year"`
	}
	if _, err := a.getSetting(ctx, a.DB, "job:year-reminder", &st); err != nil {
		return err
	}
	if st.Year == now.Year() {
		return nil
	}
	st.Year = now.Year()
	if err := a.putSetting(ctx, a.DB, "job:year-reminder", st); err != nil {
		return err
	}
	next := DefaultYearFor(sept)
	rows, err := a.DB.QueryContext(ctx, `SELECT id FROM users WHERE role IN ('admin','parent') AND disabled=0`)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		a.deliver(ctx, id, Notification{
			Title: "Скоро новый учебный год",
			Body:  fmt.Sprintf("Создайте учебный год %s (с %s по %s), чтобы вносить оценки с 1 сентября.", next.Name, next.StartDate, next.EndDate),
			URL:   "/settings/years", Tag: "year-reminder",
		})
	}
	return nil
}

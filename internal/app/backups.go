package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chumichev/school-rewards/internal/backup"
)

// BackupTarget is a destination as stored: secrets sealed.
type BackupTarget struct {
	backup.Config
	SecretSealed string `json:"secret_sealed,omitempty"` // S3 secret key or WebDAV password
}

type backupStored struct {
	Enabled          bool           `json:"enabled"`
	Weekday          int            `json:"weekday"` // 0 = Sunday
	Time             string         `json:"time"`    // "03:00"
	Keep             int            `json:"keep"`
	PassphraseSealed string         `json:"passphrase_sealed"`
	Targets          []BackupTarget `json:"targets"`
}

func (a *App) defaultBackup() backupStored {
	return backupStored{
		Enabled: true, Weekday: 0, Time: "03:00", Keep: 8,
		Targets: []BackupTarget{{Config: backup.Config{Type: "local", Name: "Локальная папка", Path: filepath.Join(a.DataDir, "backups")}}},
	}
}

// BackupTargetView hides secrets.
type BackupTargetView struct {
	backup.Config
	SecretSet bool `json:"secret_set"`
}

type BackupSettingsView struct {
	Enabled       bool               `json:"enabled"`
	Weekday       int                `json:"weekday"`
	Time          string             `json:"time"`
	Keep          int                `json:"keep"`
	PassphraseSet bool               `json:"passphrase_set"`
	Targets       []BackupTargetView `json:"targets"`
	Last          *BackupRun         `json:"last"`
	NextRun       string             `json:"next_run,omitempty"`
}

type BackupTargetInput struct {
	backup.Config
	Secret *string `json:"secret"` // nil keeps the stored secret of the target at the same position
}

type BackupSettingsInput struct {
	Enabled    bool                `json:"enabled"`
	Weekday    int                 `json:"weekday"`
	Time       string              `json:"time"`
	Keep       int                 `json:"keep"`
	Passphrase *string             `json:"passphrase"` // nil keeps the stored one
	Targets    []BackupTargetInput `json:"targets"`
}

func (a *App) backupSettings(ctx context.Context) (backupStored, error) {
	s := a.defaultBackup()
	_, err := a.getSetting(ctx, a.DB, "backup", &s)
	return s, err
}

func (a *App) BackupSettings(ctx context.Context, actor *User) (*BackupSettingsView, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	s, err := a.backupSettings(ctx)
	if err != nil {
		return nil, err
	}
	v := &BackupSettingsView{Enabled: s.Enabled, Weekday: s.Weekday, Time: s.Time, Keep: s.Keep, PassphraseSet: s.PassphraseSealed != "", Targets: []BackupTargetView{}}
	for _, t := range s.Targets {
		v.Targets = append(v.Targets, BackupTargetView{Config: t.Config, SecretSet: t.SecretSealed != ""})
	}
	runs, err := a.listBackupRuns(ctx, 1)
	if err != nil {
		return nil, err
	}
	if len(runs) > 0 {
		v.Last = runs[0]
	}
	if s.Enabled {
		v.NextRun = nextWeekly(a.Clock.Now().In(a.Clock.Loc), s.Weekday, s.Time).Format(time.RFC3339)
	}
	return v, nil
}

func (a *App) UpdateBackupSettings(ctx context.Context, actor *User, in BackupSettingsInput) (*BackupSettingsView, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	if in.Weekday < 0 || in.Weekday > 6 {
		return nil, Invalid("bad_weekday", "День недели — от 0 (вс) до 6 (сб)")
	}
	if !validHHMM(in.Time) {
		return nil, Invalid("bad_time", "Время в формате ЧЧ:ММ")
	}
	if in.Keep < 1 || in.Keep > 100 {
		return nil, Invalid("bad_keep", "Хранить можно от 1 до 100 копий")
	}
	if len(in.Targets) > 5 {
		return nil, Invalid("too_many_targets", "Не больше 5 мест хранения")
	}
	cur, err := a.backupSettings(ctx)
	if err != nil {
		return nil, err
	}
	next := backupStored{Enabled: in.Enabled, Weekday: in.Weekday, Time: in.Time, Keep: in.Keep, PassphraseSealed: cur.PassphraseSealed}
	if in.Passphrase != nil {
		if len([]rune(*in.Passphrase)) < 8 {
			return nil, Invalid("weak_passphrase", "Пароль шифрования копий — не короче 8 символов. Без него копию не восстановить")
		}
		if next.PassphraseSealed, err = a.Secrets.Seal(*in.Passphrase); err != nil {
			return nil, err
		}
	}
	for i, t := range in.Targets {
		t.Name = strings.TrimSpace(t.Name)
		if t.Name == "" {
			t.Name = map[string]string{"local": "Локальная папка", "s3": "S3", "webdav": "WebDAV"}[t.Type]
		}
		if err := t.Validate(); err != nil {
			return nil, Invalid("bad_target", err.Error())
		}
		st := BackupTarget{Config: t.Config}
		st.SecretKey, st.Password = "", ""
		switch {
		case t.Secret != nil:
			if st.SecretSealed, err = a.Secrets.Seal(*t.Secret); err != nil {
				return nil, err
			}
		case i < len(cur.Targets) && cur.Targets[i].Type == t.Type:
			st.SecretSealed = cur.Targets[i].SecretSealed
		}
		next.Targets = append(next.Targets, st)
	}
	if next.Enabled && next.PassphraseSealed == "" {
		return nil, Invalid("passphrase_required", "Задайте пароль шифрования копий")
	}
	if next.Enabled && len(next.Targets) == 0 {
		return nil, Invalid("no_targets", "Добавьте хотя бы одно место хранения")
	}
	if err := a.putSetting(ctx, a.DB, "backup", next); err != nil {
		return nil, err
	}
	view := map[string]any{"enabled": next.Enabled, "weekday": next.Weekday, "time": next.Time, "keep": next.Keep, "passphrase_changed": in.Passphrase != nil}
	var targets []backup.Config
	for _, t := range next.Targets {
		targets = append(targets, t.Config)
	}
	view["targets"] = targets
	a.audit(ctx, a.DB, actor, "settings", 0, "update", 0, nil, map[string]any{"backup": view})
	return a.BackupSettings(ctx, actor)
}

func (a *App) openTarget(t BackupTarget) (backup.Target, error) {
	c := t.Config
	secret, err := a.Secrets.Open(t.SecretSealed)
	if err != nil {
		return nil, err
	}
	c.SecretKey, c.Password = secret, secret
	return backup.Open(c)
}

// --- runs ---

type BackupRun struct {
	ID         int64          `json:"id"`
	StartedAt  string         `json:"started_at"`
	FinishedAt *string        `json:"finished_at"`
	Status     string         `json:"status"`
	Trigger    string         `json:"trigger"`
	Filename   *string        `json:"filename"`
	Size       *int64         `json:"size"`
	Results    []TargetResult `json:"results"`
	Error      *string        `json:"error"`
}

type TargetResult struct {
	Target  string   `json:"target"`
	OK      bool     `json:"ok"`
	Error   string   `json:"error,omitempty"`
	Deleted []string `json:"deleted,omitempty"`
}

var backupMu sync.Mutex

// RunBackup makes one archive and pushes it to every target, then rotates (ТЗ §8.3).
// Failures alert the admins.
func (a *App) RunBackup(ctx context.Context, trigger string) (*BackupRun, error) {
	if !backupMu.TryLock() {
		return nil, Conflict("backup_running", "Резервная копия уже создаётся")
	}
	defer backupMu.Unlock()
	s, err := a.backupSettings(ctx)
	if err != nil {
		return nil, err
	}
	started := a.Clock.Now().UTC()
	res, err := a.DB.ExecContext(ctx, `INSERT INTO backups(started_at, status, trigger) VALUES (?, 'running', ?)`, started.Format(time.RFC3339), trigger)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	finish := func(status string, name string, size int64, results []TargetResult, runErr error) (*BackupRun, error) {
		var errStr, fname, sz any
		if runErr != nil {
			errStr = runErr.Error()
		}
		if name != "" {
			fname, sz = name, size
		}
		rj, _ := json.Marshal(results)
		a.DB.ExecContext(context.WithoutCancel(ctx), `UPDATE backups SET finished_at=?, status=?, filename=?, size=?, results=?, error=? WHERE id=?`,
			a.now(), status, fname, sz, string(rj), errStr, id)
		if status != "ok" {
			msg := "Резервная копия не создана"
			if status == "partial" {
				msg = "Резервная копия сохранена не во все места"
			}
			detail := ""
			if runErr != nil {
				detail = runErr.Error()
			}
			for _, r := range results {
				if !r.OK {
					detail += fmt.Sprintf("\n%s: %s", r.Target, r.Error)
				}
			}
			slog.Warn("backup", "status", status, "detail", detail)
			a.AlertAdmins(context.WithoutCancel(ctx), msg, strings.TrimSpace(detail))
		}
		runs, err := a.listBackupRunsWhere(ctx, `id=?`, id)
		if err != nil || len(runs) == 0 {
			return nil, err
		}
		return runs[0], nil
	}

	pass, err := a.Secrets.Open(s.PassphraseSealed)
	if err != nil || pass == "" {
		return finish("failed", "", 0, nil, errors.New("не задан пароль шифрования копий"))
	}
	if len(s.Targets) == 0 {
		return finish("failed", "", 0, nil, errors.New("не задано ни одного места хранения"))
	}
	tmp, err := os.CreateTemp(a.DataDir, ".backup-*.part")
	if err != nil {
		return finish("failed", "", 0, nil, err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := backup.Create(ctx, a.DB, a.DataDir, pass, a.Version, tmp); err != nil {
		return finish("failed", "", 0, nil, err)
	}
	size, _ := tmp.Seek(0, io.SeekCurrent)
	name := backup.FileName(started)
	var results []TargetResult
	okCount := 0
	for _, t := range s.Targets {
		r := TargetResult{Target: t.Name}
		tg, err := a.openTarget(t)
		if err == nil {
			if _, err = tmp.Seek(0, io.SeekStart); err == nil {
				err = tg.Put(ctx, name, tmp, size)
			}
		}
		if err == nil {
			r.Deleted, err = backup.Rotate(ctx, tg, s.Keep)
		}
		if err != nil {
			r.Error = err.Error()
		} else {
			r.OK = true
			okCount++
		}
		results = append(results, r)
	}
	status := "ok"
	if okCount == 0 {
		status = "failed"
	} else if okCount < len(s.Targets) {
		status = "partial"
	}
	return finish(status, name, size, results, nil)
}

func (a *App) listBackupRuns(ctx context.Context, limit int) ([]*BackupRun, error) {
	return a.listBackupRunsWhere(ctx, `1=1 ORDER BY id DESC LIMIT ?`, limit)
}

func (a *App) listBackupRunsWhere(ctx context.Context, where string, args ...any) ([]*BackupRun, error) {
	rows, err := a.DB.QueryContext(ctx, `SELECT id, started_at, finished_at, status, trigger, filename, size, COALESCE(results,'[]'), error FROM backups WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*BackupRun{}
	for rows.Next() {
		r := &BackupRun{}
		var results string
		if err := rows.Scan(&r.ID, &r.StartedAt, &r.FinishedAt, &r.Status, &r.Trigger, &r.Filename, &r.Size, &results, &r.Error); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(results), &r.Results)
		if r.Results == nil {
			r.Results = []TargetResult{}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (a *App) BackupRuns(ctx context.Context, actor *User) ([]*BackupRun, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	return a.listBackupRuns(ctx, 50)
}

// BackupNow is the admin's "make a copy now" button.
func (a *App) BackupNow(ctx context.Context, actor *User) (*BackupRun, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	a.audit(ctx, a.DB, actor, "backup", 0, "create", 0, nil, map[string]any{"manual": true})
	return a.RunBackup(ctx, "manual")
}

// TargetArchives lists archives stored on a target (for restore).
func (a *App) TargetArchives(ctx context.Context, actor *User, idx int) ([]string, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	s, err := a.backupSettings(ctx)
	if err != nil {
		return nil, err
	}
	if idx < 0 || idx >= len(s.Targets) {
		return nil, NotFound("target_not_found", "Место хранения не найдено")
	}
	tg, err := a.openTarget(s.Targets[idx])
	if err != nil {
		return nil, Invalid("target_error", err.Error())
	}
	names, err := tg.List(ctx)
	if err != nil {
		return nil, Invalid("target_error", err.Error())
	}
	return names, nil
}

// --- scheduling ---

// nextWeekly returns the next moment (strictly after now) at weekday/hh:mm in now's location.
func nextWeekly(now time.Time, weekday int, hhmm string) time.Time {
	h := int(hhmm[0]-'0')*10 + int(hhmm[1]-'0')
	m := int(hhmm[3]-'0')*10 + int(hhmm[4]-'0')
	t := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	for t.Weekday() != time.Weekday(weekday) || !t.After(now) {
		t = t.AddDate(0, 0, 1)
		t = time.Date(t.Year(), t.Month(), t.Day(), h, m, 0, 0, now.Location())
	}
	return t
}

// lastWeekly returns the latest scheduled moment at or before now.
func lastWeekly(now time.Time, weekday int, hhmm string) time.Time {
	return nextWeekly(now.AddDate(0, 0, -7), weekday, hhmm)
}

// dueWeekly reports whether a weekly job scheduled at weekday/hh:mm should run now,
// given when it last ran. A missed slot (server was off) runs on the next check.
func dueWeekly(now time.Time, weekday int, hhmm string, lastRun time.Time) bool {
	slot := lastWeekly(now, weekday, hhmm)
	return !slot.After(now) && lastRun.Before(slot)
}

type jobState struct {
	LastRun time.Time `json:"last_run"`
}

// BackupIfDue is called by the scheduler every minute.
func (a *App) BackupIfDue(ctx context.Context) error {
	s, err := a.backupSettings(ctx)
	if err != nil || !s.Enabled || s.PassphraseSealed == "" {
		return err
	}
	var st jobState
	if _, err := a.getSetting(ctx, a.DB, "job:backup", &st); err != nil {
		return err
	}
	now := a.Clock.Now().In(a.Clock.Loc)
	if st.LastRun.IsZero() {
		// First start: don't fire immediately for a slot that passed before the app existed.
		st.LastRun = now
		return a.putSetting(ctx, a.DB, "job:backup", st)
	}
	if !dueWeekly(now, s.Weekday, s.Time, st.LastRun) {
		return nil
	}
	st.LastRun = now
	if err := a.putSetting(ctx, a.DB, "job:backup", st); err != nil {
		return err
	}
	_, err = a.RunBackup(ctx, "schedule")
	return err
}

// --- restore ---

const restorePending = "restore-pending"

// StageRestore decrypts and validates an archive into data/restore-pending.
// The swap happens on the next start (ApplyPendingRestore), so a running database is never overwritten.
func (a *App) StageRestore(ctx context.Context, actor *User, r io.Reader, passphrase string) (*backup.Manifest, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	if passphrase == "" {
		return nil, Invalid("passphrase_required", "Укажите пароль шифрования копии")
	}
	tmp, err := os.MkdirTemp(a.DataDir, ".restore-")
	if err != nil {
		return nil, err
	}
	man, err := backup.Extract(r, passphrase, tmp)
	if err != nil {
		os.RemoveAll(tmp)
		return nil, Invalid("bad_archive", err.Error())
	}
	dst := filepath.Join(a.DataDir, restorePending)
	os.RemoveAll(dst)
	if err := os.Rename(tmp, dst); err != nil {
		os.RemoveAll(tmp)
		return nil, err
	}
	// Written to the current database, which is about to be replaced; also logged.
	a.audit(ctx, a.DB, actor, "backup", 0, "update", 0, nil, map[string]any{"restore_staged": man.CreatedAt})
	slog.Warn("restore staged; restarting to apply", "archive_created", man.CreatedAt, "by", actor.ID)
	return man, nil
}

// StageRestoreFromTarget downloads an archive from a configured target and stages it.
func (a *App) StageRestoreFromTarget(ctx context.Context, actor *User, idx int, name, passphrase string) (*backup.Manifest, error) {
	if !actor.IsAdmin() {
		return nil, ErrForbidden
	}
	s, err := a.backupSettings(ctx)
	if err != nil {
		return nil, err
	}
	if idx < 0 || idx >= len(s.Targets) || !backup.IsArchiveName(name) {
		return nil, NotFound("archive_not_found", "Копия не найдена")
	}
	tg, err := a.openTarget(s.Targets[idx])
	if err != nil {
		return nil, Invalid("target_error", err.Error())
	}
	rc, err := tg.Get(ctx, name)
	if err != nil {
		return nil, Invalid("target_error", err.Error())
	}
	defer rc.Close()
	return a.StageRestore(ctx, actor, rc, passphrase)
}

// ApplyPendingRestore runs at startup before the database is opened. The current data
// is moved aside to data/before-restore-<time>/ so nothing is lost.
func ApplyPendingRestore(dataDir string) (bool, error) {
	src := filepath.Join(dataDir, restorePending)
	if _, err := os.Stat(filepath.Join(src, "app.db")); err != nil {
		return false, nil
	}
	aside := filepath.Join(dataDir, "before-restore-"+time.Now().UTC().Format("20060102-150405"))
	if err := os.MkdirAll(filepath.Join(aside, "keys"), 0o700); err != nil {
		return false, err
	}
	move := func(from, to string) error {
		if _, err := os.Stat(from); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return os.Rename(from, to)
	}
	for _, n := range []string{"app.db", "app.db-wal", "app.db-shm", "files"} {
		if err := move(filepath.Join(dataDir, n), filepath.Join(aside, n)); err != nil {
			return false, err
		}
	}
	if _, err := os.Stat(filepath.Join(src, "keys", "secret.key")); err == nil {
		if err := move(filepath.Join(dataDir, "keys", "secret.key"), filepath.Join(aside, "keys", "secret.key")); err != nil {
			return false, err
		}
		if err := os.MkdirAll(filepath.Join(dataDir, "keys"), 0o700); err != nil {
			return false, err
		}
		if err := os.Rename(filepath.Join(src, "keys", "secret.key"), filepath.Join(dataDir, "keys", "secret.key")); err != nil {
			return false, err
		}
	}
	if err := os.Rename(filepath.Join(src, "app.db"), filepath.Join(dataDir, "app.db")); err != nil {
		return false, err
	}
	if err := move(filepath.Join(src, "files"), filepath.Join(dataDir, "files")); err != nil {
		return false, err
	}
	os.MkdirAll(filepath.Join(dataDir, "files"), 0o700)
	return true, os.RemoveAll(src)
}

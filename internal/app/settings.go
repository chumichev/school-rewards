package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// Settings that parents edit (ТЗ §3.4, §6, §7). Stored under key "general".
type GeneralSettings struct {
	Currency         string  `json:"currency"`          // "$", "🧸", "баллов"
	CurrencyPosition string  `json:"currency_position"` // "before" | "after"
	DropThreshold    float64 `json:"drop_threshold"`    // average drop that flags a subject, default 0.3
	LowAverage       float64 `json:"low_average"`       // "below threshold", 0 = off
	DigestWeekday    int     `json:"digest_weekday"`    // 0 = Sunday
	DigestTime       string  `json:"digest_time"`       // "18:00"
	DigestCheerEmpty bool    `json:"digest_cheer_empty"`
	// Rounding thresholds for the period forecast (ТЗ §12 q8).
	Forecast5 float64 `json:"forecast_5"`
	Forecast4 float64 `json:"forecast_4"`
	Forecast3 float64 `json:"forecast_3"`
	// File limits (ТЗ §8.1), bytes.
	MaxFileSize int64 `json:"max_file_size"`
	FilesQuota  int64 `json:"files_quota"`
}

func DefaultGeneral() GeneralSettings {
	return GeneralSettings{
		Currency: "баллов", CurrencyPosition: "after",
		DropThreshold: 0.3, LowAverage: 4.0,
		DigestWeekday: 0, DigestTime: "18:00", DigestCheerEmpty: true,
		Forecast5: 4.5, Forecast4: 3.5, Forecast3: 2.5,
		MaxFileSize: 15 << 20, FilesQuota: 5 << 30,
	}
}

func (g *GeneralSettings) validate() error {
	g.Currency = strings.TrimSpace(g.Currency)
	if g.Currency == "" || len([]rune(g.Currency)) > 16 {
		return Invalid("bad_currency", "Валюта: от 1 до 16 символов")
	}
	if g.CurrencyPosition != "before" && g.CurrencyPosition != "after" {
		return Invalid("bad_currency_position", "Положение валюты: до или после числа")
	}
	if g.DropThreshold <= 0 || g.DropThreshold > 4 {
		return Invalid("bad_drop_threshold", "Порог падения должен быть от 0 до 4")
	}
	if g.LowAverage < 0 || g.LowAverage > 5 {
		return Invalid("bad_low_average", "Порог среднего балла — от 0 до 5")
	}
	if g.DigestWeekday < 0 || g.DigestWeekday > 6 {
		return Invalid("bad_weekday", "День недели — от 0 (вс) до 6 (сб)")
	}
	if !validHHMM(g.DigestTime) {
		return Invalid("bad_time", "Время в формате ЧЧ:ММ")
	}
	if !(g.Forecast3 < g.Forecast4 && g.Forecast4 < g.Forecast5 && g.Forecast3 > 1 && g.Forecast5 <= 5) {
		return Invalid("bad_forecast", "Пороги прогноза должны расти: 3 < 4 < 5")
	}
	if g.MaxFileSize < 1<<20 || g.FilesQuota < g.MaxFileSize {
		return Invalid("bad_file_limits", "Лимит файла от 1 МБ, квота не меньше лимита файла")
	}
	return nil
}

func validHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	for _, i := range []int{0, 1, 3, 4} {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return h < 24 && m < 60
}

// getSetting loads a JSON setting into v; it reports false when unset.
func (a *App) getSetting(ctx context.Context, ex execer, key string, v any) (bool, error) {
	var raw string
	err := ex.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

func (a *App) putSetting(ctx context.Context, ex execer, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = ex.ExecContext(ctx, `INSERT INTO settings(key, value, updated_at) VALUES (?,?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`, key, string(b), a.now())
	return err
}

// GetSetting / PutSetting are for internal services (scheduler state, VAPID keys...).
func (a *App) GetSetting(ctx context.Context, key string, v any) (bool, error) {
	return a.getSetting(ctx, a.DB, key, v)
}
func (a *App) PutSetting(ctx context.Context, key string, v any) error {
	return a.putSetting(ctx, a.DB, key, v)
}

func (a *App) General(ctx context.Context) (GeneralSettings, error) {
	g := DefaultGeneral()
	_, err := a.getSetting(ctx, a.DB, "general", &g)
	return g, err
}

func (a *App) UpdateGeneral(ctx context.Context, actor *User, g GeneralSettings) (GeneralSettings, error) {
	if !actor.IsParent() {
		return g, ErrForbidden
	}
	if err := g.validate(); err != nil {
		return g, err
	}
	err := a.tx(ctx, func(tx *sql.Tx) error {
		before := DefaultGeneral()
		a.getSetting(ctx, tx, "general", &before)
		if err := a.putSetting(ctx, tx, "general", g); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "settings", 0, "update", 0, before, g)
	})
	return g, err
}

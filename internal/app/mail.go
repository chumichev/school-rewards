package app

import (
	"context"
	"strings"

	"github.com/chumichev/school-rewards/internal/mailer"
)

// smtpStored is the persisted SMTP config; the password is sealed.
type smtpStored struct {
	mailer.Config
	PasswordSealed string `json:"password_sealed"`
}

// SMTPView is what the admin UI sees: the password is never returned (ТЗ §6.3).
type SMTPView struct {
	mailer.Config
	PasswordSet bool `json:"password_set"`
}

type SMTPInput struct {
	Host     string  `json:"host"`
	Port     int     `json:"port"`
	Username string  `json:"username"`
	Password *string `json:"password"` // nil keeps the stored one
	From     string  `json:"from"`
	Security string  `json:"security"`
}

func (a *App) smtpConfig(ctx context.Context) (mailer.Config, error) {
	var s smtpStored
	if _, err := a.getSetting(ctx, a.DB, "smtp", &s); err != nil {
		return mailer.Config{}, err
	}
	pw, err := a.Secrets.Open(s.PasswordSealed)
	if err != nil {
		return mailer.Config{}, err
	}
	s.Config.Password = pw
	return s.Config, nil
}

func (a *App) SMTPSettings(ctx context.Context, actor *User) (SMTPView, error) {
	if !actor.IsAdmin() {
		return SMTPView{}, ErrForbidden
	}
	var s smtpStored
	_, err := a.getSetting(ctx, a.DB, "smtp", &s)
	return SMTPView{Config: s.Config, PasswordSet: s.PasswordSealed != ""}, err
}

func (a *App) UpdateSMTP(ctx context.Context, actor *User, in SMTPInput) (SMTPView, error) {
	if !actor.IsAdmin() {
		return SMTPView{}, ErrForbidden
	}
	in.Host = strings.TrimSpace(in.Host)
	if in.Security == "" {
		in.Security = "starttls"
	}
	if in.Security != "starttls" && in.Security != "tls" && in.Security != "none" {
		return SMTPView{}, Invalid("bad_security", "Шифрование: starttls, tls или none")
	}
	if in.Host != "" && (in.Port <= 0 || in.Port > 65535) {
		return SMTPView{}, Invalid("bad_port", "Укажите порт SMTP")
	}
	var s smtpStored
	if _, err := a.getSetting(ctx, a.DB, "smtp", &s); err != nil {
		return SMTPView{}, err
	}
	s.Config = mailer.Config{Host: in.Host, Port: in.Port, Username: strings.TrimSpace(in.Username), From: strings.TrimSpace(in.From), Security: in.Security}
	if in.Password != nil {
		sealed, err := a.Secrets.Seal(*in.Password)
		if err != nil {
			return SMTPView{}, err
		}
		s.PasswordSealed = sealed
	}
	if err := a.putSetting(ctx, a.DB, "smtp", s); err != nil {
		return SMTPView{}, err
	}
	a.audit(ctx, a.DB, actor, "settings", 0, "update", 0, nil, map[string]any{"smtp": s.Config, "password_changed": in.Password != nil})
	return SMTPView{Config: s.Config, PasswordSet: s.PasswordSealed != ""}, nil
}

// MailConfigured reports whether SMTP is set up.
func (a *App) MailConfigured(ctx context.Context) bool {
	c, err := a.smtpConfig(ctx)
	return err == nil && c.Configured()
}

// SendMail sends through the configured SMTP server. Tests replace a.MailSender.
func (a *App) SendMail(ctx context.Context, to, subject, text string) error {
	c, err := a.smtpConfig(ctx)
	if err != nil {
		return err
	}
	if !c.Configured() {
		return Invalid("smtp_not_configured", "Почта (SMTP) не настроена")
	}
	send := a.MailSender
	if send == nil {
		send = mailer.Send
	}
	if err := send(ctx, c, mailer.Message{To: to, Subject: subject, Text: text}); err != nil {
		return &Error{KindInvalid, "smtp_failed", "Не удалось отправить письмо: " + err.Error()}
	}
	return nil
}

// TestMail sends a test message to the admin (button "отправить тестовое письмо").
func (a *App) TestMail(ctx context.Context, actor *User, to string) error {
	if !actor.IsAdmin() {
		return ErrForbidden
	}
	if to == "" && actor.Email != nil {
		to = *actor.Email
	}
	if _, err := normEmail(to); err != nil || to == "" {
		return Invalid("bad_email", "Укажите адрес для тестового письма")
	}
	return a.SendMail(ctx, to, "Тестовое письмо", "Если вы читаете это письмо, почта в приложении настроена правильно.")
}

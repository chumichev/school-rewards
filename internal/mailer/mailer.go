// Package mailer sends plain-text e-mail through an SMTP server with an app password
// (Gmail, Yandex, Mail.ru and the like).
package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"-"`
	From     string `json:"from"`     // "Оценки <grades@example.com>"; defaults to Username
	Security string `json:"security"` // "starttls" (587), "tls" (465), "none"
}

func (c Config) Configured() bool { return c.Host != "" && c.Port > 0 }

type Message struct {
	To      string
	Subject string
	Text    string
}

// Send delivers one message. It respects ctx for the dial and sets an overall deadline.
func Send(ctx context.Context, c Config, m Message) error {
	if !c.Configured() {
		return errors.New("SMTP не настроен")
	}
	if strings.ContainsAny(m.To, "\r\n") || strings.ContainsAny(m.Subject, "\r\n") {
		return errors.New("недопустимые символы в адресе или теме")
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	d := net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	tlsCfg := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
	if c.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("подключение к %s: %w", addr, err)
	}
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer cl.Close()
	if c.Security == "starttls" || c.Security == "" {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("сервер не поддерживает STARTTLS")
		}
		if err := cl.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return fmt.Errorf("авторизация SMTP: %w", err)
		}
	}
	from := c.From
	if from == "" {
		from = c.Username
	}
	envFrom := from
	if i := strings.LastIndex(from, "<"); i >= 0 {
		envFrom = strings.Trim(from[i:], "<> ")
	}
	if err := cl.Mail(envFrom); err != nil {
		return err
	}
	if err := cl.Rcpt(m.To); err != nil {
		return err
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(Build(from, m)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

// Build renders RFC 5322 headers and a UTF-8 body.
func Build(from string, m Message) []byte {
	var b strings.Builder
	h := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	h("From", encodeAddr(from))
	h("To", m.To)
	h("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	h("Date", time.Now().Format(time.RFC1123Z))
	h("MIME-Version", "1.0")
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "8bit")
	b.WriteString("\r\n")
	b.WriteString(strings.ReplaceAll(strings.ReplaceAll(m.Text, "\r\n", "\n"), "\n", "\r\n"))
	return []byte(b.String())
}

func encodeAddr(a string) string {
	i := strings.LastIndex(a, "<")
	if i <= 0 {
		return a
	}
	name := strings.TrimSpace(a[:i])
	return mime.QEncoding.Encode("utf-8", name) + " " + a[i:]
}

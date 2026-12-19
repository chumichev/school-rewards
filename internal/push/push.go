// Package push sends Web Push notifications (VAPID) to the PWA (ТЗ §6.2).
// Push works only over HTTPS; on iPhone/iPad only for a PWA added to the home screen (iOS 16.4+).
package push

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/chumichev/school-rewards/internal/app"
)

type Service struct {
	App        *app.App
	PublicKey  string
	privateKey string
	Subscriber string // "mailto:…" or https URL, required by push services
	HTTP       webpush.HTTPClient
}

type vapidStored struct {
	Public        string `json:"public"`
	PrivateSealed string `json:"private_sealed"`
}

// New loads the VAPID key pair from settings, generating it on first start.
func New(ctx context.Context, a *app.App, subscriber string) (*Service, error) {
	var v vapidStored
	ok, err := a.GetSetting(ctx, "vapid", &v)
	if err != nil {
		return nil, err
	}
	if !ok || v.Public == "" {
		priv, pub, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			return nil, err
		}
		sealed, err := a.Secrets.Seal(priv)
		if err != nil {
			return nil, err
		}
		v = vapidStored{Public: pub, PrivateSealed: sealed}
		if err := a.PutSetting(ctx, "vapid", v); err != nil {
			return nil, err
		}
	}
	priv, err := a.Secrets.Open(v.PrivateSealed)
	if err != nil {
		return nil, err
	}
	if subscriber == "" {
		subscriber = "mailto:admin@localhost"
	}
	return &Service{App: a, PublicKey: v.Public, privateKey: priv, Subscriber: subscriber, HTTP: &http.Client{Timeout: 30 * time.Second}}, nil
}

type Subscription struct {
	Endpoint string `json:"endpoint"`
	// ExpirationTime is part of PushSubscription.toJSON() (usually null);
	// accepted so strict JSON decoding does not reject the browser's payload.
	ExpirationTime *int64 `json:"expirationTime,omitempty"`
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Subscribe stores a browser subscription for the user (from the profile screen).
func (s *Service) Subscribe(ctx context.Context, u *app.User, sub Subscription, userAgent string) error {
	if !strings.HasPrefix(sub.Endpoint, "https://") || sub.Keys.P256dh == "" || sub.Keys.Auth == "" || len(sub.Endpoint) > 2000 {
		return app.Invalid("bad_subscription", "Некорректная подписка на уведомления")
	}
	if len(userAgent) > 200 {
		userAgent = userAgent[:200]
	}
	_, err := s.App.DB.ExecContext(ctx, `INSERT INTO push_subscriptions(user_id, endpoint, p256dh, auth, user_agent, created_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT(endpoint) DO UPDATE SET user_id=excluded.user_id, p256dh=excluded.p256dh, auth=excluded.auth, user_agent=excluded.user_agent`,
		u.ID, sub.Endpoint, sub.Keys.P256dh, sub.Keys.Auth, userAgent, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Service) Unsubscribe(ctx context.Context, u *app.User, endpoint string) error {
	_, err := s.App.DB.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id=? AND endpoint=?`, u.ID, endpoint)
	return err
}

// Devices counts a user's subscribed devices.
func (s *Service) Devices(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.App.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_subscriptions WHERE user_id=?`, userID).Scan(&n)
	return n, err
}

// Push implements app.Notifier: it sends to every device of the user and drops
// subscriptions the push service reports as gone.
func (s *Service) Push(ctx context.Context, userID int64, n app.Notification) (int, error) {
	rows, err := s.App.DB.QueryContext(ctx, `SELECT id, endpoint, p256dh, auth FROM push_subscriptions WHERE user_id=?`, userID)
	if err != nil {
		return 0, err
	}
	type row struct {
		id int64
		webpush.Subscription
	}
	var subs []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.Endpoint, &r.Keys.P256dh, &r.Keys.Auth); err != nil {
			rows.Close()
			return 0, err
		}
		subs = append(subs, r)
	}
	rows.Close()
	payload, _ := json.Marshal(n)
	sent := 0
	var lastErr error
	for _, sub := range subs {
		resp, err := webpush.SendNotificationWithContext(ctx, payload, &sub.Subscription, &webpush.Options{
			HTTPClient:      s.HTTP,
			Subscriber:      s.Subscriber,
			VAPIDPublicKey:  s.PublicKey,
			VAPIDPrivateKey: s.privateKey,
			TTL:             7 * 24 * 3600,
			Topic:           topic(n.Tag),
			Urgency:         webpush.UrgencyNormal,
		})
		if err != nil {
			lastErr = err
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
			s.App.DB.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id=?`, sub.id)
		case resp.StatusCode/100 == 2:
			sent++
		default:
			lastErr = fmt.Errorf("push service: %s", resp.Status)
		}
	}
	if lastErr != nil {
		slog.Warn("push", "user", userID, "err", lastErr)
	}
	return sent, lastErr
}

// topic must be ≤32 URL-safe chars.
func topic(tag string) string {
	var b strings.Builder
	for _, r := range tag {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
		if b.Len() == 32 {
			break
		}
	}
	return b.String()
}

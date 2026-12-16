package push

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chumichev/school-rewards/internal/app"
	"github.com/chumichev/school-rewards/internal/clock"
	"github.com/chumichev/school-rewards/internal/db"
	"github.com/chumichev/school-rewards/internal/secrets"
)

func TestPushDeliversAndDropsGoneSubscriptions(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	box, _ := secrets.New(make([]byte, 32))
	a := app.New(d, clock.New(time.UTC), box, t.TempDir())
	ctx := context.Background()
	u, _, err := a.Setup(ctx, app.SetupInput{Admin: struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}{"Админ", "a@example.com", "password1"}}, "")
	if err != nil {
		t.Fatal(err)
	}

	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") == "" || r.Header.Get("Content-Encoding") != "aes128gcm" {
			t.Errorf("missing VAPID auth or encryption: %v", r.Header)
		}
		if r.URL.Path == "/gone" {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	s, err := New(ctx, a, "mailto:a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	s2, _ := New(ctx, a, "mailto:a@example.com")
	if s2.PublicKey != s.PublicKey {
		t.Fatal("VAPID keys must persist")
	}
	s.HTTP = srv.Client()

	key, _ := ecdh.P256().GenerateKey(rand.Reader)
	authb := make([]byte, 16)
	rand.Read(authb)
	for _, path := range []string{"/ok", "/gone"} {
		var sub Subscription
		sub.Endpoint = srv.URL + path
		sub.Keys.P256dh = base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
		sub.Keys.Auth = base64.RawURLEncoding.EncodeToString(authb)
		if err := s.Subscribe(ctx, u, sub, "test"); err != nil {
			t.Fatal(err)
		}
	}
	n, _ := s.Push(ctx, u.ID, app.Notification{Title: "t", Body: "b"})
	if n != 1 || hits.Load() != 2 {
		t.Fatalf("sent %d, hits %d", n, hits.Load())
	}
	if c, _ := s.Devices(ctx, u.ID); c != 1 {
		t.Fatalf("gone subscription kept: %d devices", c)
	}
}

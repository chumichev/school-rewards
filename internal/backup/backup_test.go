package backup

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/net/webdav"
	_ "modernc.org/sqlite"
)

func dataDir(t *testing.T) (string, *sql.DB) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.Exec(`CREATE TABLE t(x TEXT); INSERT INTO t VALUES ('hello')`)
	os.MkdirAll(filepath.Join(dir, "files", "2026", "12"), 0o700)
	os.WriteFile(filepath.Join(dir, "files", "2026", "12", "a.jpg"), []byte("photo"), 0o600)
	os.MkdirAll(filepath.Join(dir, "keys"), 0o700)
	os.WriteFile(filepath.Join(dir, "keys", "secret.key"), bytes.Repeat([]byte{1}, 32), 0o600)
	return dir, db
}

func TestArchiveRoundTrip(t *testing.T) {
	dir, db := dataDir(t)
	var buf bytes.Buffer
	if err := Create(context.Background(), db, dir, "correct horse", "test", &buf); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("photo")) {
		t.Fatal("archive is not encrypted")
	}
	if _, err := Extract(bytes.NewReader(buf.Bytes()), "wrong", t.TempDir()); err != ErrWrongPassphrase {
		t.Fatalf("wrong passphrase: %v", err)
	}
	out := t.TempDir()
	if _, err := Extract(bytes.NewReader(buf.Bytes()), "correct horse", out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "files", "2026", "12", "a.jpg")); string(b) != "photo" {
		t.Fatal("file missing")
	}
	rdb, _ := sql.Open("sqlite", filepath.Join(out, "app.db"))
	defer rdb.Close()
	var x string
	if err := rdb.QueryRow(`SELECT x FROM t`).Scan(&x); err != nil || x != "hello" {
		t.Fatalf("db: %q %v", x, err)
	}
	if _, err := os.Stat(filepath.Join(out, "keys", "secret.key")); err != nil {
		t.Fatal("key missing")
	}
}

func testRotation(t *testing.T, tg Target) {
	ctx := context.Background()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		name := FileName(base.Add(time.Duration(i) * 24 * time.Hour))
		if err := tg.Put(ctx, name, bytes.NewReader([]byte("x")), 1); err != nil {
			t.Fatal(err)
		}
	}
	tg.Put(ctx, "unrelated.txt", bytes.NewReader([]byte("x")), 1)
	del, err := Rotate(ctx, tg, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(del) != 2 || del[0] != FileName(base) {
		t.Fatalf("deleted %v", del)
	}
	names, _ := tg.List(ctx)
	if len(names) != 3 || names[2] != FileName(base.Add(96*time.Hour)) {
		t.Fatalf("left %v", names)
	}
	rc, err := tg.Get(ctx, names[0])
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "x" {
		t.Fatal("content")
	}
}

func TestLocalTarget(t *testing.T) {
	tg, err := Open(Config{Type: "local", Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	testRotation(t, tg)
}

func TestWebDAVTarget(t *testing.T) {
	h := &webdav.Handler{FileSystem: webdav.NewMemFS(), LockSystem: webdav.NewMemLS()}
	srv := httptest.NewServer(h)
	defer srv.Close()
	tg, err := Open(Config{Type: "webdav", URL: srv.URL + "/backups"})
	if err != nil {
		t.Fatal(err)
	}
	testRotation(t, tg)
}

func TestExtractRejectsForeignArchive(t *testing.T) {
	if _, err := Extract(bytes.NewReader([]byte("garbage")), "p", t.TempDir()); err == nil {
		t.Fatal("expected error")
	}
}

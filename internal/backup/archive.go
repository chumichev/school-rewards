// Package backup builds encrypted archives of the data volume and ships them to
// destinations (local folder, S3-compatible storage, WebDAV) with rotation (ТЗ §8.3).
//
// Archive layout (tar.gz, then age-encrypted with a passphrase):
//
//	manifest.json        version and creation time
//	app.db               consistent snapshot made with VACUUM INTO
//	keys/secret.key      key that decrypts stored credentials
//	files/...            uploaded photos and avatars
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
)

const (
	Prefix = "school-rewards-"
	Suffix = ".tar.gz.age"
)

type Manifest struct {
	Format    int    `json:"format"`
	CreatedAt string `json:"created_at"`
	Version   string `json:"app_version"`
}

// FileName returns the archive name for a moment; names sort chronologically.
func FileName(t time.Time) string { return Prefix + t.UTC().Format("20060102-150405") + Suffix }

// IsArchiveName reports whether name looks like one of our archives.
func IsArchiveName(name string) bool {
	return strings.HasPrefix(name, Prefix) && strings.HasSuffix(name, Suffix) && !strings.ContainsAny(name, "/\\")
}

// Create writes an encrypted archive of dataDir (database snapshot + files + key) to w.
func Create(ctx context.Context, db *sql.DB, dataDir, passphrase, version string, w io.Writer) error {
	if passphrase == "" {
		return errors.New("не задан пароль шифрования копий")
	}
	tmp, err := os.MkdirTemp(dataDir, ".backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	snap := filepath.Join(tmp, "app.db")
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, snap); err != nil {
		return fmt.Errorf("снимок базы: %w", err)
	}

	rcp, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return err
	}
	rcp.SetWorkFactor(15)
	enc, err := age.Encrypt(w, rcp)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(enc)
	tw := tar.NewWriter(gz)

	man, _ := json.Marshal(Manifest{Format: 1, CreatedAt: time.Now().UTC().Format(time.RFC3339), Version: version})
	if err := writeBytes(tw, "manifest.json", man); err != nil {
		return err
	}
	if err := writeFile(tw, "app.db", snap); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dataDir, "keys", "secret.key")); err == nil {
		if err := writeFile(tw, "keys/secret.key", filepath.Join(dataDir, "keys", "secret.key")); err != nil {
			return err
		}
	}
	filesDir := filepath.Join(dataDir, "files")
	err = filepath.WalkDir(filesDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dataDir, p)
		return writeFile(tw, filepath.ToSlash(rel), p)
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	return enc.Close()
}

func writeBytes(tw *tar.Writer, name string, b []byte) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(b)), ModTime: time.Now()}); err != nil {
		return err
	}
	_, err := tw.Write(b)
	return err
}

func writeFile(tw *tar.Writer, name, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: st.Size(), ModTime: st.ModTime()}); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}

var ErrWrongPassphrase = errors.New("неверный пароль шифрования или повреждённый архив")

// Extract decrypts an archive into dir (which must be empty) and validates it.
func Extract(r io.Reader, passphrase, dir string) (*Manifest, error) {
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, err
	}
	dec, err := age.Decrypt(r, id)
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	gz, err := gzip.NewReader(dec)
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	tr := tar.NewReader(gz)
	var man *Manifest
	hasDB := false
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("архив повреждён: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		name := filepath.FromSlash(h.Name)
		switch {
		case h.Name == "manifest.json":
			man = &Manifest{}
			if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(man); err != nil {
				return nil, fmt.Errorf("архив повреждён: %w", err)
			}
			continue
		case h.Name == "app.db":
			hasDB = true
		case h.Name == "keys/secret.key", strings.HasPrefix(h.Name, "files/"):
		default:
			continue // ignore anything unexpected
		}
		// os.Root confines writes to dir, so "../" names can't escape it.
		if d := filepath.Dir(name); d != "." {
			if err := root.MkdirAll(d, 0o700); err != nil {
				return nil, err
			}
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(f, tr); err != nil {
			f.Close()
			return nil, fmt.Errorf("архив повреждён: %w", err)
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
	}
	if man == nil || !hasDB {
		return nil, errors.New("это не резервная копия приложения")
	}
	return man, nil
}

package backup

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Target is a place archives are pushed to.
type Target interface {
	Put(ctx context.Context, name string, r io.Reader, size int64) error
	List(ctx context.Context) ([]string, error) // archive names
	Get(ctx context.Context, name string) (io.ReadCloser, error)
	Delete(ctx context.Context, name string) error
}

// Config describes one destination. Secrets are plain here; the app stores them sealed.
type Config struct {
	Type string `json:"type"` // local | s3 | webdav
	Name string `json:"name"` // shown in the UI

	Path string `json:"path,omitempty"` // local

	Endpoint  string `json:"endpoint,omitempty"` // s3: host[:port], e.g. s3.eu-central-003.backblazeb2.com
	Region    string `json:"region,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	Prefix    string `json:"prefix,omitempty"`
	AccessKey string `json:"access_key,omitempty"`
	SecretKey string `json:"-"`
	Insecure  bool   `json:"insecure,omitempty"` // s3 over plain http (local MinIO)

	URL      string `json:"url,omitempty"` // webdav folder, e.g. https://webdav.yandex.ru/backups/
	Username string `json:"username,omitempty"`
	Password string `json:"-"`
}

func (c Config) Validate() error {
	switch c.Type {
	case "local":
		if c.Path == "" || !filepath.IsAbs(c.Path) {
			return errors.New("для локальной папки нужен абсолютный путь")
		}
	case "s3":
		if c.Endpoint == "" || c.Bucket == "" || c.AccessKey == "" {
			return errors.New("для S3 нужны адрес, бакет и ключ доступа")
		}
	case "webdav":
		u, err := url.Parse(c.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return errors.New("для WebDAV нужен адрес папки http(s)://…")
		}
	default:
		return fmt.Errorf("неизвестный тип хранилища %q", c.Type)
	}
	return nil
}

// Open builds a target from its config.
func Open(c Config) (Target, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	switch c.Type {
	case "local":
		return &localTarget{dir: c.Path}, nil
	case "s3":
		cl, err := minio.New(c.Endpoint, &minio.Options{
			Creds:  credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
			Secure: !c.Insecure,
			Region: c.Region,
		})
		if err != nil {
			return nil, err
		}
		p := strings.Trim(c.Prefix, "/")
		if p != "" {
			p += "/"
		}
		return &s3Target{cl: cl, bucket: c.Bucket, prefix: p}, nil
	default:
		u := c.URL
		if !strings.HasSuffix(u, "/") {
			u += "/"
		}
		return &webdavTarget{base: u, user: c.Username, pass: c.Password, http: &http.Client{Timeout: 30 * time.Minute}}, nil
	}
}

// Rotate keeps the newest keep archives on a target and deletes the rest.
func Rotate(ctx context.Context, t Target, keep int) (deleted []string, err error) {
	names, err := t.List(ctx)
	if err != nil {
		return nil, err
	}
	sort.Strings(names) // names embed the UTC timestamp
	for len(names) > keep {
		if err := t.Delete(ctx, names[0]); err != nil {
			return deleted, err
		}
		deleted = append(deleted, names[0])
		names = names[1:]
	}
	return deleted, nil
}

func filterArchives(names []string) []string {
	out := []string{}
	for _, n := range names {
		if IsArchiveName(n) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// --- local folder (mounted volume, NAS share) ---

type localTarget struct{ dir string }

func (l *localTarget) Put(ctx context.Context, name string, r io.Reader, _ int64) error {
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(l.dir, "."+name+".part")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(l.dir, name))
}

func (l *localTarget) List(ctx context.Context) ([]string, error) {
	ents, err := os.ReadDir(l.dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return filterArchives(names), nil
}

func (l *localTarget) Get(ctx context.Context, name string) (io.ReadCloser, error) {
	if !IsArchiveName(name) {
		return nil, os.ErrNotExist
	}
	return os.Open(filepath.Join(l.dir, name))
}

func (l *localTarget) Delete(ctx context.Context, name string) error {
	if !IsArchiveName(name) {
		return os.ErrNotExist
	}
	return os.Remove(filepath.Join(l.dir, name))
}

// --- S3-compatible (Backblaze B2, Yandex Object Storage, MinIO) ---

type s3Target struct {
	cl     *minio.Client
	bucket string
	prefix string
}

func (s *s3Target) Put(ctx context.Context, name string, r io.Reader, size int64) error {
	_, err := s.cl.PutObject(ctx, s.bucket, s.prefix+name, r, size, minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return err
}

func (s *s3Target) List(ctx context.Context) ([]string, error) {
	var names []string
	for obj := range s.cl.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: s.prefix}) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		names = append(names, strings.TrimPrefix(obj.Key, s.prefix))
	}
	return filterArchives(names), nil
}

func (s *s3Target) Get(ctx context.Context, name string) (io.ReadCloser, error) {
	return s.cl.GetObject(ctx, s.bucket, s.prefix+name, minio.GetObjectOptions{})
}

func (s *s3Target) Delete(ctx context.Context, name string) error {
	return s.cl.RemoveObject(ctx, s.bucket, s.prefix+name, minio.RemoveObjectOptions{})
}

// --- WebDAV (Yandex Disk, Nextcloud) ---

type webdavTarget struct {
	base, user, pass string
	http             *http.Client
}

func (w *webdavTarget) req(ctx context.Context, method, name string, body io.Reader, size int64, hdr map[string]string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, method, w.base+url.PathEscape(name), body)
	if err != nil {
		return nil, err
	}
	if size >= 0 && body != nil {
		r.ContentLength = size
	}
	if w.user != "" {
		r.SetBasicAuth(w.user, w.pass)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	return w.http.Do(r)
}

func (w *webdavTarget) Put(ctx context.Context, name string, r io.Reader, size int64) error {
	// Create the folder if needed; 405 means it already exists.
	if res, err := w.req(ctx, "MKCOL", "", nil, -1, nil); err == nil {
		res.Body.Close()
	}
	res, err := w.req(ctx, http.MethodPut, name, r, size, map[string]string{"Content-Type": "application/octet-stream"})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("WebDAV PUT: %s", res.Status)
	}
	return nil
}

type davMultistatus struct {
	Responses []struct {
		Href string `xml:"href"`
	} `xml:"response"`
}

func (w *webdavTarget) List(ctx context.Context) ([]string, error) {
	body := `<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`
	res, err := w.req(ctx, "PROPFIND", "", bytes.NewReader([]byte(body)), int64(len(body)), map[string]string{"Depth": "1", "Content-Type": "application/xml"})
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return []string{}, nil
	}
	if res.StatusCode != 207 {
		return nil, fmt.Errorf("WebDAV PROPFIND: %s", res.Status)
	}
	var ms davMultistatus
	if err := xml.NewDecoder(io.LimitReader(res.Body, 10<<20)).Decode(&ms); err != nil {
		return nil, err
	}
	var names []string
	for _, r := range ms.Responses {
		h, err := url.PathUnescape(r.Href)
		if err != nil {
			continue
		}
		names = append(names, path.Base(strings.TrimRight(h, "/")))
	}
	return filterArchives(names), nil
}

func (w *webdavTarget) Get(ctx context.Context, name string) (io.ReadCloser, error) {
	res, err := w.req(ctx, http.MethodGet, name, nil, -1, nil)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("WebDAV GET: %s", res.Status)
	}
	return res.Body, nil
}

func (w *webdavTarget) Delete(ctx context.Context, name string) error {
	res, err := w.req(ctx, http.MethodDelete, name, nil, -1, nil)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode/100 != 2 && res.StatusCode != 404 {
		return fmt.Errorf("WebDAV DELETE: %s", res.Status)
	}
	return nil
}

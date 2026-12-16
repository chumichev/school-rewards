package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/chumichev/school-rewards/internal/files"
)

type File struct {
	ID        int64   `json:"id"`
	OwnerID   int64   `json:"owner_id"`
	ChildID   *int64  `json:"child_id"`
	Kind      string  `json:"kind"`
	GradeID   *int64  `json:"grade_id"`
	Caption   string  `json:"caption"`
	Size      int64   `json:"size"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	CreatedAt string  `json:"created_at"`
	path      string
	thumbPath string
}

type Upload struct {
	Kind    string // "avatar" | "photo"
	UserID  int64  // avatar: whose avatar (default: uploader)
	ChildID int64  // photo: whose photo (child uploading: themselves)
	GradeID int64  // photo: optional grade it belongs to
	Caption string
	Data    []byte
}

func (a *App) filesDir() string { return filepath.Join(a.DataDir, "files") }

const fileCols = `id, owner_id, child_id, kind, grade_id, COALESCE(caption,''), size, width, height, created_at, path, thumb_path`

func scanFile(sc interface{ Scan(...any) error }) (*File, error) {
	f := &File{}
	return f, sc.Scan(&f.ID, &f.OwnerID, &f.ChildID, &f.Kind, &f.GradeID, &f.Caption, &f.Size, &f.Width, &f.Height, &f.CreatedAt, &f.path, &f.thumbPath)
}

// SaveUpload validates rights and limits, cleans the image and stores it (ТЗ §8.1).
func (a *App) SaveUpload(ctx context.Context, actor *User, up Upload) (*File, error) {
	g, err := a.General(ctx)
	if err != nil {
		return nil, err
	}
	if int64(len(up.Data)) > g.MaxFileSize {
		return nil, Invalid("file_too_large", "Файл больше допустимого размера")
	}
	var childID any
	maxSide, thumbSide := 2048, 400
	switch up.Kind {
	case "avatar":
		if up.UserID == 0 {
			up.UserID = actor.ID
		}
		if up.UserID != actor.ID {
			target, err := a.userByID(ctx, a.DB, up.UserID)
			if err != nil {
				return nil, err
			}
			if !actor.IsAdmin() && !(actor.IsParent() && target.Role == RoleChild) {
				return nil, ErrForbidden
			}
		}
		maxSide, thumbSide = 512, 128
	case "photo":
		if actor.Role == RoleChild {
			up.ChildID = actor.ID
		}
		if !actor.IsParent() && actor.Role != RoleChild {
			return nil, ErrForbidden
		}
		if err := a.requireChild(ctx, actor, up.ChildID); err != nil {
			return nil, err
		}
		childID = up.ChildID
		if up.GradeID > 0 {
			gr, err := a.gradeByID(ctx, a.DB, up.GradeID)
			if err != nil || gr.ChildID != up.ChildID {
				return nil, Invalid("bad_grade", "Оценка не найдена")
			}
		}
	default:
		return nil, Invalid("bad_kind", "Тип файла: avatar или photo")
	}
	up.Caption = strings.TrimSpace(up.Caption)
	if len([]rune(up.Caption)) > 200 {
		return nil, Invalid("bad_caption", "Подпись — до 200 символов")
	}
	p, err := files.Process(up.Data, maxSide, thumbSide)
	if err != nil {
		return nil, Invalid("bad_image", err.Error())
	}
	var used int64
	if err := a.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(size),0) FROM files WHERE deleted_at IS NULL`).Scan(&used); err != nil {
		return nil, err
	}
	size := int64(len(p.Full) + len(p.Thumb))
	if used+size > g.FilesQuota {
		return nil, Invalid("quota_exceeded", "Закончилось место для файлов. Админ может увеличить квоту")
	}

	rel, err := a.writeFilePair(p)
	if err != nil {
		return nil, err
	}
	var id int64
	err = a.tx(ctx, func(tx *sql.Tx) error {
		var grade any
		if up.GradeID > 0 {
			grade = up.GradeID
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO files(owner_id, child_id, kind, grade_id, caption, mime, size, width, height, path, thumb_path, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			actor.ID, childID, up.Kind, grade, nullStr(up.Caption), "image/jpeg", size, p.Width, p.Height, rel[0], rel[1], a.now())
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		if up.Kind == "avatar" {
			var old sql.NullInt64
			tx.QueryRowContext(ctx, `SELECT avatar_file_id FROM users WHERE id=?`, up.UserID).Scan(&old)
			if _, err := tx.ExecContext(ctx, `UPDATE users SET avatar_file_id=?, updated_at=? WHERE id=?`, id, a.now(), up.UserID); err != nil {
				return err
			}
			if old.Valid {
				if _, err := tx.ExecContext(ctx, `UPDATE files SET deleted_at=? WHERE id=?`, a.now(), old.Int64); err != nil {
					return err
				}
			}
		}
		cid := int64(0)
		if up.Kind == "photo" {
			cid = up.ChildID
		}
		return a.audit(ctx, tx, actor, "file", id, "create", cid, nil, map[string]any{"kind": up.Kind, "user_id": up.UserID, "grade_id": up.GradeID, "caption": up.Caption})
	})
	if err != nil {
		os.Remove(filepath.Join(a.filesDir(), rel[0]))
		os.Remove(filepath.Join(a.filesDir(), rel[1]))
		return nil, err
	}
	a.purgeDeletedFiles(ctx)
	return a.fileByID(ctx, id)
}

func (a *App) writeFilePair(p *files.Processed) ([2]string, error) {
	var rel [2]string
	sub := a.Clock.Now().UTC().Format("2006/01")
	dir := filepath.Join(a.filesDir(), filepath.FromSlash(sub))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return rel, err
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return rel, err
	}
	name := hex.EncodeToString(b)
	rel[0] = sub + "/" + name + ".jpg"
	rel[1] = sub + "/" + name + "_t.jpg"
	for i, data := range [][]byte{p.Full, p.Thumb} {
		if err := os.WriteFile(filepath.Join(a.filesDir(), filepath.FromSlash(rel[i])), data, 0o600); err != nil {
			return rel, err
		}
	}
	return rel, nil
}

func (a *App) fileByID(ctx context.Context, id int64) (*File, error) {
	f, err := scanFile(a.DB.QueryRowContext(ctx, `SELECT `+fileCols+` FROM files WHERE id=? AND deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, NotFound("file_not_found", "Файл не найден")
	}
	return f, err
}

// canSeeFile: photos follow the child access rule; avatars are visible to the family.
func canSeeFile(u *User, f *File) bool {
	if f.Kind == "photo" {
		return f.ChildID != nil && u.CanViewChild(*f.ChildID)
	}
	return true
}

// OpenFile returns the on-disk path of a file (or its thumbnail) after an access check.
func (a *App) OpenFile(ctx context.Context, viewer *User, id int64, thumb bool) (string, *File, error) {
	f, err := a.fileByID(ctx, id)
	if err != nil {
		return "", nil, err
	}
	if !canSeeFile(viewer, f) {
		return "", nil, NotFound("file_not_found", "Файл не найден")
	}
	rel := f.path
	if thumb {
		rel = f.thumbPath
	}
	return filepath.Join(a.filesDir(), filepath.FromSlash(rel)), f, nil
}

func (a *App) ListChildFiles(ctx context.Context, viewer *User, childID, gradeID int64) ([]*File, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	q := `SELECT ` + fileCols + ` FROM files WHERE deleted_at IS NULL AND kind='photo' AND child_id=?`
	args := []any{childID}
	if gradeID > 0 {
		q += ` AND grade_id=?`
		args = append(args, gradeID)
	}
	rows, err := a.DB.QueryContext(ctx, q+` ORDER BY created_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*File{}
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DeleteFile: the uploader or a parent may delete a photo.
func (a *App) DeleteFile(ctx context.Context, actor *User, id int64) error {
	f, err := a.fileByID(ctx, id)
	if err != nil {
		return err
	}
	if !canSeeFile(actor, f) || !(actor.IsParent() || f.OwnerID == actor.ID) {
		return ErrForbidden
	}
	err = a.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE files SET deleted_at=? WHERE id=?`, a.now(), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET avatar_file_id=NULL WHERE avatar_file_id=?`, id); err != nil {
			return err
		}
		cid := int64(0)
		if f.ChildID != nil {
			cid = *f.ChildID
		}
		return a.audit(ctx, tx, actor, "file", id, "delete", cid, map[string]any{"kind": f.Kind, "caption": f.Caption}, nil)
	})
	if err == nil {
		a.purgeDeletedFiles(ctx)
	}
	return err
}

// purgeDeletedFiles removes the bytes of deleted files from disk; metadata stays for the journal.
func (a *App) purgeDeletedFiles(ctx context.Context) {
	rows, err := a.DB.QueryContext(ctx, `SELECT id, path, thumb_path FROM files WHERE deleted_at IS NOT NULL AND path<>''`)
	if err != nil {
		return
	}
	type item struct {
		id    int64
		paths [2]string
	}
	var items []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.id, &it.paths[0], &it.paths[1]) == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	for _, it := range items {
		for _, p := range it.paths {
			os.Remove(filepath.Join(a.filesDir(), filepath.FromSlash(p)))
		}
		a.DB.ExecContext(ctx, `UPDATE files SET path='', thumb_path='' WHERE id=?`, it.id)
	}
}

// FilesUsage reports the space used, for the admin screen.
func (a *App) FilesUsage(ctx context.Context, actor *User) (map[string]int64, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	var used, count int64
	if err := a.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(size),0), COUNT(*) FROM files WHERE deleted_at IS NULL`).Scan(&used, &count); err != nil {
		return nil, err
	}
	g, err := a.General(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]int64{"used": used, "count": count, "quota": g.FilesQuota, "max_file_size": g.MaxFileSize}, nil
}


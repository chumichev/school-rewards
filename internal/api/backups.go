package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/chumichev/school-rewards/internal/app"
)

func (s *Server) handleGetBackupSettings(w http.ResponseWriter, r *http.Request, u *app.User) {
	v, err := s.App.BackupSettings(r.Context(), u)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handlePutBackupSettings(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.BackupSettingsInput
	if !decode(w, r, &in) {
		return
	}
	v, err := s.App.UpdateBackupSettings(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleBackupRuns(w http.ResponseWriter, r *http.Request, u *app.User) {
	v, err := s.App.BackupRuns(r.Context(), u)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleBackupNow(w http.ResponseWriter, r *http.Request, u *app.User) {
	v, err := s.App.BackupNow(r.Context(), u)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleTargetArchives(w http.ResponseWriter, r *http.Request, u *app.User) {
	idx, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil {
		badID(w)
		return
	}
	v, err := s.App.TargetArchives(r.Context(), u, idx)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleRestore accepts either a multipart upload (file + passphrase) or JSON
// {target, name, passphrase} to restore from a configured destination. On success the
// server restarts to swap the data in; the reply goes out first.
func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request, u *app.User) {
	if !u.IsAdmin() {
		fail(w, r, app.ErrForbidden)
		return
	}
	var err error
	var created string
	if ct := r.Header.Get("Content-Type"); len(ct) >= 19 && ct[:19] == "multipart/form-data" {
		r.Body = http.MaxBytesReader(w, r.Body, 8<<30)
		f, _, ferr := r.FormFile("file")
		if ferr != nil {
			writeErr(w, http.StatusBadRequest, "no_file", "Прикрепите архив в поле file")
			return
		}
		defer f.Close()
		man, e := s.App.StageRestore(r.Context(), u, f, r.FormValue("passphrase"))
		err = e
		if man != nil {
			created = man.CreatedAt
		}
	} else {
		var in struct {
			Target     int    `json:"target"`
			Name       string `json:"name"`
			Passphrase string `json:"passphrase"`
		}
		if !decode(w, r, &in) {
			return
		}
		man, e := s.App.StageRestoreFromTarget(r.Context(), u, in.Target, in.Name, in.Passphrase)
		err = e
		if man != nil {
			created = man.CreatedAt
		}
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"restoring": true, "archive_created_at": created,
		"message": "Копия проверена. Приложение перезапускается и через минуту откроется с восстановленными данными"})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if s.App.Restart != nil {
		go func() { time.Sleep(500 * time.Millisecond); s.App.Restart() }()
	}
}

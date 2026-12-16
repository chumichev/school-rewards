package api

import (
	"io"
	"net/http"
	"strconv"

	"github.com/chumichev/school-rewards/internal/app"
)

const maxUploadBytes = 64 << 20 // hard cap; the admin-set per-file limit is checked in app

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request, u *app.User) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		fail(w, r, err)
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "no_file", "Прикрепите файл в поле file")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		fail(w, r, err)
		return
	}
	num := func(k string) int64 { n, _ := strconv.ParseInt(r.FormValue(k), 10, 64); return n }
	file, err := s.App.SaveUpload(r.Context(), u, app.Upload{
		Kind: r.FormValue("kind"), UserID: num("user_id"), ChildID: num("child_id"), GradeID: num("grade_id"),
		Caption: r.FormValue("caption"), Data: data,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, file)
}

func (s *Server) handleGetFile(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	path, _, err := s.App.OpenFile(r.Context(), u, id, r.URL.Query().Get("thumb") == "1")
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Disposition", "inline")
	http.ServeFile(w, r, path)
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeleteFile(r.Context(), u, id))
}

func (s *Server) handleChildFiles(w http.ResponseWriter, r *http.Request, u *app.User) {
	child, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	list, err := s.App.ListChildFiles(r.Context(), u, child, qInt(r, "grade_id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleFilesUsage(w http.ResponseWriter, r *http.Request, u *app.User) {
	v, err := s.App.FilesUsage(r.Context(), u)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/chumichev/school-rewards/internal/app"
)

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		json.NewEncoder(w).Encode(v)
	}
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	var b errorBody
	b.Error.Code, b.Error.Message = code, msg
	writeJSON(w, status, b)
}

// fail maps domain errors to HTTP responses; anything else is a 500.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if e, ok := app.AsError(err); ok {
		status := map[app.Kind]int{
			app.KindInvalid:      http.StatusBadRequest,
			app.KindNotFound:     http.StatusNotFound,
			app.KindForbidden:    http.StatusForbidden,
			app.KindConflict:     http.StatusConflict,
			app.KindUnauthorized: http.StatusUnauthorized,
			app.KindLocked:       http.StatusLocked,
			app.KindTooMany:      http.StatusTooManyRequests,
		}[e.Kind]
		if status == 0 {
			status = http.StatusBadRequest
		}
		writeErr(w, status, e.Code, e.Message)
		return
	}
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "Слишком большой запрос")
		return
	}
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeErr(w, http.StatusInternalServerError, "internal", "Внутренняя ошибка сервера")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, "bad_json", "Некорректный JSON: "+err.Error())
		return false
	}
	return true
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

func badID(w http.ResponseWriter) {
	writeErr(w, http.StatusBadRequest, "bad_id", "Некорректный идентификатор")
}

package api

import (
	"net/http"

	"github.com/chumichev/school-rewards/internal/app"
	"github.com/chumichev/school-rewards/internal/push"
)

func (s *Server) pushOff(w http.ResponseWriter) bool {
	if s.Services.Push == nil {
		writeErr(w, http.StatusServiceUnavailable, "push_unavailable", "Push-уведомления недоступны")
		return true
	}
	return false
}

func (s *Server) handlePushKey(w http.ResponseWriter, r *http.Request, u *app.User) {
	if s.pushOff(w) {
		return
	}
	n, err := s.Services.Push.Devices(r.Context(), u.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"public_key": s.Services.Push.PublicKey, "devices": n, "https": s.secureRequest(r)})
}

func (s *Server) handlePushSubscribe(w http.ResponseWriter, r *http.Request, u *app.User) {
	if s.pushOff(w) {
		return
	}
	var sub push.Subscription
	if !decode(w, r, &sub) {
		return
	}
	if err := s.Services.Push.Subscribe(r.Context(), u, sub, r.UserAgent()); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request, u *app.User) {
	if s.pushOff(w) {
		return
	}
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if !decode(w, r, &in) {
		return
	}
	noContent(w, r, s.Services.Push.Unsubscribe(r.Context(), u, in.Endpoint))
}

func (s *Server) handlePushTest(w http.ResponseWriter, r *http.Request, u *app.User) {
	if s.pushOff(w) {
		return
	}
	n, err := s.Services.Push.Push(r.Context(), u.ID, app.Notification{Title: "Проверка уведомлений", Body: "Уведомления работают", URL: "/", Tag: "test"})
	if n == 0 {
		msg := "Нет подписанных устройств"
		if err != nil {
			msg = "Не удалось отправить: " + err.Error()
		}
		writeErr(w, http.StatusBadRequest, "push_failed", msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"sent": n})
}

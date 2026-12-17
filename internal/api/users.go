package api

import (
	"net/http"
	"strconv"

	"github.com/chumichev/school-rewards/internal/app"
)

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request, u *app.User) {
	list, err := s.App.ListUsers(r.Context(), u)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleListChildren(w http.ResponseWriter, r *http.Request, u *app.User) {
	list, err := s.App.ListChildren(r.Context(), u)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetUser(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	got, err := s.App.GetUser(r.Context(), u, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, got)
}

func (s *Server) handleCreateChild(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.NewChild
	if !decode(w, r, &in) {
		return
	}
	c, err := s.App.CreateChild(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var p app.UserPatch
	if !decode(w, r, &p) {
		return
	}
	got, err := s.App.UpdateUser(r.Context(), u, id, p)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, got)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	if err := s.App.DeleteUser(r.Context(), u, id); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSendReset(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	res, err := s.App.SendPasswordReset(r.Context(), u, id, s.baseURL(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// --- invites ---

func (s *Server) handleListInvites(w http.ResponseWriter, r *http.Request, u *app.User) {
	list, err := s.App.ListInvites(r.Context(), u)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.NewInvite
	if !decode(w, r, &in) {
		return
	}
	res, err := s.App.CreateInvite(r.Context(), u, in, s.baseURL(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleResendInvite(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	res, err := s.App.ResendInvite(r.Context(), u, id, s.baseURL(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRevokeInvite(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	if err := s.App.RevokeInvite(r.Context(), u, id); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- settings ---

func (s *Server) handleGetGeneral(w http.ResponseWriter, r *http.Request, u *app.User) {
	g, err := s.App.General(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handlePutGeneral(w http.ResponseWriter, r *http.Request, u *app.User) {
	g, err := s.App.General(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	if !decode(w, r, &g) { // partial update: unspecified fields keep current values
		return
	}
	g, err = s.App.UpdateGeneral(r.Context(), u, g)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handleGetSMTP(w http.ResponseWriter, r *http.Request, u *app.User) {
	v, err := s.App.SMTPSettings(r.Context(), u)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handlePutSMTP(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.SMTPInput
	if !decode(w, r, &in) {
		return
	}
	v, err := s.App.UpdateSMTP(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleTestSMTP(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in struct {
		To string `json:"to"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.App.TestMail(r.Context(), u, in.To); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

// --- audit log ---

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, u *app.User) {
	q := r.URL.Query()
	num := func(k string) int64 { n, _ := strconv.ParseInt(q.Get(k), 10, 64); return n }
	list, err := s.App.AuditLog(r.Context(), u, app.AuditFilter{
		ChildID: num("child_id"), Entity: q.Get("entity"), EntityID: num("entity_id"), ActorID: num("actor_id"), BeforeID: num("before_id"), Limit: int(num("limit")),
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

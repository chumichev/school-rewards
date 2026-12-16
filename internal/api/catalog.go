package api

import (
	"net/http"

	"github.com/chumichev/school-rewards/internal/app"
)

func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request, u *app.User) {
	c, err := s.App.Catalog(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleAddScale(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.NewScaleVersion
	if !decode(w, r, &in) {
		return
	}
	v, err := s.App.AddScaleVersion(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleDeleteScale(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeleteScaleVersion(r.Context(), u, id))
}

func noContent(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func created(w http.ResponseWriter, r *http.Request, id int64, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) handleCreateSubject(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.NewSubject
	if !decode(w, r, &in) {
		return
	}
	id, err := s.App.CreateSubject(r.Context(), u, in)
	created(w, r, id, err)
}

func (s *Server) handleUpdateSubject(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var p app.CatalogItemPatch
	if !decode(w, r, &p) {
		return
	}
	noContent(w, r, s.App.UpdateSubject(r.Context(), u, id, p))
}

func (s *Server) handleDeleteSubject(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeleteSubject(r.Context(), u, id))
}

func (s *Server) handleAddSubjectWeight(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var in app.NewVersion
	if !decode(w, r, &in) {
		return
	}
	vid, err := s.App.AddSubjectWeight(r.Context(), u, id, in)
	created(w, r, vid, err)
}

func (s *Server) handleDeleteSubjectWeight(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok1 := pathID(r, "id")
	vid, ok2 := pathID(r, "vid")
	if !ok1 || !ok2 {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeleteSubjectWeight(r.Context(), u, id, vid))
}

func (s *Server) handleCreateWorkType(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.NewWorkType
	if !decode(w, r, &in) {
		return
	}
	id, err := s.App.CreateWorkType(r.Context(), u, in)
	created(w, r, id, err)
}

func (s *Server) handleUpdateWorkType(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var p app.CatalogItemPatch
	if !decode(w, r, &p) {
		return
	}
	noContent(w, r, s.App.UpdateWorkType(r.Context(), u, id, p))
}

func (s *Server) handleDeleteWorkType(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeleteWorkType(r.Context(), u, id))
}

func (s *Server) handleAddWorkTypeCoef(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var in app.NewVersion
	if !decode(w, r, &in) {
		return
	}
	vid, err := s.App.AddWorkTypeCoef(r.Context(), u, id, in)
	created(w, r, vid, err)
}

func (s *Server) handleDeleteWorkTypeCoef(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok1 := pathID(r, "id")
	vid, ok2 := pathID(r, "vid")
	if !ok1 || !ok2 {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeleteWorkTypeCoef(r.Context(), u, id, vid))
}

func (s *Server) handleCreateYear(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.Year
	if !decode(w, r, &in) {
		return
	}
	in.ID = 0
	y, err := s.App.CreateYear(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, y)
}

func (s *Server) handleUpdateYear(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var in app.Year
	if !decode(w, r, &in) {
		return
	}
	in.ID = id
	y, err := s.App.UpdateYear(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, y)
}

func (s *Server) handleDeleteYear(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeleteYear(r.Context(), u, id))
}

func (s *Server) handleCreatePeriod(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var in app.Period
	if !decode(w, r, &in) {
		return
	}
	in.ID, in.YearID = 0, id
	p, err := s.App.CreatePeriod(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePeriod(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var in app.Period
	if !decode(w, r, &in) {
		return
	}
	in.ID = id
	p, err := s.App.UpdatePeriod(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePeriod(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeletePeriod(r.Context(), u, id))
}

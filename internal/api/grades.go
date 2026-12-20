package api

import (
	"net/http"
	"strconv"

	"github.com/chumichev/school-rewards/internal/app"
)

func qInt(r *http.Request, k string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(k), 10, 64)
	return n
}

func (s *Server) handlePreviewGrade(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.GradeInput
	if !decode(w, r, &in) {
		return
	}
	b, err := s.App.PreviewGrade(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// handleCreateGrades accepts {"grades":[...]} for a batch, or a single grade object.
func (s *Server) handleCreateGrades(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in struct {
		app.GradeInput
		Grades []app.GradeInput `json:"grades"`
	}
	if !decode(w, r, &in) {
		return
	}
	list := in.Grades
	if list == nil {
		list = []app.GradeInput{in.GradeInput}
	}
	out, err := s.App.CreateGrades(r.Context(), u, list)
	if err != nil {
		fail(w, r, err)
		return
	}
	if in.Grades == nil {
		writeJSON(w, http.StatusCreated, out[0])
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) handleGetGrade(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	g, err := s.App.GetGrade(r.Context(), u, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handleUpdateGrade(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var in app.GradeInput
	if !decode(w, r, &in) {
		return
	}
	g, err := s.App.UpdateGrade(r.Context(), u, id, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handleDeleteGrade(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeleteGrade(r.Context(), u, id))
}

func (s *Server) handleListGrades(w http.ResponseWriter, r *http.Request, u *app.User) {
	child, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	q := r.URL.Query()
	f := app.GradeFilter{
		ChildID: child, YearID: qInt(r, "year_id"), From: q.Get("from"), To: q.Get("to"),
		SubjectID: qInt(r, "subject_id"), WorkTypeID: qInt(r, "work_type_id"), Value: int(qInt(r, "value")),
		Limit: int(qInt(r, "limit")), Offset: int(qInt(r, "offset")),
	}
	if v := q.Get("final"); v != "" {
		b := v == "1" || v == "true"
		f.Final = &b
	}
	page, err := s.App.ListGrades(r.Context(), u, f)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// --- payouts and balance ---

func (s *Server) handleCreatePayout(w http.ResponseWriter, r *http.Request, u *app.User) {
	var in app.PayoutInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.App.CreatePayout(r.Context(), u, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePayout(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	var in app.PayoutInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.App.UpdatePayout(r.Context(), u, id, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePayout(w http.ResponseWriter, r *http.Request, u *app.User) {
	id, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	noContent(w, r, s.App.DeletePayout(r.Context(), u, id))
}

func (s *Server) handleListPayouts(w http.ResponseWriter, r *http.Request, u *app.User) {
	child, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	list, err := s.App.ListPayouts(r.Context(), u, child, qInt(r, "year_id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleBalance(w http.ResponseWriter, r *http.Request, u *app.User) {
	child, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	b, err := s.App.Balance(r.Context(), u, child, qInt(r, "year_id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleBalances(w http.ResponseWriter, r *http.Request, u *app.User) {
	child, ok := pathID(r, "id")
	if !ok {
		badID(w)
		return
	}
	list, err := s.App.Balances(r.Context(), u, child)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// --- per-child subject lists ---

func (s *Server) handleGetChildSubjects(w http.ResponseWriter, r *http.Request, u *app.User) {
	child, ok1 := pathID(r, "id")
	year, ok2 := pathID(r, "year")
	if !ok1 || !ok2 {
		badID(w)
		return
	}
	ids, err := s.App.ChildSubjects(r.Context(), u, child, year)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subject_ids": ids})
}

func (s *Server) handlePutChildSubjects(w http.ResponseWriter, r *http.Request, u *app.User) {
	child, ok1 := pathID(r, "id")
	year, ok2 := pathID(r, "year")
	if !ok1 || !ok2 {
		badID(w)
		return
	}
	var in struct {
		SubjectIDs   []int64 `json:"subject_ids"`
		CopyFromYear int64   `json:"copy_from_year_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	ids := in.SubjectIDs
	var err error
	if in.CopyFromYear > 0 {
		ids, err = s.App.CopyChildSubjects(r.Context(), u, child, in.CopyFromYear, year)
	} else {
		err = s.App.SetChildSubjects(r.Context(), u, child, year, ids)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subject_ids": ids})
}

// --- analytics ---

func rangeFrom(r *http.Request) app.Range {
	q := r.URL.Query()
	return app.Range{YearID: qInt(r, "year_id"), PeriodID: qInt(r, "period_id"), From: q.Get("from"), To: q.Get("to")}
}

func (s *Server) analytics(fn func(r *http.Request, u *app.User, child int64) (any, error)) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, u *app.User) {
		child, ok := pathID(r, "id")
		if !ok {
			badID(w)
			return
		}
		v, err := fn(r, u, child)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	}
}

func (s *Server) analyticsRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/children/{id}/analytics/summary", s.auth(s.analytics(func(r *http.Request, u *app.User, c int64) (any, error) {
		return s.App.AnalyticsSummary(r.Context(), u, c, rangeFrom(r))
	})))
	m.HandleFunc("GET /api/children/{id}/analytics/trend", s.auth(s.analytics(func(r *http.Request, u *app.User, c int64) (any, error) {
		return s.App.AnalyticsTrend(r.Context(), u, c, rangeFrom(r))
	})))
	m.HandleFunc("GET /api/children/{id}/analytics/forecast", s.auth(s.analytics(func(r *http.Request, u *app.User, c int64) (any, error) {
		return s.App.AnalyticsForecast(r.Context(), u, c, qInt(r, "period_id"))
	})))
	m.HandleFunc("GET /api/children/{id}/analytics/compare", s.auth(s.analytics(func(r *http.Request, u *app.User, c int64) (any, error) {
		return s.App.AnalyticsCompare(r.Context(), u, c, r.URL.Query().Get("kind"))
	})))
	m.HandleFunc("GET /api/children/{id}/analytics/balance", s.auth(s.analytics(func(r *http.Request, u *app.User, c int64) (any, error) {
		return s.App.AnalyticsBalance(r.Context(), u, c, qInt(r, "year_id"))
	})))
	m.HandleFunc("GET /api/children/{id}/analytics/ledger", s.auth(s.analytics(func(r *http.Request, u *app.User, c int64) (any, error) {
		return s.App.AnalyticsLedger(r.Context(), u, c, qInt(r, "year_id"))
	})))
	m.HandleFunc("GET /api/children/{id}/analytics/attention", s.auth(s.analytics(func(r *http.Request, u *app.User, c int64) (any, error) {
		return s.App.AnalyticsAttention(r.Context(), u, c)
	})))
}

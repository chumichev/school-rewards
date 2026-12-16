package api

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /api/health", s.handleHealth)

	// first run, sign-in, invites, password reset
	m.HandleFunc("GET /api/setup", s.handleSetupStatus)
	m.HandleFunc("POST /api/setup", s.public(s.handleSetup))
	m.HandleFunc("POST /api/auth/login", s.public(s.handleLogin))
	m.HandleFunc("POST /api/auth/logout", s.auth(s.handleLogout))
	m.HandleFunc("GET /api/auth/me", s.auth(s.handleMe))
	m.HandleFunc("PATCH /api/auth/me", s.auth(s.handleUpdateMe))
	m.HandleFunc("GET /api/invite-tokens/{token}", s.handleInviteInfo)
	m.HandleFunc("POST /api/invite-tokens/{token}", s.public(s.handleAcceptInvite))
	m.HandleFunc("POST /api/password-reset/{token}", s.public(s.handleResetPassword))

	// users and invites
	m.HandleFunc("GET /api/users", s.auth(s.handleListUsers))
	m.HandleFunc("GET /api/users/{id}", s.auth(s.handleGetUser))
	m.HandleFunc("PATCH /api/users/{id}", s.auth(s.handleUpdateUser))
	m.HandleFunc("DELETE /api/users/{id}", s.auth(s.handleDeleteUser))
	m.HandleFunc("POST /api/users/{id}/password-reset", s.auth(s.handleSendReset))
	m.HandleFunc("GET /api/children", s.auth(s.handleListChildren))
	m.HandleFunc("POST /api/children", s.auth(s.handleCreateChild))
	m.HandleFunc("GET /api/invites", s.auth(s.handleListInvites))
	m.HandleFunc("POST /api/invites", s.auth(s.handleCreateInvite))
	m.HandleFunc("POST /api/invites/{id}/resend", s.auth(s.handleResendInvite))
	m.HandleFunc("DELETE /api/invites/{id}", s.auth(s.handleRevokeInvite))

	// settings
	m.HandleFunc("GET /api/settings", s.auth(s.handleGetGeneral))
	m.HandleFunc("PATCH /api/settings", s.auth(s.handlePutGeneral))
	m.HandleFunc("GET /api/settings/smtp", s.auth(s.handleGetSMTP))
	m.HandleFunc("PUT /api/settings/smtp", s.auth(s.handlePutSMTP))
	m.HandleFunc("POST /api/settings/smtp/test", s.auth(s.handleTestSMTP))

	// catalogs with versions
	m.HandleFunc("GET /api/catalog", s.auth(s.handleCatalog))
	m.HandleFunc("POST /api/scale-versions", s.auth(s.handleAddScale))
	m.HandleFunc("DELETE /api/scale-versions/{id}", s.auth(s.handleDeleteScale))
	m.HandleFunc("POST /api/subjects", s.auth(s.handleCreateSubject))
	m.HandleFunc("PATCH /api/subjects/{id}", s.auth(s.handleUpdateSubject))
	m.HandleFunc("DELETE /api/subjects/{id}", s.auth(s.handleDeleteSubject))
	m.HandleFunc("POST /api/subjects/{id}/weights", s.auth(s.handleAddSubjectWeight))
	m.HandleFunc("DELETE /api/subjects/{id}/weights/{vid}", s.auth(s.handleDeleteSubjectWeight))
	m.HandleFunc("POST /api/work-types", s.auth(s.handleCreateWorkType))
	m.HandleFunc("PATCH /api/work-types/{id}", s.auth(s.handleUpdateWorkType))
	m.HandleFunc("DELETE /api/work-types/{id}", s.auth(s.handleDeleteWorkType))
	m.HandleFunc("POST /api/work-types/{id}/coefs", s.auth(s.handleAddWorkTypeCoef))
	m.HandleFunc("DELETE /api/work-types/{id}/coefs/{vid}", s.auth(s.handleDeleteWorkTypeCoef))
	m.HandleFunc("POST /api/years", s.auth(s.handleCreateYear))
	m.HandleFunc("PUT /api/years/{id}", s.auth(s.handleUpdateYear))
	m.HandleFunc("DELETE /api/years/{id}", s.auth(s.handleDeleteYear))
	m.HandleFunc("POST /api/years/{id}/periods", s.auth(s.handleCreatePeriod))
	m.HandleFunc("PUT /api/periods/{id}", s.auth(s.handleUpdatePeriod))
	m.HandleFunc("DELETE /api/periods/{id}", s.auth(s.handleDeletePeriod))

	// audit log
	m.HandleFunc("GET /api/audit", s.auth(s.handleAudit))

	m.HandleFunc("/", s.handleSPA)
}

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

	// grades, payouts, balance
	m.HandleFunc("POST /api/grades/preview", s.auth(s.handlePreviewGrade))
	m.HandleFunc("POST /api/grades", s.auth(s.handleCreateGrades))
	m.HandleFunc("GET /api/grades/{id}", s.auth(s.handleGetGrade))
	m.HandleFunc("PUT /api/grades/{id}", s.auth(s.handleUpdateGrade))
	m.HandleFunc("DELETE /api/grades/{id}", s.auth(s.handleDeleteGrade))
	m.HandleFunc("GET /api/children/{id}/grades", s.auth(s.handleListGrades))
	m.HandleFunc("POST /api/payouts", s.auth(s.handleCreatePayout))
	m.HandleFunc("PUT /api/payouts/{id}", s.auth(s.handleUpdatePayout))
	m.HandleFunc("DELETE /api/payouts/{id}", s.auth(s.handleDeletePayout))
	m.HandleFunc("GET /api/children/{id}/payouts", s.auth(s.handleListPayouts))
	m.HandleFunc("GET /api/children/{id}/balance", s.auth(s.handleBalance))
	m.HandleFunc("GET /api/children/{id}/balances", s.auth(s.handleBalances))
	m.HandleFunc("GET /api/children/{id}/years/{year}/subjects", s.auth(s.handleGetChildSubjects))
	m.HandleFunc("PUT /api/children/{id}/years/{year}/subjects", s.auth(s.handlePutChildSubjects))

	s.analyticsRoutes()

	// files: avatars and photos
	m.HandleFunc("POST /api/files", s.auth(s.handleUpload))
	m.HandleFunc("GET /api/files/usage", s.auth(s.handleFilesUsage))
	m.HandleFunc("GET /api/files/{id}", s.auth(s.handleGetFile))
	m.HandleFunc("DELETE /api/files/{id}", s.auth(s.handleDeleteFile))
	m.HandleFunc("GET /api/children/{id}/files", s.auth(s.handleChildFiles))

	// push notifications
	m.HandleFunc("GET /api/push", s.auth(s.handlePushKey))
	m.HandleFunc("POST /api/push/subscriptions", s.auth(s.handlePushSubscribe))
	m.HandleFunc("DELETE /api/push/subscriptions", s.auth(s.handlePushUnsubscribe))
	m.HandleFunc("POST /api/push/test", s.auth(s.handlePushTest))

	// backups (admin)
	m.HandleFunc("GET /api/backups/settings", s.auth(s.handleGetBackupSettings))
	m.HandleFunc("PUT /api/backups/settings", s.auth(s.handlePutBackupSettings))
	m.HandleFunc("GET /api/backups", s.auth(s.handleBackupRuns))
	m.HandleFunc("POST /api/backups", s.auth(s.handleBackupNow))
	m.HandleFunc("GET /api/backups/targets/{idx}/archives", s.auth(s.handleTargetArchives))
	m.HandleFunc("POST /api/backups/restore", s.auth(s.handleRestore))

	// audit log
	m.HandleFunc("GET /api/audit", s.auth(s.handleAudit))

	m.HandleFunc("/", s.handleSPA)
}

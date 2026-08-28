package server

import "net/http"

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", healthHandler)
	s.mux.HandleFunc("GET /readyz", readyHandler)
	require := s.auth.Required

	s.mux.HandleFunc("GET /api/v1/notifications", require(s.notif.GetNotifications))
	s.mux.HandleFunc("GET /api/v1/notifications/unread-count", require(s.notif.GetUnreadCount))
	s.mux.HandleFunc("PATCH /api/v1/notifications/read", require(s.notif.MarkAsRead))
	s.mux.HandleFunc("PATCH /api/v1/notifications/read-all", require(s.notif.MarkAllAsRead))
	s.mux.HandleFunc("GET /api/v1/notifications/stream", require(s.notif.StreamNotifications))
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func readyHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write([]byte(`{"status":"ready"}`))
}

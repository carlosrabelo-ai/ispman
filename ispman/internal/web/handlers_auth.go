package web

import (
	"net/http"
	"strconv"
	"time"

	"github.com/carlosrabelo/ispman/ispman/internal/auth"
	"github.com/carlosrabelo/ispman/ispman/internal/domain"
)

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if s.store != nil {
		if err := s.store.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (s *Server) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.loginTmpl.ExecuteTemplate(w, "login", map[string]string{})
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	username := r.FormValue("username")
	password := r.FormValue("password")

	op, err := s.store.GetOperatorByUsername(r.Context(), username)
	if err != nil || !op.Active || !auth.VerifyPassword(op.PasswordHash, password) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_ = s.loginTmpl.ExecuteTemplate(w, "login", map[string]string{
			"Username": username,
			"Error":    "Usuário ou senha inválidos.",
		})
		return
	}

	rawToken, err := s.store.CreateSession(r.Context(), op.ID, op.ProviderID, 24*time.Hour)
	if err != nil {
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		_ = s.store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:   sessionCookieName,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) handleSwitchProvider(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if !domain.CanManageAllProviders(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	pid, err := strconv.ParseInt(r.FormValue("provider_id"), 10, 64)
	if err != nil || pid <= 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		_ = s.store.SetSessionProvider(r.Context(), c.Value, pid)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Painel", "dashboard")
	var stats domain.DashboardStats
	if base.Provider.ID > 0 {
		stats, _ = s.store.GetDashboardStats(r.Context(), base.Provider.ID)
	}
	s.render(w, "dashboard.html", struct {
		pageData
		Stats domain.DashboardStats
	}{
		pageData: base,
		Stats:    stats,
	})
}

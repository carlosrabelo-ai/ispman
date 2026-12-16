package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/carlosrabelo/ispman/ispman/internal/config"
	"github.com/carlosrabelo/ispman/ispman/internal/db"
	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/carlosrabelo/ispman/ispman/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/* static/logos/*
var staticFS embed.FS

const sessionCookieName = "ispman_session"

type contextKey string

const (
	ctxSessionKey  contextKey = "session"
	ctxProviderKey contextKey = "provider"
)

// Server serves the ISPMan web UI and REST JSON API.
type Server struct {
	store     *store.Store
	templates map[string]*template.Template
	loginTmpl *template.Template
	mux       *http.ServeMux
}

// NewServer initializes templates and HTTP routes for a Store.
func NewServer(st *store.Store) (*Server, error) {
	funcMap := template.FuncMap{
		"canEditSubscribers":      domain.CanEditSubscribers,
		"canChangePlan":           domain.CanChangePlan,
		"canDeleteSubscribers":    domain.CanDeleteSubscribers,
		"canManageLifecycle":      domain.CanManageLifecycle,
		"canAssignStaticIP":       domain.CanAssignStaticIP,
		"canViewReports":          domain.CanViewReports,
		"canViewFinancialReports": domain.CanViewFinancialReports,
		"canManageProvider":       domain.CanManageProvider,
		"canManageAllProviders":   domain.CanManageAllProviders,
		"derefInt64": func(p *int64) int64 {
			if p == nil {
				return 0
			}
			return *p
		},
		"formatMoney": func(v float64) string {
			return fmt.Sprintf("R$ %.2f", v)
		},
		"urlquery": url.QueryEscape,
	}

	layoutTmpl, err := template.New("layout").Funcs(funcMap).ParseFS(templateFS, "templates/layout.html")
	if err != nil {
		return nil, fmt.Errorf("parse layout template: %w", err)
	}

	loginTmpl, err := template.New("login").Funcs(funcMap).ParseFS(templateFS, "templates/login.html")
	if err != nil {
		return nil, fmt.Errorf("parse login template: %w", err)
	}

	pages := []string{
		"dashboard.html",
		"providers.html",
		"provider_form.html",
		"subscribers.html",
		"subscriber_form.html",
		"subscriber_sheet.html",
		"plans.html",
		"areas.html",
		"nas.html",
		"operators.html",
		"radius_online.html",
		"radius_ips.html",
		"reports.html",
		"report_view.html",
		"report_list.html",
	}

	tmpls := make(map[string]*template.Template, len(pages))
	for _, p := range pages {
		clone, err := layoutTmpl.Clone()
		if err != nil {
			return nil, fmt.Errorf("clone layout for %s: %w", p, err)
		}
		if _, err := clone.ParseFS(templateFS, "templates/"+p); err != nil {
			return nil, fmt.Errorf("parse template %s: %w", p, err)
		}
		tmpls[p] = clone
	}

	s := &Server{
		store:     st,
		templates: tmpls,
		loginTmpl: loginTmpl,
		mux:       http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// Run connects to PostgreSQL, executes migrations/seeds, and starts the HTTP server.
func Run(ctx context.Context, cfg config.Config) error {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	if err := waitForDB(ctx, pool); err != nil {
		return err
	}

	if cfg.AutoMigrate {
		if err := db.Migrate(ctx, pool); err != nil {
			return fmt.Errorf("run migrations: %w", err)
		}
		if err := db.SeedDefaults(ctx, pool, cfg.SeedDemo, cfg.FreeradiusDefaultSecret); err != nil {
			return fmt.Errorf("seed defaults: %w", err)
		}
	}

	srv, err := NewServer(store.New(pool))
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("ispman listening on %s", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func waitForDB(ctx context.Context, pool *pgxpool.Pool) error {
	deadline := time.Now().Add(30 * time.Second)
	for {
		if err := pool.Ping(ctx); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("database did not become ready within 30s")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
}

func (s *Server) registerRoutes() {
	staticSub, _ := fs.Sub(staticFS, "static")
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))

	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /login", s.handleLoginGet)
	s.mux.HandleFunc("POST /login", s.handleLoginPost)
	s.mux.HandleFunc("POST /logout", s.handleLogout)

	s.mux.Handle("GET /{$}", s.withAuth(s.handleDashboard))
	s.mux.Handle("POST /switch-provider", s.withAuth(s.handleSwitchProvider))

	s.mux.Handle("GET /providers", s.withAuth(s.handleProvidersList))
	s.mux.Handle("GET /providers/new", s.withAuth(s.handleProviderNewGet))
	s.mux.Handle("POST /providers/new", s.withAuth(s.handleProviderNewPost))
	s.mux.Handle("GET /providers/{id}/edit", s.withAuth(s.handleProviderEditGet))
	s.mux.Handle("POST /providers/{id}/edit", s.withAuth(s.handleProviderEditPost))
	s.mux.Handle("POST /providers/{id}/resync", s.withAuth(s.handleProviderResync))

	s.mux.Handle("GET /subscribers", s.withAuth(s.handleSubscribersList))
	s.mux.Handle("GET /subscribers/new", s.withAuth(s.handleSubscriberNewGet))
	s.mux.Handle("POST /subscribers/new", s.withAuth(s.handleSubscriberNewPost))
	s.mux.Handle("GET /subscribers/{id}/edit", s.withAuth(s.handleSubscriberEditGet))
	s.mux.Handle("POST /subscribers/{id}/edit", s.withAuth(s.handleSubscriberEditPost))
	s.mux.Handle("GET /subscribers/{id}/sheet", s.withAuth(s.handleSubscriberSheet))
	s.mux.Handle("POST /subscribers/{id}/status", s.withAuth(s.handleSubscriberStatus))
	s.mux.Handle("POST /subscribers/{id}/delete", s.withAuth(s.handleSubscriberDelete))

	s.mux.Handle("GET /plans", s.withAuth(s.handlePlansList))
	s.mux.Handle("POST /plans", s.withAuth(s.handlePlanCreate))
	s.mux.Handle("POST /plans/{id}/edit", s.withAuth(s.handlePlanUpdate))
	s.mux.Handle("POST /plans/{id}/delete", s.withAuth(s.handlePlanDelete))

	s.mux.Handle("GET /areas", s.withAuth(s.handleAreasList))
	s.mux.Handle("POST /areas", s.withAuth(s.handleAreaCreate))
	s.mux.Handle("POST /areas/{id}/edit", s.withAuth(s.handleAreaUpdate))
	s.mux.Handle("POST /areas/{id}/delete", s.withAuth(s.handleAreaDelete))

	s.mux.Handle("GET /nas", s.withAuth(s.handleNASList))
	s.mux.Handle("POST /nas", s.withAuth(s.handleNASCreate))
	s.mux.Handle("POST /nas/{id}/edit", s.withAuth(s.handleNASUpdate))
	s.mux.Handle("POST /nas/{id}/delete", s.withAuth(s.handleNASDelete))

	s.mux.Handle("GET /operators", s.withAuth(s.handleOperatorsList))
	s.mux.Handle("POST /operators", s.withAuth(s.handleOperatorCreate))
	s.mux.Handle("POST /operators/{id}/edit", s.withAuth(s.handleOperatorUpdate))
	s.mux.Handle("POST /operators/{id}/delete", s.withAuth(s.handleOperatorDelete))

	s.mux.Handle("GET /radius/online", s.withAuth(s.handleRadiusOnline))
	s.mux.Handle("GET /radius/ips", s.withAuth(s.handleRadiusIPs))
	s.mux.Handle("GET /reports", s.withAuth(s.handleReportsIndex))
	s.mux.Handle("GET /reports/list", s.withAuth(s.handleReportList))
	s.mux.Handle("GET /reports/{type}", s.withAuth(s.handleReportView))

	// JSON REST API
	s.mux.Handle("GET /api/v1/providers", s.withAPIAuth(s.apiProvidersList))
	s.mux.Handle("POST /api/v1/providers", s.withAPIAuth(s.apiProviderCreate))
	s.mux.Handle("PUT /api/v1/providers/{id}", s.withAPIAuth(s.apiProviderUpdate))
	s.mux.Handle("POST /api/v1/providers/{id}/resync", s.withAPIAuth(s.apiProviderResync))

	s.mux.Handle("GET /api/v1/plans", s.withAPIAuth(s.apiPlansList))
	s.mux.Handle("POST /api/v1/plans", s.withAPIAuth(s.apiPlanCreate))

	s.mux.Handle("GET /api/v1/subscribers", s.withAPIAuth(s.apiSubscribersList))
	s.mux.Handle("POST /api/v1/subscribers", s.withAPIAuth(s.apiSubscriberCreate))
	s.mux.Handle("GET /api/v1/subscribers/{id}", s.withAPIAuth(s.apiSubscriberGet))
	s.mux.Handle("PUT /api/v1/subscribers/{id}", s.withAPIAuth(s.apiSubscriberUpdate))
	s.mux.Handle("DELETE /api/v1/subscribers/{id}", s.withAPIAuth(s.apiSubscriberDelete))
	s.mux.Handle("POST /api/v1/subscribers/{id}/block", s.withAPIAuth(s.apiSubscriberStatus(domain.StatusBlocked)))
	s.mux.Handle("POST /api/v1/subscribers/{id}/unblock", s.withAPIAuth(s.apiSubscriberStatus(domain.StatusActive)))
	s.mux.Handle("POST /api/v1/subscribers/{id}/cancel", s.withAPIAuth(s.apiSubscriberStatus(domain.StatusCanceled)))
	s.mux.Handle("POST /api/v1/subscribers/{id}/uncancel", s.withAPIAuth(s.apiSubscriberStatus(domain.StatusActive)))

	s.mux.Handle("GET /api/v1/radius/online", s.withAPIAuth(s.apiRadiusOnline))
	s.mux.Handle("GET /api/v1/radius/ips", s.withAPIAuth(s.apiRadiusIPs))
	s.mux.Handle("GET /api/v1/reports/{type}", s.withAPIAuth(s.apiReportView))
}

func (s *Server) withAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookieName)
		if err != nil || c.Value == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		sess, err := s.store.GetSession(r.Context(), c.Value)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		prov, err := s.resolveProvider(r, sess)
		if err != nil && !domain.CanManageAllProviders(sess.Operator.Role) {
			http.Error(w, "Provedor não configurado para este operador", http.StatusForbidden)
			return
		}

		ctx := context.WithValue(r.Context(), ctxSessionKey, sess)
		ctx = context.WithValue(ctx, ctxProviderKey, prov)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) resolveProvider(r *http.Request, sess *store.SessionInfo) (domain.Provider, error) {
	if !domain.CanManageAllProviders(sess.Operator.Role) {
		if sess.Operator.ProviderID == nil {
			return domain.Provider{}, store.ErrNotFound
		}
		return s.store.GetProviderByID(r.Context(), *sess.Operator.ProviderID)
	}

	if q := strings.TrimSpace(r.Header.Get("X-Provider-ID")); q != "" {
		if id, err := strconv.ParseInt(q, 10, 64); err == nil {
			if p, err := s.store.GetProviderByID(r.Context(), id); err == nil {
				return p, nil
			}
		}
	}

	if sess.ActiveProviderID != nil && *sess.ActiveProviderID > 0 {
		if p, err := s.store.GetProviderByID(r.Context(), *sess.ActiveProviderID); err == nil {
			return p, nil
		}
	}

	if p, err := s.store.GetProviderByHost(r.Context(), r.Host); err == nil {
		return p, nil
	}

	return s.store.GetFirstActiveProvider(r.Context())
}

func sessionFromCtx(r *http.Request) *store.SessionInfo {
	v, _ := r.Context().Value(ctxSessionKey).(*store.SessionInfo)
	return v
}

func providerFromCtx(r *http.Request) domain.Provider {
	v, _ := r.Context().Value(ctxProviderKey).(domain.Provider)
	return v
}

type pageData struct {
	Title        string
	ActiveNav    string
	Operator     domain.Operator
	Provider     domain.Provider
	Providers    []domain.Provider
	FlashSuccess string
	FlashError   string
}

func (s *Server) basePage(r *http.Request, w http.ResponseWriter, title, activeNav string) pageData {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	var allProvs []domain.Provider
	if domain.CanManageAllProviders(sess.Operator.Role) {
		allProvs, _ = s.store.ListProviders(r.Context())
	}
	return pageData{
		Title:        title,
		ActiveNav:    activeNav,
		Operator:     sess.Operator,
		Provider:     prov,
		Providers:    allProvs,
		FlashSuccess: popFlash(w, r, "ispman_flash_ok"),
		FlashError:   popFlash(w, r, "ispman_flash_err"),
	}
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	tmpl, ok := s.templates[name]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "layout", data); err != nil {
		log.Printf("template %s error: %v", name, err)
	}
}

func setFlash(w http.ResponseWriter, ok bool, msg string) {
	name := "ispman_flash_err"
	if ok {
		name = "ispman_flash_ok"
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    url.QueryEscape(msg),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   60,
	})
}

func popFlash(w http.ResponseWriter, r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil || c.Value == "" {
		return ""
	}
	http.SetCookie(w, &http.Cookie{
		Name:   name,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	val, _ := url.QueryUnescape(c.Value)
	return val
}

func parseIDParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

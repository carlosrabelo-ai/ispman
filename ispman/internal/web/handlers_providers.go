package web

import (
	"fmt"
	"net/http"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/carlosrabelo/ispman/ispman/internal/radius"
)

func (s *Server) handleProvidersList(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Provedores", "providers")
	if !domain.CanManageAllProviders(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	list, err := s.store.ListProviders(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.render(w, "providers.html", struct {
		pageData
		List []domain.Provider
	}{pageData: base, List: list})
}

func (s *Server) handleProviderNewGet(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Novo Provedor", "providers")
	if !domain.CanManageAllProviders(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s.render(w, "provider_form.html", struct {
		pageData
		Item domain.Provider
	}{
		pageData: base,
		Item:     domain.Provider{RadiusUsernameMode: domain.RadiusModePrefix, Active: true},
	})
}

func (s *Server) handleProviderNewPost(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if !domain.CanManageAllProviders(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	p, err := parseProviderForm(r)
	if err != nil {
		setFlash(w, false, err.Error())
		http.Redirect(w, r, "/providers/new", http.StatusSeeOther)
		return
	}
	if err := s.store.CreateProvider(r.Context(), &p); err != nil {
		setFlash(w, false, "Erro ao criar provedor: "+err.Error())
		http.Redirect(w, r, "/providers/new", http.StatusSeeOther)
		return
	}
	setFlash(w, true, fmt.Sprintf("Provedor %s criado com sucesso.", p.Name))
	http.Redirect(w, r, "/providers", http.StatusSeeOther)
}

func (s *Server) handleProviderEditGet(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Editar Provedor", "providers")
	if !domain.CanManageAllProviders(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	item, err := s.store.GetProviderByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.render(w, "provider_form.html", struct {
		pageData
		Item domain.Provider
	}{pageData: base, Item: item})
}

func (s *Server) handleProviderEditPost(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if !domain.CanManageAllProviders(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p, err := parseProviderForm(r)
	if err != nil {
		setFlash(w, false, err.Error())
		http.Redirect(w, r, fmt.Sprintf("/providers/%d/edit", id), http.StatusSeeOther)
		return
	}
	p.ID = id
	if err := s.store.UpdateProvider(r.Context(), &p); err != nil {
		setFlash(w, false, "Erro ao atualizar provedor: "+err.Error())
		http.Redirect(w, r, fmt.Sprintf("/providers/%d/edit", id), http.StatusSeeOther)
		return
	}
	setFlash(w, true, fmt.Sprintf("Provedor %s atualizado. Use 'Re-sincronizar RADIUS' caso tenha alterado o prefixo ou realm.", p.Name))
	http.Redirect(w, r, "/providers", http.StatusSeeOther)
}

func (s *Server) handleProviderResync(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if !domain.CanManageAllProviders(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	count, err := radius.ResyncProvider(r.Context(), s.store.Pool(), id)
	if err != nil {
		setFlash(w, false, "Erro na re-sincronização RADIUS: "+err.Error())
	} else {
		setFlash(w, true, fmt.Sprintf("RADIUS re-sincronizado para %d assinantes.", count))
	}
	http.Redirect(w, r, "/providers", http.StatusSeeOther)
}

func parseProviderForm(r *http.Request) (domain.Provider, error) {
	if err := r.ParseForm(); err != nil {
		return domain.Provider{}, err
	}
	return domain.Provider{
		Slug:               r.FormValue("slug"),
		Name:               r.FormValue("name"),
		Domain:             r.FormValue("domain"),
		PanelHost:          r.FormValue("panel_host"),
		RadiusUsernameMode: r.FormValue("radius_username_mode"),
		RadiusPrefix:       r.FormValue("radius_prefix"),
		RadiusRealm:        r.FormValue("radius_realm"),
		LogoURL:            r.FormValue("logo_url"),
		SupportPhone:       r.FormValue("support_phone"),
		DialPhone:          r.FormValue("dial_phone"),
		PrimaryDNS:         r.FormValue("primary_dns"),
		SecondaryDNS:       r.FormValue("secondary_dns"),
		SMTPHost:           r.FormValue("smtp_host"),
		POPHost:            r.FormValue("pop_host"),
		WebsiteURL:         r.FormValue("website_url"),
		DownloadsURL:       r.FormValue("downloads_url"),
		LegalName:          r.FormValue("legal_name"),
		Address:            r.FormValue("address"),
		ZipCode:            r.FormValue("zip_code"),
		ContactEmail:       r.FormValue("contact_email"),
		Active:             r.FormValue("active") != "false",
	}, nil
}

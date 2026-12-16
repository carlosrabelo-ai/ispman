package web

import (
	"net/http"
	"strconv"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
)

func (s *Server) handlePlansList(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Planos", "plans")
	if !domain.CanManageProvider(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	list, err := s.store.ListPlans(r.Context(), base.Provider.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var edit domain.Plan
	if idStr := r.URL.Query().Get("edit"); idStr != "" {
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			edit, _ = s.store.GetPlanByID(r.Context(), base.Provider.ID, id)
		}
	}
	s.render(w, "plans.html", struct {
		pageData
		List []domain.Plan
		Edit domain.Plan
	}{pageData: base, List: list, Edit: edit})
}

func (s *Server) handlePlanCreate(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	p, err := parsePlanForm(r, prov.ID)
	if err != nil {
		setFlash(w, false, err.Error())
		http.Redirect(w, r, "/plans", http.StatusSeeOther)
		return
	}
	if err := s.store.CreatePlan(r.Context(), &p); err != nil {
		setFlash(w, false, "Erro ao criar plano: "+err.Error())
	} else {
		setFlash(w, true, "Plano criado e grupo sincronizado em radgroupreply.")
	}
	http.Redirect(w, r, "/plans", http.StatusSeeOther)
}

func (s *Server) handlePlanUpdate(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p, err := parsePlanForm(r, prov.ID)
	if err != nil {
		setFlash(w, false, err.Error())
		http.Redirect(w, r, "/plans", http.StatusSeeOther)
		return
	}
	p.ID = id
	if err := s.store.UpdatePlan(r.Context(), &p); err != nil {
		setFlash(w, false, "Erro ao atualizar plano: "+err.Error())
	} else {
		setFlash(w, true, "Plano atualizado e radgroupreply sincronizado.")
	}
	http.Redirect(w, r, "/plans", http.StatusSeeOther)
}

func (s *Server) handlePlanDelete(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeletePlan(r.Context(), prov.ID, id); err != nil {
		setFlash(w, false, "Erro ao excluir plano: "+err.Error())
	} else {
		setFlash(w, true, "Plano excluído.")
	}
	http.Redirect(w, r, "/plans", http.StatusSeeOther)
}

func parsePlanForm(r *http.Request, providerID int64) (domain.Plan, error) {
	if err := r.ParseForm(); err != nil {
		return domain.Plan{}, err
	}
	down, _ := strconv.Atoi(r.FormValue("download_kbps"))
	up, _ := strconv.Atoi(r.FormValue("upload_kbps"))
	price, _ := strconv.ParseFloat(r.FormValue("monthly_price"), 64)
	return domain.Plan{
		ProviderID:   providerID,
		Code:         r.FormValue("code"),
		Name:         r.FormValue("name"),
		RadiusGroup:  r.FormValue("radius_group"),
		DownloadKbps: down,
		UploadKbps:   up,
		MonthlyPrice: price,
		SyncRadius:   r.FormValue("sync_radius") != "false",
		Active:       r.FormValue("active") != "false",
	}, nil
}

func (s *Server) handleAreasList(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Áreas e Torres", "areas")
	if !domain.CanManageProvider(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	list, err := s.store.ListAreas(r.Context(), base.Provider.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var edit domain.Area
	if idStr := r.URL.Query().Get("edit"); idStr != "" {
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			edit, _ = s.store.GetAreaByID(r.Context(), base.Provider.ID, id)
		}
	}
	s.render(w, "areas.html", struct {
		pageData
		List []domain.Area
		Edit domain.Area
	}{pageData: base, List: list, Edit: edit})
}

func (s *Server) handleAreaCreate(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	a := domain.Area{
		ProviderID: prov.ID,
		Code:       r.FormValue("code"),
		Name:       r.FormValue("name"),
		Active:     r.FormValue("active") != "false",
	}
	if err := s.store.CreateArea(r.Context(), &a); err != nil {
		setFlash(w, false, "Erro ao criar área: "+err.Error())
	} else {
		setFlash(w, true, "Área adicionada.")
	}
	http.Redirect(w, r, "/areas", http.StatusSeeOther)
}

func (s *Server) handleAreaUpdate(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	a := domain.Area{
		ID:         id,
		ProviderID: prov.ID,
		Code:       r.FormValue("code"),
		Name:       r.FormValue("name"),
		Active:     r.FormValue("active") != "false",
	}
	if err := s.store.UpdateArea(r.Context(), &a); err != nil {
		setFlash(w, false, "Erro ao atualizar área: "+err.Error())
	} else {
		setFlash(w, true, "Área atualizada.")
	}
	http.Redirect(w, r, "/areas", http.StatusSeeOther)
}

func (s *Server) handleAreaDelete(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeleteArea(r.Context(), prov.ID, id); err != nil {
		setFlash(w, false, "Erro ao excluir área: "+err.Error())
	} else {
		setFlash(w, true, "Área excluída.")
	}
	http.Redirect(w, r, "/areas", http.StatusSeeOther)
}

func (s *Server) handleNASList(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Dispositivos NAS", "nas")
	if !domain.CanManageProvider(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	scopeID := base.Provider.ID
	if domain.CanManageAllProviders(base.Operator.Role) {
		scopeID = 0
	}
	list, err := s.store.ListNAS(r.Context(), scopeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var edit domain.NAS
	if idStr := r.URL.Query().Get("edit"); idStr != "" {
		if id, err := strconv.Atoi(idStr); err == nil {
			edit, _ = s.store.GetNASByID(r.Context(), id)
		}
	}
	s.render(w, "nas.html", struct {
		pageData
		List []domain.NAS
		Edit domain.NAS
	}{pageData: base, List: list, Edit: edit})
}

func (s *Server) handleNASCreate(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	n := domain.NAS{
		NASName:     r.FormValue("nasname"),
		ShortName:   r.FormValue("shortname"),
		Type:        r.FormValue("type"),
		Secret:      r.FormValue("secret"),
		Description: r.FormValue("description"),
		ProviderIDs: []int64{prov.ID},
	}
	if err := s.store.CreateNAS(r.Context(), &n); err != nil {
		setFlash(w, false, "Erro ao criar NAS: "+err.Error())
	} else {
		setFlash(w, true, "NAS adicionado (reinicie FreeRADIUS se read_clients=yes estiver cacheado).")
	}
	http.Redirect(w, r, "/nas", http.StatusSeeOther)
}

func (s *Server) handleNASUpdate(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	n := domain.NAS{
		ID:          id,
		NASName:     r.FormValue("nasname"),
		ShortName:   r.FormValue("shortname"),
		Type:        r.FormValue("type"),
		Secret:      r.FormValue("secret"),
		Description: r.FormValue("description"),
	}
	if err := s.store.UpdateNAS(r.Context(), &n); err != nil {
		setFlash(w, false, "Erro ao atualizar NAS: "+err.Error())
	} else {
		setFlash(w, true, "NAS atualizado.")
	}
	http.Redirect(w, r, "/nas", http.StatusSeeOther)
}

func (s *Server) handleNASDelete(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeleteNAS(r.Context(), id); err != nil {
		setFlash(w, false, "Erro ao excluir NAS: "+err.Error())
	} else {
		setFlash(w, true, "NAS excluído.")
	}
	http.Redirect(w, r, "/nas", http.StatusSeeOther)
}

func (s *Server) handleOperatorsList(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Operadores", "operators")
	if !domain.CanManageProvider(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var scope *int64
	if !domain.CanManageAllProviders(base.Operator.Role) {
		scope = &base.Provider.ID
	}
	list, err := s.store.ListOperators(r.Context(), scope)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var edit domain.Operator
	if idStr := r.URL.Query().Get("edit"); idStr != "" {
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			edit, _ = s.store.GetOperatorByID(r.Context(), id)
		}
	}
	s.render(w, "operators.html", struct {
		pageData
		List []domain.Operator
		Edit domain.Operator
	}{pageData: base, List: list, Edit: edit})
}

func (s *Server) handleOperatorCreate(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	role := r.FormValue("role")
	if role == domain.RoleSuperAdmin && !domain.CanManageAllProviders(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	providerID := &prov.ID
	if domain.CanManageAllProviders(sess.Operator.Role) {
		providerID = parseOptionalInt64(r.FormValue("provider_id"))
	}
	op := domain.Operator{
		Username:   r.FormValue("username"),
		Name:       r.FormValue("name"),
		Role:       role,
		ProviderID: providerID,
		Active:     r.FormValue("active") != "false",
	}
	if err := s.store.CreateOperator(r.Context(), &op, r.FormValue("password")); err != nil {
		setFlash(w, false, "Erro ao criar operador: "+err.Error())
	} else {
		setFlash(w, true, "Operador criado com senha criptografada (bcrypt).")
	}
	http.Redirect(w, r, "/operators", http.StatusSeeOther)
}

func (s *Server) handleOperatorUpdate(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	role := r.FormValue("role")
	if role == domain.RoleSuperAdmin && !domain.CanManageAllProviders(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	providerID := &prov.ID
	if domain.CanManageAllProviders(sess.Operator.Role) {
		providerID = parseOptionalInt64(r.FormValue("provider_id"))
	}
	op := domain.Operator{
		ID:         id,
		Name:       r.FormValue("name"),
		Role:       role,
		ProviderID: providerID,
		Active:     r.FormValue("active") != "false",
	}
	if err := s.store.UpdateOperator(r.Context(), &op, r.FormValue("password")); err != nil {
		setFlash(w, false, "Erro ao atualizar operador: "+err.Error())
	} else {
		setFlash(w, true, "Operador atualizado.")
	}
	http.Redirect(w, r, "/operators", http.StatusSeeOther)
}

func (s *Server) handleOperatorDelete(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if !domain.CanManageProvider(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil || id == sess.Operator.ID {
		http.Redirect(w, r, "/operators", http.StatusSeeOther)
		return
	}
	if err := s.store.DeleteOperator(r.Context(), id); err != nil {
		setFlash(w, false, "Erro ao excluir operador: "+err.Error())
	} else {
		setFlash(w, true, "Operador excluído.")
	}
	http.Redirect(w, r, "/operators", http.StatusSeeOther)
}

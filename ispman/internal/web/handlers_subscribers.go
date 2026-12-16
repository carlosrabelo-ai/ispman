package web

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
)

type subscriberFormView struct {
	pageData
	Item           domain.Subscriber
	Plans          []domain.Plan
	Areas          []domain.Area
	PaymentMethods []domain.PaymentMethod
	Partners       []domain.Subscriber
}

func (s *Server) loadSubscriberFormView(r *http.Request, w http.ResponseWriter, title string, item domain.Subscriber) subscriberFormView {
	base := s.basePage(r, w, title, "subscribers")
	plans, _ := s.store.ListPlans(r.Context(), base.Provider.ID)
	areas, _ := s.store.ListAreas(r.Context(), base.Provider.ID)
	pms, _ := s.store.ListPaymentMethods(r.Context())
	partners, _ := s.store.ListPartners(r.Context(), base.Provider.ID)
	return subscriberFormView{
		pageData:       base,
		Item:           item,
		Plans:          plans,
		Areas:          areas,
		PaymentMethods: pms,
		Partners:       partners,
	}
}

func (s *Server) handleSubscribersList(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Assinantes", "subscribers")
	q := r.URL.Query().Get("q")
	status := r.URL.Query().Get("status")
	list, err := s.store.ListSubscribers(r.Context(), base.Provider.ID, q, status)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.render(w, "subscribers.html", struct {
		pageData
		List   []domain.Subscriber
		Query  string
		Status string
	}{
		pageData: base,
		List:     list,
		Query:    q,
		Status:   status,
	})
}

func (s *Server) handleSubscriberNewGet(w http.ResponseWriter, r *http.Request) {
	if !domain.CanEditSubscribers(sessionFromCtx(r).Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	view := s.loadSubscriberFormView(r, w, "Novo Assinante", domain.Subscriber{
		PersonType: "F",
		State:      "MT",
		Status:     domain.StatusActive,
	})
	s.render(w, "subscriber_form.html", view)
}

func (s *Server) handleSubscriberNewPost(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanEditSubscribers(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	sub, err := parseSubscriberForm(r, sess.Operator.Role, nil)
	if err != nil {
		setFlash(w, false, err.Error())
		http.Redirect(w, r, "/subscribers/new", http.StatusSeeOther)
		return
	}
	if err := s.store.CreateSubscriber(r.Context(), prov, &sub); err != nil {
		setFlash(w, false, "Erro ao cadastrar assinante: "+err.Error())
		http.Redirect(w, r, "/subscribers/new", http.StatusSeeOther)
		return
	}
	setFlash(w, true, fmt.Sprintf("Assinante %s cadastrado (RADIUS: %s).", sub.Username, sub.RadiusUsername))
	http.Redirect(w, r, fmt.Sprintf("/subscribers/%d/sheet", sub.ID), http.StatusSeeOther)
}

func (s *Server) handleSubscriberEditGet(w http.ResponseWriter, r *http.Request) {
	prov := providerFromCtx(r)
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	item, err := s.store.GetSubscriberByID(r.Context(), prov.ID, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	view := s.loadSubscriberFormView(r, w, "Editar Assinante", item)
	s.render(w, "subscriber_form.html", view)
}

func (s *Server) handleSubscriberEditPost(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanEditSubscribers(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	existing, err := s.store.GetSubscriberByID(r.Context(), prov.ID, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sub, err := parseSubscriberForm(r, sess.Operator.Role, &existing)
	if err != nil {
		setFlash(w, false, err.Error())
		http.Redirect(w, r, fmt.Sprintf("/subscribers/%d/edit", id), http.StatusSeeOther)
		return
	}
	sub.ID = id
	if err := s.store.UpdateSubscriber(r.Context(), prov, &sub); err != nil {
		setFlash(w, false, "Erro ao atualizar assinante: "+err.Error())
		http.Redirect(w, r, fmt.Sprintf("/subscribers/%d/edit", id), http.StatusSeeOther)
		return
	}
	setFlash(w, true, fmt.Sprintf("Assinante %s atualizado e sincronizado no FreeRADIUS.", sub.RadiusUsername))
	http.Redirect(w, r, "/subscribers", http.StatusSeeOther)
}

func (s *Server) handleSubscriberSheet(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Ficha de Conexão", "subscribers")
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	item, err := s.store.GetSubscriberByID(r.Context(), base.Provider.ID, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.render(w, "subscriber_sheet.html", struct {
		pageData
		Item domain.Subscriber
	}{pageData: base, Item: item})
}

func (s *Server) handleSubscriberStatus(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanManageLifecycle(sess.Operator.Role) {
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
	status := r.FormValue("status")
	sub, err := s.store.SetSubscriberStatus(r.Context(), prov.ID, id, status)
	if err != nil {
		setFlash(w, false, "Erro ao alterar status: "+err.Error())
	} else {
		setFlash(w, true, fmt.Sprintf("Assinante %s alterado para %s e sincronizado no FreeRADIUS.", sub.RadiusUsername, sub.Status))
	}
	http.Redirect(w, r, "/subscribers", http.StatusSeeOther)
}

func (s *Server) handleSubscriberDelete(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	prov := providerFromCtx(r)
	if !domain.CanDeleteSubscribers(sess.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeleteSubscriber(r.Context(), prov.ID, id); err != nil {
		setFlash(w, false, "Erro ao excluir assinante: "+err.Error())
	} else {
		setFlash(w, true, "Assinante excluído e removido do FreeRADIUS.")
	}
	http.Redirect(w, r, "/subscribers", http.StatusSeeOther)
}

func parseSubscriberForm(r *http.Request, role string, existing *domain.Subscriber) (domain.Subscriber, error) {
	if err := r.ParseForm(); err != nil {
		return domain.Subscriber{}, err
	}
	sub := domain.Subscriber{
		Username:            r.FormValue("username"),
		PasswordPlain:       r.FormValue("password_plain"),
		ContractNumber:      r.FormValue("contract_number"),
		PersonType:          r.FormValue("person_type"),
		Name:                r.FormValue("name"),
		Address1:            r.FormValue("address1"),
		Address2:            r.FormValue("address2"),
		Neighborhood:        r.FormValue("neighborhood"),
		ZipCode:             r.FormValue("zip_code"),
		City:                r.FormValue("city"),
		State:               r.FormValue("state"),
		Phone1:              r.FormValue("phone1"),
		Phone2:              r.FormValue("phone2"),
		Phone3:              r.FormValue("phone3"),
		Doc1:                r.FormValue("doc1"),
		Doc2:                r.FormValue("doc2"),
		PaymentMethodCode:   r.FormValue("payment_method_code"),
		AreaID:              parseOptionalInt64(r.FormValue("area_id")),
		PartnerSubscriberID: parseOptionalInt64(r.FormValue("partner_subscriber_id")),
	}

	if domain.CanAssignStaticIP(role) {
		sub.StaticIP = r.FormValue("static_ip")
	} else if existing != nil {
		sub.StaticIP = existing.StaticIP
	}

	if existing == nil || domain.CanChangePlan(role) {
		sub.PlanID = parseOptionalInt64(r.FormValue("plan_id"))
	} else {
		sub.PlanID = existing.PlanID
	}

	return sub, nil
}

func parseOptionalInt64(raw string) *int64 {
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return nil
	}
	return &v
}

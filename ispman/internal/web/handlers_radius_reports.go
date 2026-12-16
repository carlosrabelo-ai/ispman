package web

import (
	"net/http"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
)

func (s *Server) handleRadiusOnline(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Sessões Online RADIUS", "radius")
	list, err := s.store.ListOnlineSessions(r.Context(), base.Provider.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.render(w, "radius_online.html", struct {
		pageData
		List []domain.OnlineSession
	}{pageData: base, List: list})
}

func (s *Server) handleRadiusIPs(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "IPs Fixos RADIUS", "radius")
	if !domain.CanManageLifecycle(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	list, err := s.store.ListStaticIPs(r.Context(), base.Provider.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.render(w, "radius_ips.html", struct {
		pageData
		List []domain.StaticIPEntry
	}{pageData: base, List: list})
}

func (s *Server) handleReportsIndex(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Relatórios", "reports")
	if !domain.CanViewReports(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s.render(w, "reports.html", base)
}

func (s *Server) handleReportView(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Relatório", "reports")
	if !domain.CanViewReports(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	rType := r.PathValue("type")
	if (rType == "tare" || rType == "tpag" || rType == "tpes" || rType == "tpla") && !domain.CanViewFinancialReports(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	res, err := s.store.BuildReport(r.Context(), base.Provider.ID, rType)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	base.Title = res.Title
	s.render(w, "report_view.html", struct {
		pageData
		Result domain.ReportResult
	}{pageData: base, Result: res})
}

func (s *Server) handleReportList(w http.ResponseWriter, r *http.Request) {
	base := s.basePage(r, w, "Detalhe do Relatório", "reports")
	if !domain.CanViewReports(base.Operator.Role) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	filters := map[string]string{
		"data_entr":    q.Get("data_entr"),
		"data_said":    q.Get("data_said"),
		"area_id":      q.Get("area_id"),
		"plan_id":      q.Get("plan_id"),
		"pagamento":    q.Get("pagamento"),
		"pessoa":       q.Get("pessoa"),
		"city":         q.Get("city"),
		"neighborhood": q.Get("neighborhood"),
	}
	list, title, err := s.store.ListReportSubscribers(r.Context(), base.Provider.ID, filters)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.render(w, "report_list.html", struct {
		pageData
		List      []domain.Subscriber
		ListTitle string
	}{pageData: base, List: list, ListTitle: title})
}

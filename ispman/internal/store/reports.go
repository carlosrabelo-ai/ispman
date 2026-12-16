package store

import (
	"context"
	"fmt"
	"strconv"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
)

// BuildReport executes one of the 12 ISPMan management reports scoped to a provider.
func (s *Store) BuildReport(ctx context.Context, providerID int64, reportType string) (domain.ReportResult, error) {
	switch reportType {
	case "entr":
		return s.reportMonthlySeries(ctx, providerID, "entr", "Entradas por Mês", "enrolled_at", false)
	case "said":
		return s.reportMonthlySeries(ctx, providerID, "said", "Saídas (Cancelamentos) por Mês", "canceled_at", true)
	case "bloq":
		return s.reportStatusSubscribers(ctx, providerID, "bloq", "Assinantes Bloqueados", domain.StatusBlocked)
	case "canc":
		return s.reportStatusSubscribers(ctx, providerID, "canc", "Assinantes Cancelados", domain.StatusCanceled)
	case "aval":
		return s.reportCategorySubscribers(ctx, providerID, "aval", "Assinantes em Avaliação", "trial")
	case "cort":
		return s.reportCategorySubscribers(ctx, providerID, "cort", "Cortesias e Parceiros", "courtesy_partner")
	case "bair":
		return s.reportGroupedField(ctx, providerID, "bair", "Assinantes por Bairro", "COALESCE(NULLIF(s.neighborhood, ''), 'SEM BAIRRO')", "neighborhood")
	case "cida":
		return s.reportGroupedField(ctx, providerID, "cida", "Assinantes por Cidade", "COALESCE(NULLIF(s.city, ''), 'SEM CIDADE')", "city")
	case "tare":
		return s.reportAreas(ctx, providerID)
	case "tpag":
		return s.reportPaymentMethods(ctx, providerID)
	case "tpes":
		return s.reportPersonTypes(ctx, providerID)
	case "tpla":
		return s.reportPlans(ctx, providerID)
	default:
		return domain.ReportResult{}, fmt.Errorf("unknown report type %q", reportType)
	}
}

func (s *Store) reportMonthlySeries(ctx context.Context, providerID int64, rType, title, col string, onlyCanceled bool) (domain.ReportResult, error) {
	res := domain.ReportResult{Type: rType, Title: title, HasAverage: true}
	extraFilter := ""
	if onlyCanceled {
		extraFilter = " AND s.status = 'canceled'"
	}
	query := fmt.Sprintf(`
		SELECT TO_CHAR(s.%s, 'YYYY-MM') AS ym, COUNT(*) AS total
		FROM subscribers s
		LEFT JOIN payment_methods pm ON pm.code = s.payment_method_code
		WHERE s.provider_id = $1 AND s.%s IS NOT NULL AND COALESCE(pm.is_payer, FALSE)%s
		GROUP BY ym
		ORDER BY ym DESC
	`, col, col, extraFilter)

	rows, err := s.pool.Query(ctx, query, providerID)
	if err != nil {
		return res, fmt.Errorf("report %s: %w", rType, err)
	}
	defer rows.Close()

	filterName := "data_entr"
	if onlyCanceled {
		filterName = "data_said"
	}

	for rows.Next() {
		var ym string
		var cnt int
		if err := rows.Scan(&ym, &cnt); err != nil {
			return res, err
		}
		res.TotalCount += cnt
		res.Rows = append(res.Rows, domain.ReportRow{
			Key:        ym,
			Label:      ym,
			Count:      cnt,
			FilterName: filterName,
			FilterVal:  ym,
		})
	}
	if len(res.Rows) > 0 {
		res.Average = float64(res.TotalCount) / float64(len(res.Rows))
	}
	return res, rows.Err()
}

func (s *Store) reportStatusSubscribers(ctx context.Context, providerID int64, rType, title, status string) (domain.ReportResult, error) {
	res := domain.ReportResult{Type: rType, Title: title}
	rows, err := s.pool.Query(ctx, `
		SELECT s.id, s.username, s.name, s.phone1, COALESCE(p.name, '-'),
		       COALESCE(TO_CHAR(COALESCE(s.blocked_at, s.canceled_at, s.enrolled_at), 'YYYY-MM-DD'), '-')
		FROM subscribers s
		LEFT JOIN plans p ON p.id = s.plan_id
		WHERE s.provider_id = $1 AND s.status = $2
		ORDER BY p.name ASC NULLS LAST, s.name ASC
	`, providerID, status)
	if err != nil {
		return res, fmt.Errorf("report %s: %w", rType, err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var username, name, phone, planName, dt string
		if err := rows.Scan(&id, &username, &name, &phone, &planName, &dt); err != nil {
			return res, err
		}
		res.TotalCount++
		res.Rows = append(res.Rows, domain.ReportRow{
			Key:   strconv.FormatInt(id, 10),
			Label: fmt.Sprintf("%s (%s)", name, username),
			Extra: fmt.Sprintf("%s | %s | %s", planName, phone, dt),
			Count: 1,
		})
	}
	return res, rows.Err()
}

func (s *Store) reportCategorySubscribers(ctx context.Context, providerID int64, rType, title, mode string) (domain.ReportResult, error) {
	res := domain.ReportResult{Type: rType, Title: title}
	cond := "pm.category = 'trial'"
	if mode == "courtesy_partner" {
		cond = "pm.category IN ('courtesy', 'partner') AND s.status = 'active'"
	}
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT s.id, s.username, s.name, s.phone1, COALESCE(pm.label, ''),
		       (CURRENT_DATE - s.enrolled_at) AS dias
		FROM subscribers s
		INNER JOIN payment_methods pm ON pm.code = s.payment_method_code
		WHERE s.provider_id = $1 AND %s
		ORDER BY pm.label ASC, s.name ASC
	`, cond), providerID)
	if err != nil {
		return res, fmt.Errorf("report %s: %w", rType, err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var username, name, phone, pmLabel string
		var days int
		if err := rows.Scan(&id, &username, &name, &phone, &pmLabel, &days); err != nil {
			return res, err
		}
		res.TotalCount++
		res.Rows = append(res.Rows, domain.ReportRow{
			Key:   strconv.FormatInt(id, 10),
			Label: fmt.Sprintf("%s (%s)", name, username),
			Extra: fmt.Sprintf("%s | %s | %dd", pmLabel, phone, days),
			Count: days,
		})
	}
	return res, rows.Err()
}

func (s *Store) reportGroupedField(ctx context.Context, providerID int64, rType, title, expr, filterName string) (domain.ReportResult, error) {
	res := domain.ReportResult{Type: rType, Title: title}
	query := fmt.Sprintf(`
		SELECT %s AS grp, COUNT(*) AS total
		FROM subscribers s
		LEFT JOIN payment_methods pm ON pm.code = s.payment_method_code
		WHERE s.provider_id = $1 AND s.status = 'active' AND COALESCE(pm.is_payer, FALSE)
		GROUP BY grp
		ORDER BY grp ASC
	`, expr)

	rows, err := s.pool.Query(ctx, query, providerID)
	if err != nil {
		return res, fmt.Errorf("report %s: %w", rType, err)
	}
	defer rows.Close()

	for rows.Next() {
		var grp string
		var cnt int
		if err := rows.Scan(&grp, &cnt); err != nil {
			return res, err
		}
		res.TotalCount += cnt
		res.Rows = append(res.Rows, domain.ReportRow{
			Key:        grp,
			Label:      grp,
			Count:      cnt,
			FilterName: filterName,
			FilterVal:  grp,
		})
	}
	return res, rows.Err()
}

func (s *Store) reportAreas(ctx context.Context, providerID int64) (domain.ReportResult, error) {
	res := domain.ReportResult{Type: "tare", Title: "Assinantes Pagantes por Área/Torre"}
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(a.id, 0), COALESCE(a.code, ''), COALESCE(a.name, 'SEM AREA'), COUNT(*) AS total
		FROM subscribers s
		LEFT JOIN areas a ON a.id = s.area_id
		LEFT JOIN payment_methods pm ON pm.code = s.payment_method_code
		WHERE s.provider_id = $1 AND s.status = 'active' AND COALESCE(pm.is_payer, FALSE) AND s.area_id IS NOT NULL
		GROUP BY a.id, a.code, a.name
		ORDER BY a.name ASC
	`, providerID)
	if err != nil {
		return res, fmt.Errorf("report tare: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var areaID int64
		var code, name string
		var cnt int
		if err := rows.Scan(&areaID, &code, &name, &cnt); err != nil {
			return res, err
		}
		res.TotalCount += cnt
		res.Rows = append(res.Rows, domain.ReportRow{
			Key:        code,
			Label:      name,
			Count:      cnt,
			FilterName: "area_id",
			FilterVal:  strconv.FormatInt(areaID, 10),
		})
	}
	return res, rows.Err()
}

func (s *Store) reportPaymentMethods(ctx context.Context, providerID int64) (domain.ReportResult, error) {
	res := domain.ReportResult{Type: "tpag", Title: "Assinantes Pagantes por Forma de Pagamento"}
	rows, err := s.pool.Query(ctx, `
		SELECT pm.code, pm.label, COUNT(*) AS total
		FROM subscribers s
		INNER JOIN payment_methods pm ON pm.code = s.payment_method_code
		WHERE s.provider_id = $1 AND s.status = 'active' AND pm.is_payer = TRUE
		GROUP BY pm.code, pm.label
		ORDER BY pm.label ASC
	`, providerID)
	if err != nil {
		return res, fmt.Errorf("report tpag: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var code, label string
		var cnt int
		if err := rows.Scan(&code, &label, &cnt); err != nil {
			return res, err
		}
		res.TotalCount += cnt
		res.Rows = append(res.Rows, domain.ReportRow{
			Key:        code,
			Label:      label,
			Count:      cnt,
			FilterName: "pagamento",
			FilterVal:  code,
		})
	}
	return res, rows.Err()
}

func (s *Store) reportPersonTypes(ctx context.Context, providerID int64) (domain.ReportResult, error) {
	res := domain.ReportResult{Type: "tpes", Title: "Assinantes Pagantes por Tipo de Pessoa"}
	rows, err := s.pool.Query(ctx, `
		SELECT s.person_type, COUNT(*) AS total
		FROM subscribers s
		LEFT JOIN payment_methods pm ON pm.code = s.payment_method_code
		WHERE s.provider_id = $1 AND s.status = 'active' AND COALESCE(pm.is_payer, FALSE)
		GROUP BY s.person_type
		ORDER BY s.person_type ASC
	`, providerID)
	if err != nil {
		return res, fmt.Errorf("report tpes: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var pt string
		var cnt int
		if err := rows.Scan(&pt, &cnt); err != nil {
			return res, err
		}
		label := "FÍSICA"
		if pt == "J" {
			label = "JURÍDICA"
		}
		res.TotalCount += cnt
		res.Rows = append(res.Rows, domain.ReportRow{
			Key:        pt,
			Label:      label,
			Count:      cnt,
			FilterName: "pessoa",
			FilterVal:  pt,
		})
	}
	return res, rows.Err()
}

func (s *Store) reportPlans(ctx context.Context, providerID int64) (domain.ReportResult, error) {
	res := domain.ReportResult{Type: "tpla", Title: "Assinantes Pagantes e Receita por Plano", HasValue: true}
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(p.id, 0), COALESCE(p.code, '-'), COALESCE(p.name, 'SEM PLANO'),
		       COUNT(*) AS total, COALESCE(SUM(p.monthly_price), 0) AS revenue
		FROM subscribers s
		LEFT JOIN plans p ON p.id = s.plan_id
		LEFT JOIN payment_methods pm ON pm.code = s.payment_method_code
		WHERE s.provider_id = $1 AND s.status = 'active' AND COALESCE(pm.is_payer, FALSE)
		GROUP BY p.id, p.code, p.name
		ORDER BY p.name ASC
	`, providerID)
	if err != nil {
		return res, fmt.Errorf("report tpla: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var planID int64
		var code, name string
		var cnt int
		var revenue float64
		if err := rows.Scan(&planID, &code, &name, &cnt, &revenue); err != nil {
			return res, err
		}
		res.TotalCount += cnt
		res.TotalValue += revenue
		res.Rows = append(res.Rows, domain.ReportRow{
			Key:        code,
			Label:      name,
			Count:      cnt,
			TotalValue: revenue,
			FilterName: "plan_id",
			FilterVal:  strconv.FormatInt(planID, 10),
		})
	}
	if err := rows.Err(); err != nil {
		return res, err
	}

	_ = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'blocked'),
			COUNT(*) FILTER (WHERE status = 'canceled')
		FROM subscribers WHERE provider_id = $1
	`, providerID).Scan(&res.BlockedSum, &res.CanceledSum)

	return res, nil
}

// ListReportSubscribers returns drill-down subscribers matching a report filter.
func (s *Store) ListReportSubscribers(ctx context.Context, providerID int64, filters map[string]string) ([]domain.Subscriber, string, error) {
	query := subscriberSelect + `
		WHERE s.provider_id = $1
	`
	args := []any{providerID}
	title := "Listagem de Assinantes"

	if v := filters["data_entr"]; v != "" {
		args = append(args, v)
		query += fmt.Sprintf(` AND TO_CHAR(s.enrolled_at, 'YYYY-MM') = $%d AND COALESCE(pm.is_payer, FALSE)`, len(args))
		title = "Entradas em " + v
	} else if v := filters["data_said"]; v != "" {
		args = append(args, v)
		query += fmt.Sprintf(` AND TO_CHAR(s.canceled_at, 'YYYY-MM') = $%d AND s.status = 'canceled' AND COALESCE(pm.is_payer, FALSE)`, len(args))
		title = "Saídas em " + v
	} else {
		query += ` AND s.status = 'active' AND COALESCE(pm.is_payer, FALSE)`
	}

	if v := filters["area_id"]; v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			args = append(args, id)
			query += fmt.Sprintf(` AND s.area_id = $%d`, len(args))
			title = "Assinantes da Área #" + v
		}
	}
	if v := filters["plan_id"]; v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			args = append(args, id)
			query += fmt.Sprintf(` AND s.plan_id = $%d`, len(args))
			title = "Assinantes do Plano #" + v
		}
	}
	if v := filters["pagamento"]; v != "" {
		args = append(args, v)
		query += fmt.Sprintf(` AND s.payment_method_code = $%d`, len(args))
		title = "Pagamento: " + v
	}
	if v := filters["pessoa"]; v != "" {
		args = append(args, v)
		query += fmt.Sprintf(` AND s.person_type = $%d`, len(args))
		title = "Pessoa: " + v
	}
	if v := filters["city"]; v != "" {
		args = append(args, v)
		query += fmt.Sprintf(` AND COALESCE(NULLIF(s.city, ''), 'SEM CIDADE') = $%d`, len(args))
		title = "Cidade: " + v
	}
	if v := filters["neighborhood"]; v != "" {
		args = append(args, v)
		query += fmt.Sprintf(` AND COALESCE(NULLIF(s.neighborhood, ''), 'SEM BAIRRO') = $%d`, len(args))
		title = "Bairro: " + v
	}

	query += ` ORDER BY s.name ASC LIMIT 500`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list report subscribers: %w", err)
	}
	defer rows.Close()

	var out []domain.Subscriber
	for rows.Next() {
		sub, err := scanSubscriber(rows)
		if err != nil {
			return nil, "", err
		}
		out = append(out, sub)
	}
	return out, title, rows.Err()
}

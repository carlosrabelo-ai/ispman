package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/carlosrabelo/ispman/ispman/internal/radius"
	"github.com/jackc/pgx/v5"
)

const subscriberSelect = `
	SELECT s.id, s.provider_id, s.username, s.radius_username, s.password_plain,
	       s.contract_number, s.person_type, s.name, s.address1, s.address2,
	       s.neighborhood, s.zip_code, s.city, s.state, s.phone1, s.phone2, s.phone3,
	       s.doc1, s.doc2, s.static_ip, s.area_id, COALESCE(a.name, ''),
	       s.plan_id, COALESCE(p.code, ''), COALESCE(p.name, ''),
	       COALESCE(s.payment_method_code, ''), COALESCE(pm.label, ''),
	       s.partner_subscriber_id, COALESCE(ps.name, ''),
	       s.status, s.enrolled_at, s.blocked_at, s.canceled_at, s.created_at, s.updated_at
	FROM subscribers s
	LEFT JOIN areas a ON a.id = s.area_id
	LEFT JOIN plans p ON p.id = s.plan_id
	LEFT JOIN payment_methods pm ON pm.code = s.payment_method_code
	LEFT JOIN subscribers ps ON ps.id = s.partner_subscriber_id
`

func scanSubscriber(row pgx.Row) (domain.Subscriber, error) {
	var sub domain.Subscriber
	err := row.Scan(
		&sub.ID, &sub.ProviderID, &sub.Username, &sub.RadiusUsername, &sub.PasswordPlain,
		&sub.ContractNumber, &sub.PersonType, &sub.Name, &sub.Address1, &sub.Address2,
		&sub.Neighborhood, &sub.ZipCode, &sub.City, &sub.State, &sub.Phone1, &sub.Phone2, &sub.Phone3,
		&sub.Doc1, &sub.Doc2, &sub.StaticIP, &sub.AreaID, &sub.AreaName,
		&sub.PlanID, &sub.PlanCode, &sub.PlanName,
		&sub.PaymentMethodCode, &sub.PaymentMethodLabel,
		&sub.PartnerSubscriberID, &sub.PartnerName,
		&sub.Status, &sub.EnrolledAt, &sub.BlockedAt, &sub.CanceledAt, &sub.CreatedAt, &sub.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return sub, ErrNotFound
	}
	return sub, err
}

// ListPaymentMethods returns all configured payment methods.
func (s *Store) ListPaymentMethods(ctx context.Context) ([]domain.PaymentMethod, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT code, label, category, is_payer, sort_order
		FROM payment_methods
		ORDER BY sort_order ASC, label ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list payment methods: %w", err)
	}
	defer rows.Close()

	var out []domain.PaymentMethod
	for rows.Next() {
		var m domain.PaymentMethod
		if err := rows.Scan(&m.Code, &m.Label, &m.Category, &m.IsPayer, &m.SortOrder); err != nil {
			return nil, fmt.Errorf("scan payment method: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListPartners returns active partner subscribers for a provider.
func (s *Store) ListPartners(ctx context.Context, providerID int64) ([]domain.Subscriber, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, username, name
		FROM subscribers
		WHERE provider_id = $1 AND payment_method_code = 'CORT-PAR' AND status = 'active'
		ORDER BY name ASC
	`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list partners: %w", err)
	}
	defer rows.Close()

	var out []domain.Subscriber
	for rows.Next() {
		var sub domain.Subscriber
		if err := rows.Scan(&sub.ID, &sub.Username, &sub.Name); err != nil {
			return nil, fmt.Errorf("scan partner: %w", err)
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

// ListSubscribers lists subscribers scoped by provider with optional search text and status filter.
func (s *Store) ListSubscribers(ctx context.Context, providerID int64, search, status string) ([]domain.Subscriber, error) {
	q := strings.TrimSpace(search)
	st := strings.TrimSpace(status)

	query := subscriberSelect + ` WHERE s.provider_id = $1`
	args := []any{providerID}

	if st != "" {
		args = append(args, st)
		query += fmt.Sprintf(` AND s.status = $%d`, len(args))
	}
	if q != "" {
		args = append(args, "%"+q+"%")
		idx := len(args)
		query += fmt.Sprintf(` AND (
			s.username ILIKE $%d OR s.radius_username ILIKE $%d OR s.name ILIKE $%d OR
			s.address1 ILIKE $%d OR s.address2 ILIKE $%d OR s.phone1 ILIKE $%d OR
			s.contract_number ILIKE $%d OR s.doc1 ILIKE $%d OR s.static_ip ILIKE $%d
		)`, idx, idx, idx, idx, idx, idx, idx, idx, idx)
	}
	query += ` ORDER BY s.name ASC, s.username ASC LIMIT 500`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list subscribers: %w", err)
	}
	defer rows.Close()

	var out []domain.Subscriber
	for rows.Next() {
		sub, err := scanSubscriber(rows)
		if err != nil {
			return nil, fmt.Errorf("scan subscriber: %w", err)
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

// GetSubscriberByID loads a single subscriber scoped by provider.
func (s *Store) GetSubscriberByID(ctx context.Context, providerID, id int64) (domain.Subscriber, error) {
	return scanSubscriber(s.pool.QueryRow(ctx,
		subscriberSelect+` WHERE s.provider_id = $1 AND s.id = $2`,
		providerID, id,
	))
}

func loadPlanTx(ctx context.Context, tx pgx.Tx, providerID int64, planID *int64) (*domain.Plan, error) {
	if planID == nil || *planID <= 0 {
		return nil, nil
	}
	p, err := scanPlan(tx.QueryRow(ctx, `
		SELECT `+planColumns+` FROM plans WHERE id = $1 AND provider_id = $2
	`, *planID, providerID))
	if err != nil {
		return nil, fmt.Errorf("load plan %d: %w", *planID, err)
	}
	return &p, nil
}

func normalizeSubscriberInput(provider domain.Provider, sub *domain.Subscriber) error {
	sub.ProviderID = provider.ID
	sub.Username = domain.NormalizeUsername(sub.Username)
	radUser, err := domain.FormatRadiusUsername(provider.RadiusUsernameMode, provider.RadiusPrefix, provider.RadiusRealm, sub.Username)
	if err != nil {
		return err
	}
	sub.RadiusUsername = radUser
	sub.ContractNumber = domain.NormalizeContract(sub.ContractNumber)

	ip, err := domain.ValidateStaticIP(sub.StaticIP)
	if err != nil {
		return err
	}
	sub.StaticIP = ip

	if sub.PersonType != "J" {
		sub.PersonType = "F"
	}
	sub.Name = strings.ToUpper(strings.TrimSpace(sub.Name))
	if sub.Name == "" {
		return fmt.Errorf("name is required")
	}
	sub.Address1 = strings.ToUpper(strings.TrimSpace(sub.Address1))
	sub.Address2 = strings.ToUpper(strings.TrimSpace(sub.Address2))
	sub.Neighborhood = strings.ToUpper(strings.TrimSpace(sub.Neighborhood))
	sub.ZipCode = strings.ToUpper(strings.TrimSpace(sub.ZipCode))
	sub.City = strings.ToUpper(strings.TrimSpace(sub.City))
	sub.State = strings.ToUpper(strings.TrimSpace(sub.State))
	if sub.State == "" {
		sub.State = "MT"
	}
	sub.Phone1 = strings.ToUpper(strings.TrimSpace(sub.Phone1))
	sub.Phone2 = strings.ToUpper(strings.TrimSpace(sub.Phone2))
	sub.Phone3 = strings.ToUpper(strings.TrimSpace(sub.Phone3))
	sub.Doc1 = strings.ToUpper(strings.TrimSpace(sub.Doc1))
	sub.Doc2 = strings.ToUpper(strings.TrimSpace(sub.Doc2))
	sub.PaymentMethodCode = strings.ToUpper(strings.TrimSpace(sub.PaymentMethodCode))

	if sub.EnrolledAt.IsZero() {
		sub.EnrolledAt = time.Now()
	}
	if sub.Status == "" {
		sub.Status = domain.StatusActive
	}
	return nil
}

// CreateSubscriber creates a subscriber and atomically syncs FreeRADIUS tables.
func (s *Store) CreateSubscriber(ctx context.Context, provider domain.Provider, sub *domain.Subscriber) error {
	if err := normalizeSubscriberInput(provider, sub); err != nil {
		return err
	}
	if strings.TrimSpace(sub.PasswordPlain) == "" {
		pw, err := domain.GeneratePassword(8)
		if err != nil {
			return err
		}
		sub.PasswordPlain = pw
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin create subscriber: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	plan, err := loadPlanTx(ctx, tx, provider.ID, sub.PlanID)
	if err != nil {
		return err
	}

	var pmCode *string
	if sub.PaymentMethodCode != "" {
		pmCode = &sub.PaymentMethodCode
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO subscribers (
			provider_id, username, radius_username, password_plain, contract_number,
			person_type, name, address1, address2, neighborhood, zip_code, city, state,
			phone1, phone2, phone3, doc1, doc2, static_ip,
			area_id, plan_id, payment_method_code, partner_subscriber_id,
			status, enrolled_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10, $11, $12, $13,
			$14, $15, $16, $17, $18, $19,
			$20, $21, $22, $23,
			$24, $25
		) RETURNING id
	`,
		sub.ProviderID, sub.Username, sub.RadiusUsername, sub.PasswordPlain, sub.ContractNumber,
		sub.PersonType, sub.Name, sub.Address1, sub.Address2, sub.Neighborhood, sub.ZipCode, sub.City, sub.State,
		sub.Phone1, sub.Phone2, sub.Phone3, sub.Doc1, sub.Doc2, sub.StaticIP,
		sub.AreaID, sub.PlanID, pmCode, sub.PartnerSubscriberID,
		sub.Status, sub.EnrolledAt,
	).Scan(&sub.ID)
	if err != nil {
		return fmt.Errorf("insert subscriber: %w", err)
	}

	if err := radius.SyncSubscriberTx(ctx, tx, "", *sub, plan); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit create subscriber: %w", err)
	}

	created, err := s.GetSubscriberByID(ctx, provider.ID, sub.ID)
	if err == nil {
		*sub = created
	}
	return nil
}

// UpdateSubscriber updates subscriber details and atomically syncs FreeRADIUS tables.
func (s *Store) UpdateSubscriber(ctx context.Context, provider domain.Provider, sub *domain.Subscriber) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin update subscriber: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var oldRadiusUsername, existingPassword, existingStatus string
	var enrolledAt time.Time
	err = tx.QueryRow(ctx, `
		SELECT radius_username, password_plain, status, enrolled_at
		FROM subscribers
		WHERE id = $1 AND provider_id = $2
	`, sub.ID, provider.ID).Scan(&oldRadiusUsername, &existingPassword, &existingStatus, &enrolledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load existing subscriber: %w", err)
	}

	if strings.TrimSpace(sub.PasswordPlain) == "" {
		sub.PasswordPlain = existingPassword
	}
	if sub.Status == "" {
		sub.Status = existingStatus
	}
	if sub.EnrolledAt.IsZero() {
		sub.EnrolledAt = enrolledAt
	}
	if err := normalizeSubscriberInput(provider, sub); err != nil {
		return err
	}

	plan, err := loadPlanTx(ctx, tx, provider.ID, sub.PlanID)
	if err != nil {
		return err
	}

	var pmCode *string
	if sub.PaymentMethodCode != "" {
		pmCode = &sub.PaymentMethodCode
	}

	_, err = tx.Exec(ctx, `
		UPDATE subscribers SET
			username = $3, radius_username = $4, password_plain = $5, contract_number = $6,
			person_type = $7, name = $8, address1 = $9, address2 = $10, neighborhood = $11,
			zip_code = $12, city = $13, state = $14, phone1 = $15, phone2 = $16, phone3 = $17,
			doc1 = $18, doc2 = $19, static_ip = $20, area_id = $21, plan_id = $22,
			payment_method_code = $23, partner_subscriber_id = $24, updated_at = NOW()
		WHERE id = $1 AND provider_id = $2
	`,
		sub.ID, provider.ID, sub.Username, sub.RadiusUsername, sub.PasswordPlain, sub.ContractNumber,
		sub.PersonType, sub.Name, sub.Address1, sub.Address2, sub.Neighborhood,
		sub.ZipCode, sub.City, sub.State, sub.Phone1, sub.Phone2, sub.Phone3,
		sub.Doc1, sub.Doc2, sub.StaticIP, sub.AreaID, sub.PlanID,
		pmCode, sub.PartnerSubscriberID,
	)
	if err != nil {
		return fmt.Errorf("update subscriber: %w", err)
	}

	if err := radius.SyncSubscriberTx(ctx, tx, oldRadiusUsername, *sub, plan); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit update subscriber: %w", err)
	}

	updated, err := s.GetSubscriberByID(ctx, provider.ID, sub.ID)
	if err == nil {
		*sub = updated
	}
	return nil
}

// SetSubscriberStatus transitions subscriber status (active, blocked, canceled) and syncs FreeRADIUS.
func (s *Store) SetSubscriberStatus(ctx context.Context, providerID, subscriberID int64, status string) (domain.Subscriber, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Subscriber{}, fmt.Errorf("begin status change: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var blockedExpr, canceledExpr string
	switch status {
	case domain.StatusActive:
		blockedExpr = "NULL"
		canceledExpr = "NULL"
	case domain.StatusBlocked:
		blockedExpr = "CURRENT_DATE"
		canceledExpr = "NULL"
	case domain.StatusCanceled:
		blockedExpr = "NULL"
		canceledExpr = "CURRENT_DATE"
	default:
		return domain.Subscriber{}, fmt.Errorf("invalid subscriber status %q", status)
	}

	var sub domain.Subscriber
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		UPDATE subscribers
		SET status = $3, blocked_at = %s, canceled_at = %s, updated_at = NOW()
		WHERE id = $1 AND provider_id = $2
		RETURNING id, provider_id, username, radius_username, password_plain, static_ip, plan_id, status
	`, blockedExpr, canceledExpr), subscriberID, providerID, status).Scan(
		&sub.ID, &sub.ProviderID, &sub.Username, &sub.RadiusUsername,
		&sub.PasswordPlain, &sub.StaticIP, &sub.PlanID, &sub.Status,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Subscriber{}, ErrNotFound
	}
	if err != nil {
		return domain.Subscriber{}, fmt.Errorf("update subscriber status: %w", err)
	}

	plan, err := loadPlanTx(ctx, tx, providerID, sub.PlanID)
	if err != nil {
		return domain.Subscriber{}, err
	}

	if err := radius.SyncSubscriberTx(ctx, tx, sub.RadiusUsername, sub, plan); err != nil {
		return domain.Subscriber{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Subscriber{}, fmt.Errorf("commit status change: %w", err)
	}

	return s.GetSubscriberByID(ctx, providerID, subscriberID)
}

// DeleteSubscriber removes a subscriber and all associated FreeRADIUS entries atomically.
func (s *Store) DeleteSubscriber(ctx context.Context, providerID, subscriberID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete subscriber: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var radUser string
	err = tx.QueryRow(ctx, `
		DELETE FROM subscribers WHERE id = $1 AND provider_id = $2 RETURNING radius_username
	`, subscriberID, providerID).Scan(&radUser)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete subscriber: %w", err)
	}

	if err := radius.DeleteSubscriberTx(ctx, tx, radUser); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

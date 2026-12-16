package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/carlosrabelo/ispman/ispman/internal/radius"
	"github.com/jackc/pgx/v5"
)

const planColumns = `
	id, provider_id, code, name, radius_group, download_kbps, upload_kbps,
	monthly_price, sync_radius, active, created_at, updated_at
`

func scanPlan(row pgx.Row) (domain.Plan, error) {
	var p domain.Plan
	err := row.Scan(
		&p.ID, &p.ProviderID, &p.Code, &p.Name, &p.RadiusGroup,
		&p.DownloadKbps, &p.UploadKbps, &p.MonthlyPrice, &p.SyncRadius,
		&p.Active, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// ListPlans returns all plans belonging to a provider.
func (s *Store) ListPlans(ctx context.Context, providerID int64) ([]domain.Plan, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+planColumns+`
		FROM plans
		WHERE provider_id = $1
		ORDER BY active DESC, name ASC
	`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	defer rows.Close()

	var out []domain.Plan
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPlanByID retrieves a plan scoped by provider.
func (s *Store) GetPlanByID(ctx context.Context, providerID, planID int64) (domain.Plan, error) {
	return scanPlan(s.pool.QueryRow(ctx, `
		SELECT `+planColumns+` FROM plans WHERE id = $1 AND provider_id = $2
	`, planID, providerID))
}

// CreatePlan creates a plan and syncs its FreeRADIUS group reply attributes.
func (s *Store) CreatePlan(ctx context.Context, p *domain.Plan) error {
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	p.Name = strings.ToUpper(strings.TrimSpace(p.Name))
	p.RadiusGroup = strings.TrimSpace(p.RadiusGroup)
	if p.RadiusGroup == "" {
		p.RadiusGroup = "PPP"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin create plan: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	created, err := scanPlan(tx.QueryRow(ctx, `
		INSERT INTO plans (
			provider_id, code, name, radius_group, download_kbps, upload_kbps,
			monthly_price, sync_radius, active
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+planColumns,
		p.ProviderID, p.Code, p.Name, p.RadiusGroup, p.DownloadKbps,
		p.UploadKbps, p.MonthlyPrice, p.SyncRadius, p.Active,
	))
	if err != nil {
		return fmt.Errorf("insert plan: %w", err)
	}

	if err := radius.SyncPlanGroupTx(ctx, tx, created); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit create plan: %w", err)
	}
	*p = created
	return nil
}

// UpdatePlan updates a plan and syncs radgroupreply.
func (s *Store) UpdatePlan(ctx context.Context, p *domain.Plan) error {
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	p.Name = strings.ToUpper(strings.TrimSpace(p.Name))
	p.RadiusGroup = strings.TrimSpace(p.RadiusGroup)
	if p.RadiusGroup == "" {
		p.RadiusGroup = "PPP"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin update plan: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	updated, err := scanPlan(tx.QueryRow(ctx, `
		UPDATE plans SET
			code = $3, name = $4, radius_group = $5, download_kbps = $6,
			upload_kbps = $7, monthly_price = $8, sync_radius = $9, active = $10,
			updated_at = NOW()
		WHERE id = $1 AND provider_id = $2
		RETURNING `+planColumns,
		p.ID, p.ProviderID, p.Code, p.Name, p.RadiusGroup,
		p.DownloadKbps, p.UploadKbps, p.MonthlyPrice, p.SyncRadius, p.Active,
	))
	if err != nil {
		return fmt.Errorf("update plan: %w", err)
	}

	if err := radius.SyncPlanGroupTx(ctx, tx, updated); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit update plan: %w", err)
	}
	*p = updated
	return nil
}

// DeletePlan deletes a plan scoped by provider.
func (s *Store) DeletePlan(ctx context.Context, providerID, planID int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM plans WHERE id = $1 AND provider_id = $2`, planID, providerID)
	if err != nil {
		return fmt.Errorf("delete plan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/jackc/pgx/v5"
)

// ListAreas returns all towers/areas for a provider.
func (s *Store) ListAreas(ctx context.Context, providerID int64) ([]domain.Area, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, provider_id, code, name, active, created_at, updated_at
		FROM areas
		WHERE provider_id = $1
		ORDER BY active DESC, name ASC
	`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list areas: %w", err)
	}
	defer rows.Close()

	var out []domain.Area
	for rows.Next() {
		var a domain.Area
		if err := rows.Scan(&a.ID, &a.ProviderID, &a.Code, &a.Name, &a.Active, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan area: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAreaByID loads a single area scoped by provider.
func (s *Store) GetAreaByID(ctx context.Context, providerID, areaID int64) (domain.Area, error) {
	var a domain.Area
	err := s.pool.QueryRow(ctx, `
		SELECT id, provider_id, code, name, active, created_at, updated_at
		FROM areas WHERE id = $1 AND provider_id = $2
	`, areaID, providerID).Scan(&a.ID, &a.ProviderID, &a.Code, &a.Name, &a.Active, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// CreateArea inserts a new area/tower for a provider.
func (s *Store) CreateArea(ctx context.Context, a *domain.Area) error {
	a.Code = strings.ToUpper(strings.TrimSpace(a.Code))
	a.Name = strings.ToUpper(strings.TrimSpace(a.Name))
	err := s.pool.QueryRow(ctx, `
		INSERT INTO areas (provider_id, code, name, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at
	`, a.ProviderID, a.Code, a.Name, a.Active).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create area: %w", err)
	}
	return nil
}

// UpdateArea updates an existing area scoped by provider.
func (s *Store) UpdateArea(ctx context.Context, a *domain.Area) error {
	a.Code = strings.ToUpper(strings.TrimSpace(a.Code))
	a.Name = strings.ToUpper(strings.TrimSpace(a.Name))
	err := s.pool.QueryRow(ctx, `
		UPDATE areas SET code = $3, name = $4, active = $5, updated_at = NOW()
		WHERE id = $1 AND provider_id = $2
		RETURNING updated_at
	`, a.ID, a.ProviderID, a.Code, a.Name, a.Active).Scan(&a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("update area: %w", err)
	}
	return nil
}

// DeleteArea removes an area scoped by provider.
func (s *Store) DeleteArea(ctx context.Context, providerID, areaID int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM areas WHERE id = $1 AND provider_id = $2`, areaID, providerID)
	if err != nil {
		return fmt.Errorf("delete area: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

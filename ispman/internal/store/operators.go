package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/carlosrabelo/ispman/ispman/internal/auth"
	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/jackc/pgx/v5"
)

// ListOperators returns operators visible in the current scope (all for superadmin, or provider-scoped).
func (s *Store) ListOperators(ctx context.Context, providerID *int64) ([]domain.Operator, error) {
	query := `
		SELECT o.id, o.username, o.name, o.role, o.provider_id, COALESCE(p.name, 'Global'),
		       o.active, o.created_at, o.updated_at
		FROM operators o
		LEFT JOIN providers p ON p.id = o.provider_id
	`
	var args []any
	if providerID != nil {
		query += ` WHERE o.provider_id = $1`
		args = append(args, *providerID)
	}
	query += ` ORDER BY o.username`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list operators: %w", err)
	}
	defer rows.Close()

	var out []domain.Operator
	for rows.Next() {
		var o domain.Operator
		if err := rows.Scan(
			&o.ID, &o.Username, &o.Name, &o.Role, &o.ProviderID,
			&o.ProviderName, &o.Active, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan operator: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// GetOperatorByUsername loads an operator including password_hash for authentication.
func (s *Store) GetOperatorByUsername(ctx context.Context, username string) (domain.Operator, error) {
	var o domain.Operator
	err := s.pool.QueryRow(ctx, `
		SELECT id, username, name, password_hash, role, provider_id, active, created_at, updated_at
		FROM operators
		WHERE username = $1
	`, strings.ToLower(strings.TrimSpace(username))).Scan(
		&o.ID, &o.Username, &o.Name, &o.PasswordHash, &o.Role,
		&o.ProviderID, &o.Active, &o.CreatedAt, &o.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrNotFound
	}
	return o, err
}

// GetOperatorByID loads an operator by ID.
func (s *Store) GetOperatorByID(ctx context.Context, id int64) (domain.Operator, error) {
	var o domain.Operator
	err := s.pool.QueryRow(ctx, `
		SELECT id, username, name, role, provider_id, active, created_at, updated_at
		FROM operators WHERE id = $1
	`, id).Scan(&o.ID, &o.Username, &o.Name, &o.Role, &o.ProviderID, &o.Active, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrNotFound
	}
	return o, err
}

// CreateOperator hashes the password and creates a new operator.
func (s *Store) CreateOperator(ctx context.Context, o *domain.Operator, rawPassword string) error {
	hash, err := auth.HashPassword(rawPassword)
	if err != nil {
		return err
	}
	o.Username = domain.NormalizeUsername(o.Username)
	err = s.pool.QueryRow(ctx, `
		INSERT INTO operators (username, name, password_hash, role, provider_id, active)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at
	`, o.Username, strings.TrimSpace(o.Name), hash, o.Role, o.ProviderID, o.Active).Scan(&o.ID, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create operator: %w", err)
	}
	return nil
}

// UpdateOperator updates operator profile, role, active state, and optionally password.
func (s *Store) UpdateOperator(ctx context.Context, o *domain.Operator, newPassword string) error {
	var passwordHash *string
	if strings.TrimSpace(newPassword) != "" {
		h, err := auth.HashPassword(newPassword)
		if err != nil {
			return err
		}
		passwordHash = &h
	}
	err := s.pool.QueryRow(ctx, `
		UPDATE operators SET
			name = $2,
			role = $3,
			provider_id = $4,
			active = $5,
			password_hash = COALESCE($6, password_hash),
			updated_at = NOW()
		WHERE id = $1
		RETURNING updated_at
	`, o.ID, strings.TrimSpace(o.Name), o.Role, o.ProviderID, o.Active, passwordHash).Scan(&o.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("update operator: %w", err)
	}
	return nil
}

// DeleteOperator deletes an operator by ID.
func (s *Store) DeleteOperator(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM operators WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete operator: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

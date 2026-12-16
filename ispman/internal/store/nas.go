package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/jackc/pgx/v5"
)

// ListNAS returns NAS devices visible to a provider (or all if providerID == 0).
func (s *Store) ListNAS(ctx context.Context, providerID int64) ([]domain.NAS, error) {
	query := `
		SELECT DISTINCT n.id, n.nasname, n.shortname, n.type, n.ports, n.secret,
		       COALESCE(n.server, ''), COALESCE(n.community, ''), COALESCE(n.description, '')
		FROM nas n
	`
	var args []any
	if providerID > 0 {
		query += ` INNER JOIN provider_nas pn ON pn.nas_id = n.id WHERE pn.provider_id = $1`
		args = append(args, providerID)
	}
	query += ` ORDER BY n.shortname, n.nasname`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list nas: %w", err)
	}
	defer rows.Close()

	var out []domain.NAS
	for rows.Next() {
		var n domain.NAS
		if err := rows.Scan(
			&n.ID, &n.NASName, &n.ShortName, &n.Type, &n.Ports,
			&n.Secret, &n.Server, &n.Community, &n.Description,
		); err != nil {
			return nil, fmt.Errorf("scan nas: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range out {
		pids, err := s.listNASProviders(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].ProviderIDs = pids
	}
	return out, nil
}

func (s *Store) listNASProviders(ctx context.Context, nasID int) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT provider_id FROM provider_nas WHERE nas_id = $1 ORDER BY provider_id`, nasID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GetNASByID loads a NAS device and its linked providers.
func (s *Store) GetNASByID(ctx context.Context, id int) (domain.NAS, error) {
	var n domain.NAS
	err := s.pool.QueryRow(ctx, `
		SELECT id, nasname, shortname, type, ports, secret,
		       COALESCE(server, ''), COALESCE(community, ''), COALESCE(description, '')
		FROM nas WHERE id = $1
	`, id).Scan(
		&n.ID, &n.NASName, &n.ShortName, &n.Type, &n.Ports,
		&n.Secret, &n.Server, &n.Community, &n.Description,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	pids, err := s.listNASProviders(ctx, n.ID)
	if err != nil {
		return n, err
	}
	n.ProviderIDs = pids
	return n, nil
}

// CreateNAS creates a FreeRADIUS NAS row and links it to providers.
func (s *Store) CreateNAS(ctx context.Context, n *domain.NAS) error {
	if strings.TrimSpace(n.Type) == "" {
		n.Type = "other"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin create nas: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	err = tx.QueryRow(ctx, `
		INSERT INTO nas (nasname, shortname, type, ports, secret, server, community, description)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`,
		strings.TrimSpace(n.NASName), strings.TrimSpace(n.ShortName), strings.TrimSpace(n.Type),
		n.Ports, strings.TrimSpace(n.Secret), strings.TrimSpace(n.Server),
		strings.TrimSpace(n.Community), strings.TrimSpace(n.Description),
	).Scan(&n.ID)
	if err != nil {
		return fmt.Errorf("insert nas: %w", err)
	}

	for _, pid := range n.ProviderIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO provider_nas (provider_id, nas_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, pid, n.ID); err != nil {
			return fmt.Errorf("link nas to provider %d: %w", pid, err)
		}
	}

	return tx.Commit(ctx)
}

// UpdateNAS updates a NAS row and optionally its provider links.
func (s *Store) UpdateNAS(ctx context.Context, n *domain.NAS) error {
	if strings.TrimSpace(n.Type) == "" {
		n.Type = "other"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin update nas: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE nas SET
			nasname = $2, shortname = $3, type = $4, ports = $5,
			secret = COALESCE(NULLIF($6, ''), secret),
			server = $7, community = $8, description = $9
		WHERE id = $1
	`,
		n.ID, strings.TrimSpace(n.NASName), strings.TrimSpace(n.ShortName),
		strings.TrimSpace(n.Type), n.Ports, strings.TrimSpace(n.Secret),
		strings.TrimSpace(n.Server), strings.TrimSpace(n.Community), strings.TrimSpace(n.Description),
	)
	if err != nil {
		return fmt.Errorf("update nas: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if len(n.ProviderIDs) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM provider_nas WHERE nas_id = $1`, n.ID); err != nil {
			return err
		}
		for _, pid := range n.ProviderIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO provider_nas (provider_id, nas_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, pid, n.ID); err != nil {
				return err
			}
		}
	}

	return tx.Commit(ctx)
}

// DeleteNAS deletes a NAS row.
func (s *Store) DeleteNAS(ctx context.Context, id int) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM nas WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete nas: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

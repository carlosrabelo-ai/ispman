package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/carlosrabelo/ispman/ispman/internal/auth"
	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("record not found")

// Store encapsulates all PostgreSQL persistence operations.
type Store struct {
	pool *pgxpool.Pool
}

// New creates a Store backed by the given pgx connection pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Pool exposes the underlying pgxpool for maintenance operations.
func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}

// Ping verifies database connectivity.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// SessionInfo represents an authenticated user session.
type SessionInfo struct {
	Operator         domain.Operator
	ActiveProviderID *int64
}

// CreateSession stores a hashed session token and returns the raw cookie value.
func (s *Store) CreateSession(ctx context.Context, operatorID int64, providerID *int64, ttl time.Duration) (string, error) {
	raw, hash, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}
	expiresAt := time.Now().Add(ttl)
	_, err = s.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash, operator_id, active_provider_id, expires_at)
		VALUES ($1, $2, $3, $4)
	`, hash, operatorID, providerID, expiresAt)
	if err != nil {
		return "", fmt.Errorf("insert session: %w", err)
	}
	return raw, nil
}

// GetSession retrieves the active session and operator for a raw token.
func (s *Store) GetSession(ctx context.Context, rawToken string) (*SessionInfo, error) {
	if rawToken == "" {
		return nil, ErrNotFound
	}
	hash := auth.HashToken(rawToken)
	var info SessionInfo
	err := s.pool.QueryRow(ctx, `
		SELECT o.id, o.username, o.name, o.role, o.provider_id, o.active, s.active_provider_id
		FROM sessions s
		INNER JOIN operators o ON o.id = s.operator_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW() AND o.active = TRUE
	`, hash).Scan(
		&info.Operator.ID,
		&info.Operator.Username,
		&info.Operator.Name,
		&info.Operator.Role,
		&info.Operator.ProviderID,
		&info.Operator.Active,
		&info.ActiveProviderID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query session: %w", err)
	}
	return &info, nil
}

// SetSessionProvider updates the active provider selected by a superadmin session.
func (s *Store) SetSessionProvider(ctx context.Context, rawToken string, providerID int64) error {
	hash := auth.HashToken(rawToken)
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET active_provider_id = $1 WHERE token_hash = $2
	`, providerID, hash)
	return err
}

// DeleteSession invalidates a session token.
func (s *Store) DeleteSession(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, auth.HashToken(rawToken))
	return err
}

// GetDashboardStats computes KPI metrics for a provider.
func (s *Store) GetDashboardStats(ctx context.Context, providerID int64) (domain.DashboardStats, error) {
	var stats domain.DashboardStats
	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE s.status = 'active' AND COALESCE(pm.is_payer, FALSE)) AS active_payers,
			COUNT(*) FILTER (WHERE s.status = 'active') AS active_total,
			COUNT(*) FILTER (WHERE s.status = 'blocked') AS blocked_count,
			COUNT(*) FILTER (WHERE s.status = 'canceled') AS canceled_count,
			COALESCE(SUM(COALESCE(p.monthly_price, 0)) FILTER (WHERE s.status = 'active' AND COALESCE(pm.is_payer, FALSE)), 0) AS monthly_revenue
		FROM subscribers s
		LEFT JOIN plans p ON p.id = s.plan_id
		LEFT JOIN payment_methods pm ON pm.code = s.payment_method_code
		WHERE s.provider_id = $1
	`, providerID).Scan(
		&stats.ActivePayers,
		&stats.ActiveTotal,
		&stats.BlockedCount,
		&stats.CanceledCount,
		&stats.MonthlyRevenue,
	)
	if err != nil {
		return stats, fmt.Errorf("query dashboard subscriber stats: %w", err)
	}

	err = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM radacct r
		INNER JOIN subscribers s ON s.radius_username = r.username
		WHERE r.acctstoptime IS NULL AND s.provider_id = $1
	`, providerID).Scan(&stats.OnlineCount)
	if err != nil {
		return stats, fmt.Errorf("query dashboard online stats: %w", err)
	}

	return stats, nil
}

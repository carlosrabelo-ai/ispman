package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/jackc/pgx/v5"
)

const providerColumns = `
	id, slug, name, domain, COALESCE(panel_host, ''), radius_username_mode,
	radius_prefix, radius_realm, logo_url, support_phone, dial_phone,
	primary_dns, secondary_dns, smtp_host, pop_host, website_url, downloads_url,
	legal_name, address, zip_code, contact_email, active, created_at, updated_at
`

func scanProvider(row pgx.Row) (domain.Provider, error) {
	var p domain.Provider
	err := row.Scan(
		&p.ID, &p.Slug, &p.Name, &p.Domain, &p.PanelHost, &p.RadiusUsernameMode,
		&p.RadiusPrefix, &p.RadiusRealm, &p.LogoURL, &p.SupportPhone, &p.DialPhone,
		&p.PrimaryDNS, &p.SecondaryDNS, &p.SMTPHost, &p.POPHost, &p.WebsiteURL, &p.DownloadsURL,
		&p.LegalName, &p.Address, &p.ZipCode, &p.ContactEmail, &p.Active, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// ListProviders returns all providers ordered by name.
func (s *Store) ListProviders(ctx context.Context) ([]domain.Provider, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+providerColumns+` FROM providers ORDER BY active DESC, name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list providers: %w", err)
	}
	defer rows.Close()

	var out []domain.Provider
	for rows.Next() {
		p, err := scanProvider(rows)
		if err != nil {
			return nil, fmt.Errorf("scan provider: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetProviderByID loads a provider by primary key.
func (s *Store) GetProviderByID(ctx context.Context, id int64) (domain.Provider, error) {
	return scanProvider(s.pool.QueryRow(ctx, `SELECT `+providerColumns+` FROM providers WHERE id = $1`, id))
}

// GetProviderByHost loads an active provider matching a panel_host header.
func (s *Store) GetProviderByHost(ctx context.Context, host string) (domain.Provider, error) {
	h := strings.ToLower(strings.TrimSpace(host))
	if i := strings.Index(h, ":"); i > 0 {
		h = h[:i]
	}
	if h == "" {
		return domain.Provider{}, ErrNotFound
	}
	return scanProvider(s.pool.QueryRow(ctx, `
		SELECT `+providerColumns+`
		FROM providers
		WHERE active = TRUE AND LOWER(panel_host) = $1
		LIMIT 1
	`, h))
}

// GetFirstActiveProvider returns the first active provider as fallback.
func (s *Store) GetFirstActiveProvider(ctx context.Context) (domain.Provider, error) {
	return scanProvider(s.pool.QueryRow(ctx, `
		SELECT `+providerColumns+` FROM providers WHERE active = TRUE ORDER BY id ASC LIMIT 1
	`))
}

// CreateProvider inserts a new tenant provider.
func (s *Store) CreateProvider(ctx context.Context, p *domain.Provider) error {
	p.Slug = domain.NormalizeUsername(p.Slug)
	p.Domain = strings.ToLower(strings.TrimSpace(p.Domain))
	p.PanelHost = strings.ToLower(strings.TrimSpace(p.PanelHost))
	if p.RadiusUsernameMode == "" {
		p.RadiusUsernameMode = domain.RadiusModePlain
	}

	var panelHost *string
	if p.PanelHost != "" {
		panelHost = &p.PanelHost
	}

	row := s.pool.QueryRow(ctx, `
		INSERT INTO providers (
			slug, name, domain, panel_host, radius_username_mode, radius_prefix, radius_realm,
			logo_url, support_phone, dial_phone, primary_dns, secondary_dns,
			smtp_host, pop_host, website_url, downloads_url, legal_name,
			address, zip_code, contact_email, active
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17,
			$18, $19, $20, $21
		) RETURNING `+providerColumns,
		p.Slug, strings.TrimSpace(p.Name), p.Domain, panelHost, p.RadiusUsernameMode,
		strings.TrimSpace(p.RadiusPrefix), strings.TrimSpace(p.RadiusRealm),
		strings.TrimSpace(p.LogoURL), strings.TrimSpace(p.SupportPhone), strings.TrimSpace(p.DialPhone),
		strings.TrimSpace(p.PrimaryDNS), strings.TrimSpace(p.SecondaryDNS),
		strings.TrimSpace(p.SMTPHost), strings.TrimSpace(p.POPHost),
		strings.TrimSpace(p.WebsiteURL), strings.TrimSpace(p.DownloadsURL),
		strings.TrimSpace(p.LegalName), strings.TrimSpace(p.Address),
		strings.TrimSpace(p.ZipCode), strings.TrimSpace(p.ContactEmail), p.Active,
	)

	created, err := scanProvider(row)
	if err != nil {
		return fmt.Errorf("create provider: %w", err)
	}
	*p = created
	return nil
}

// UpdateProvider updates an existing tenant provider.
func (s *Store) UpdateProvider(ctx context.Context, p *domain.Provider) error {
	p.Slug = domain.NormalizeUsername(p.Slug)
	p.Domain = strings.ToLower(strings.TrimSpace(p.Domain))
	p.PanelHost = strings.ToLower(strings.TrimSpace(p.PanelHost))
	if p.RadiusUsernameMode == "" {
		p.RadiusUsernameMode = domain.RadiusModePlain
	}

	var panelHost *string
	if p.PanelHost != "" {
		panelHost = &p.PanelHost
	}

	row := s.pool.QueryRow(ctx, `
		UPDATE providers SET
			slug = $2, name = $3, domain = $4, panel_host = $5,
			radius_username_mode = $6, radius_prefix = $7, radius_realm = $8,
			logo_url = $9, support_phone = $10, dial_phone = $11,
			primary_dns = $12, secondary_dns = $13, smtp_host = $14, pop_host = $15,
			website_url = $16, downloads_url = $17, legal_name = $18,
			address = $19, zip_code = $20, contact_email = $21, active = $22,
			updated_at = NOW()
		WHERE id = $1
		RETURNING `+providerColumns,
		p.ID, p.Slug, strings.TrimSpace(p.Name), p.Domain, panelHost,
		p.RadiusUsernameMode, strings.TrimSpace(p.RadiusPrefix), strings.TrimSpace(p.RadiusRealm),
		strings.TrimSpace(p.LogoURL), strings.TrimSpace(p.SupportPhone), strings.TrimSpace(p.DialPhone),
		strings.TrimSpace(p.PrimaryDNS), strings.TrimSpace(p.SecondaryDNS),
		strings.TrimSpace(p.SMTPHost), strings.TrimSpace(p.POPHost),
		strings.TrimSpace(p.WebsiteURL), strings.TrimSpace(p.DownloadsURL),
		strings.TrimSpace(p.LegalName), strings.TrimSpace(p.Address),
		strings.TrimSpace(p.ZipCode), strings.TrimSpace(p.ContactEmail), p.Active,
	)

	updated, err := scanProvider(row)
	if err != nil {
		return fmt.Errorf("update provider: %w", err)
	}
	*p = updated
	return nil
}

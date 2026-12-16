package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type seedProvider struct {
	slug               string
	name               string
	domain             string
	radiusUsernameMode string
	radiusPrefix       string
	radiusRealm        string
	logoURL            string
	supportPhone       string
	dialPhone          string
	primaryDNS         string
	secondaryDNS       string
	smtpHost           string
	popHost            string
	websiteURL         string
	downloadsURL       string
	legalName          string
	address            string
	zipCode            string
	contactEmail       string
	plans              []seedPlan
	areas              []seedArea
}

type seedPlan struct {
	code         string
	name         string
	radiusGroup  string
	downloadKbps int
	uploadKbps   int
	monthlyPrice float64
	syncRadius   bool
}

type seedArea struct {
	code string
	name string
}

// SeedDefaults populates reference payment methods, default superadmin, and demo providers when empty.
func SeedDefaults(ctx context.Context, pool *pgxpool.Pool, seedDemo bool, freeradiusSecret string) error {
	if err := seedPaymentMethods(ctx, pool); err != nil {
		return err
	}
	if err := seedDefaultAdmin(ctx, pool); err != nil {
		return err
	}
	if !seedDemo {
		return nil
	}
	return seedDemoData(ctx, pool, freeradiusSecret)
}

func seedPaymentMethods(ctx context.Context, pool *pgxpool.Pool) error {
	methods := []struct {
		code     string
		label    string
		category string
		isPayer  bool
		order    int
	}{
		{"BOLE-000", "BOLETO", "payer", true, 10},
		{"CART-000", "CARTEIRA", "payer", true, 20},
		{"CCRE-000", "CARTAO DE CREDITO", "payer", true, 30},
		{"DEBI-000", "DEBITO", "payer", true, 40},
		{"PERM-000", "PERMUTA", "payer", true, 50},
		{"AVAL-007", "AVALIACAO 07d", "trial", false, 60},
		{"AVAL-014", "AVALIACAO 14d", "trial", false, 70},
		{"AVAL-030", "AVALIACAO 30d", "trial", false, 80},
		{"CORT-000", "CORTESIA", "courtesy", false, 90},
		{"CORT-FUN", "CORTESIA FUNCIONARIO", "courtesy", false, 100},
		{"CORT-PAR", "CORTESIA PARCEIRO", "partner", false, 110},
	}

	for _, m := range methods {
		_, err := pool.Exec(ctx, `
			INSERT INTO payment_methods (code, label, category, is_payer, sort_order)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (code) DO UPDATE SET
				label = EXCLUDED.label,
				category = EXCLUDED.category,
				is_payer = EXCLUDED.is_payer,
				sort_order = EXCLUDED.sort_order
		`, m.code, m.label, m.category, m.isPayer, m.order)
		if err != nil {
			return fmt.Errorf("seed payment method %s: %w", m.code, err)
		}
	}
	return nil
}

func seedDefaultAdmin(ctx context.Context, pool *pgxpool.Pool) error {
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM operators`).Scan(&count); err != nil {
		return fmt.Errorf("count operators: %w", err)
	}
	if count > 0 {
		return nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash default admin password: %w", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO operators (username, name, password_hash, role, provider_id, active)
		VALUES ('admin', 'Administrador Global', $1, 'superadmin', NULL, TRUE)
	`, string(hash))
	if err != nil {
		return fmt.Errorf("insert default admin: %w", err)
	}
	return nil
}

func seedDemoData(ctx context.Context, pool *pgxpool.Pool, freeradiusSecret string) error {
	var providerCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM providers`).Scan(&providerCount); err != nil {
		return fmt.Errorf("count providers: %w", err)
	}
	if providerCount > 0 {
		return nil
	}

	if freeradiusSecret == "" {
		freeradiusSecret = "testing123"
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin demo seed: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var nasID int
	err = tx.QueryRow(ctx, `
		INSERT INTO nas (nasname, shortname, type, ports, secret, description)
		VALUES ('0.0.0.0/0', 'docker-dev', 'other', 1812, $1, 'Default Docker and development NAS')
		RETURNING id
	`, freeradiusSecret).Scan(&nasID)
	if err != nil {
		return fmt.Errorf("insert default nas: %w", err)
	}

	for _, p := range demoProviders() {
		var providerID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO providers (
				slug, name, domain, radius_username_mode, radius_prefix, radius_realm,
				logo_url, support_phone, dial_phone, primary_dns, secondary_dns,
				smtp_host, pop_host, website_url, downloads_url, legal_name,
				address, zip_code, contact_email, active
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, $8, $9, $10, $11,
				$12, $13, $14, $15, $16,
				$17, $18, $19, TRUE
			) RETURNING id
		`,
			p.slug, p.name, p.domain, p.radiusUsernameMode, p.radiusPrefix, p.radiusRealm,
			p.logoURL, p.supportPhone, p.dialPhone, p.primaryDNS, p.secondaryDNS,
			p.smtpHost, p.popHost, p.websiteURL, p.downloadsURL, p.legalName,
			p.address, p.zipCode, p.contactEmail,
		).Scan(&providerID)
		if err != nil {
			return fmt.Errorf("insert provider %s: %w", p.slug, err)
		}

		if _, err := tx.Exec(ctx, `INSERT INTO provider_nas (provider_id, nas_id) VALUES ($1, $2)`, providerID, nasID); err != nil {
			return fmt.Errorf("link nas to provider %s: %w", p.slug, err)
		}

		for _, pl := range p.plans {
			_, err := tx.Exec(ctx, `
				INSERT INTO plans (provider_id, code, name, radius_group, download_kbps, upload_kbps, monthly_price, sync_radius, active)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE)
			`, providerID, pl.code, pl.name, pl.radiusGroup, pl.downloadKbps, pl.uploadKbps, pl.monthlyPrice, pl.syncRadius)
			if err != nil {
				return fmt.Errorf("insert plan %s for %s: %w", pl.code, p.slug, err)
			}

			if err := upsertSeedGroupReply(ctx, tx, pl); err != nil {
				return err
			}
		}

		for _, ar := range p.areas {
			_, err := tx.Exec(ctx, `
				INSERT INTO areas (provider_id, code, name, active)
				VALUES ($1, $2, $3, TRUE)
			`, providerID, ar.code, ar.name)
			if err != nil {
				return fmt.Errorf("insert area %s for %s: %w", ar.code, p.slug, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit demo seed: %w", err)
	}
	return nil
}

func upsertSeedGroupReply(ctx context.Context, tx pgx.Tx, pl seedPlan) error {
	if pl.radiusGroup == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM radgroupreply WHERE groupname = $1`, pl.radiusGroup); err != nil {
		return fmt.Errorf("clear radgroupreply %s: %w", pl.radiusGroup, err)
	}

	attrs := []struct {
		attr string
		val  string
	}{
		{"Service-Type", "Framed-User"},
		{"Framed-Protocol", "PPP"},
	}
	if pl.downloadKbps > 0 {
		attrs = append(attrs, struct{ attr, val string }{"WISPr-Bandwidth-Max-Down", fmt.Sprintf("%d", pl.downloadKbps*1000)})
	}
	if pl.uploadKbps > 0 {
		attrs = append(attrs, struct{ attr, val string }{"WISPr-Bandwidth-Max-Up", fmt.Sprintf("%d", pl.uploadKbps*1000)})
	}

	for _, a := range attrs {
		_, err := tx.Exec(ctx, `
			INSERT INTO radgroupreply (groupname, attribute, op, value)
			VALUES ($1, $2, ':=', $3)
		`, pl.radiusGroup, a.attr, a.val)
		if err != nil {
			return fmt.Errorf("insert radgroupreply %s/%s: %w", pl.radiusGroup, a.attr, err)
		}
	}
	return nil
}

func demoProviders() []seedProvider {
	return []seedProvider{
		{
			slug:               "micnet",
			name:               "MicNet",
			domain:             "micnet.com.br",
			radiusUsernameMode: "plain",
			logoURL:            "/static/logos/micnet.gif",
			supportPhone:       "2101-8000",
			dialPhone:          "4004-0801",
			primaryDNS:         "200.252.204.9",
			secondaryDNS:       "200.252.204.10",
			smtpHost:           "smtp.micnet.com.br",
			popHost:            "pop.micnet.com.br",
			websiteURL:         "http://www.micnet.com.br",
			downloadsURL:       "http://ftp.micnet.com.br",
			legalName:          "MICNET INTERNET PROVIDER LTDA",
			address:            "Rua Major Otavio Pitaluga, 692 - Edificio ACIR - Sala 302 - Centro - Rondonopolis - MT - Brasil",
			zipCode:            "78.700-170",
			contactEmail:       "contato@micnet.com.br",
			plans: []seedPlan{
				{"ADSL-0001", "ADSL", "ADSL", 0, 0, 18.90, true},
				{"DIAL-0001", "DISCADO ILIMITADO", "PPP", 56, 33, 0.00, true},
				{"MAIL-0001", "EMAIL", "PPP", 0, 0, 0.00, false},
				{"SUSP-0001", "SUSPENSO", "PPP", 0, 0, 0.00, false},
				{"OFDM-0101", "OFDM IND 0512K", "PPPOE-512K", 512, 512, 49.80, true},
				{"OFDM-0102", "OFDM IND 1024K", "PPPOE-1024K", 1024, 1024, 74.80, true},
				{"OFDM-0103", "OFDM IND 1536K", "PPPOE-1536K", 1536, 1536, 99.80, true},
				{"OFDM-0201", "OFDM CON 0512K", "PPPOE-512K", 512, 512, 49.80, true},
				{"OFDM-0202", "OFDM CON 1024K", "PPPOE-1024K", 1024, 1024, 74.80, true},
				{"OFDM-0203", "OFDM CON 1536K", "PPPOE-1536K", 1536, 1536, 99.80, true},
				{"SAMS-0101", "SAMS IND 400K", "PPPOE-400K", 400, 400, 49.80, true},
				{"SAMS-0102", "SAMS IND 600K", "PPPOE-600K", 600, 600, 74.80, true},
				{"SAMS-0103", "SAMS IND 800K", "PPPOE-800K", 800, 800, 99.80, true},
				{"WIFI-0101", "WIFI IND 400K", "PPPOE-400K", 400, 400, 49.80, true},
				{"WIFI-0102", "WIFI IND 600K", "PPPOE-600K", 600, 600, 74.80, true},
				{"WIFI-0103", "WIFI IND 800K", "PPPOE-800K", 800, 800, 99.80, true},
				{"RA16", "MICNET 1024K", "PPPOE-1024K", 1024, 1024, 0.00, true},
				{"RA32", "MICNET 2048K", "PPPOE-2048K", 2048, 2048, 0.00, true},
			},
			areas: []seedArea{
				{"EACI", "EDIFICIO ACIR"},
				{"EAUR", "EDIFICIO PORTAL DAURORA"},
				{"ECAS", "EDIFICIO CASA BLANCA"},
				{"EMIK", "EDIFICIO MIKERINOS"},
				{"ESAM", "EDIFICIO SAMAMBAIA"},
				{"ESAN", "EDIFICIO SAN MARCO"},
				{"ESTA", "EDIFICIO SANTA MARIA"},
				{"ESOL", "EDIFICIO SOLAR DO SERRADO"},
				{"ETAI", "EDIFICIO TAIAMA"},
				{"EVIT", "EDIFICIO VITORIA REGIA"},
				{"T105", "TORRE 105 FM"},
				{"TACI", "TORRE ACIR"},
				{"TBUR", "TORRE BURITI"},
				{"TMAL", "TORRE MARECHAL RONDON"},
				{"TNAB", "TORRE NABOREIRO"},
				{"TSOL", "TORRE SOLAR DO SERRADO"},
				{"TVGB", "TORRE VILA GARCA BRANCA"},
			},
		},
		{
			slug:               "pedranet",
			name:               "PedraNet",
			domain:             "pedranet.com.br",
			radiusUsernameMode: "prefix",
			radiusPrefix:       "pn.",
			logoURL:            "/static/logos/pedranet.gif",
			supportPhone:       "3486-2320",
			dialPhone:          "4004-0801",
			primaryDNS:         "200.252.204.9",
			secondaryDNS:       "200.252.204.10",
			smtpHost:           "smtp.pedranet.com.br",
			popHost:            "pop.pedranet.com.br",
			websiteURL:         "http://www.pedranet.com.br",
			downloadsURL:       "http://ftp.pedranet.com.br",
			legalName:          "PEDRANET - PROVEDOR DE INTERNET",
			address:            "Rua Major Otavio Pitaluga, 692 - Edificio ACIR - Sala 302 - Centro - Rondonopolis - MT - Brasil",
			zipCode:            "78.700-170",
			contactEmail:       "contato@micnet.com.br",
			plans: []seedPlan{
				{"SUSP", "SUSPENSO", "PPP", 0, 0, 0.00, false},
				{"R1R1", "RADIO 150K", "PPPOE-150K", 150, 150, 55.00, true},
				{"R1R2", "RADIO 300K", "PPPOE-300K", 300, 300, 55.00, true},
				{"R1R3", "RADIO 450K", "PPPOE-450K", 450, 450, 85.00, true},
				{"R1R4", "RADIO 600K", "PPPOE-600K", 600, 600, 100.00, true},
				{"R1R5", "RADIO 750K", "PPPOE-750K", 750, 750, 100.00, true},
				{"R1R6", "RADIO 900K", "PPPOE-900K", 900, 900, 100.00, true},
			},
			areas: []seedArea{
				{"TOTV", "TORRE DE TV"},
			},
		},
		{
			slug:               "sjpnet",
			name:               "SJPNet",
			domain:             "sjpnet.com.br",
			radiusUsernameMode: "prefix",
			radiusPrefix:       "sj.",
			logoURL:            "/static/logos/sjpnet.gif",
			supportPhone:       "2101-8000",
			dialPhone:          "4004-0801",
			primaryDNS:         "200.252.204.9",
			secondaryDNS:       "200.252.204.10",
			smtpHost:           "smtp.sjpnet.com.br",
			popHost:            "pop.sjpnet.com.br",
			websiteURL:         "http://www.sjpnet.com.br",
			downloadsURL:       "http://ftp.sjpnet.com.br",
			legalName:          "SJPNET - PROVEDOR DE INTERNET",
			address:            "Rua Major Otavio Pitaluga, 692 - Edificio ACIR - Sala 302 - Centro - Rondonopolis - MT - Brasil",
			zipCode:            "78.700-170",
			contactEmail:       "contato@micnet.com.br",
			plans: []seedPlan{
				{"SUSP", "SUSPENSO", "PPP", 0, 0, 0.00, false},
				{"R2E1", "RADIO EMP 300K", "PPPOE-300K", 300, 300, 0.00, true},
				{"R2E2", "RADIO EMP 600K", "PPPOE-600K", 600, 600, 0.00, true},
				{"R2R1", "RADIO RES 300K", "PPPOE-300K", 300, 300, 0.00, true},
				{"R2R2", "RADIO RES 600K", "PPPOE-600K", 600, 600, 0.00, true},
			},
		},
	}
}

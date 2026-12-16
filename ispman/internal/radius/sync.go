package radius

import (
	"context"
	"fmt"
	"strings"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RadEntry represents a single row to be written into a FreeRADIUS attribute table.
type RadEntry struct {
	Username  string
	Attribute string
	Op        string
	Value     string
}

// SyncSpec describes the exact RADIUS state for a subscriber.
type SyncSpec struct {
	Active bool
	Check  *RadEntry
	Reply  []RadEntry
	Group  string
}

// BuildSyncPlan computes the deterministic FreeRADIUS 3 entries for a subscriber and optional plan.
func BuildSyncPlan(sub domain.Subscriber, plan *domain.Plan) SyncSpec {
	if sub.Status != domain.StatusActive {
		return SyncSpec{Active: false}
	}
	if plan != nil && !plan.SyncRadius {
		return SyncSpec{Active: false}
	}

	groupName := "PPP"
	if plan != nil && strings.TrimSpace(plan.RadiusGroup) != "" {
		groupName = strings.TrimSpace(plan.RadiusGroup)
	}

	spec := SyncSpec{
		Active: true,
		Check: &RadEntry{
			Username:  sub.RadiusUsername,
			Attribute: "Cleartext-Password",
			Op:        ":=",
			Value:     sub.PasswordPlain,
		},
		Group: groupName,
	}

	if ip := strings.TrimSpace(sub.StaticIP); ip != "" {
		spec.Reply = append(spec.Reply, RadEntry{
			Username:  sub.RadiusUsername,
			Attribute: "Framed-IP-Address",
			Op:        ":=",
			Value:     ip,
		})
	}

	return spec
}

// DeleteSubscriberTx removes all FreeRADIUS entries for a radius_username inside a transaction.
func DeleteSubscriberTx(ctx context.Context, tx pgx.Tx, radiusUsername string) error {
	if strings.TrimSpace(radiusUsername) == "" {
		return nil
	}
	queries := []string{
		`DELETE FROM radcheck WHERE username = $1`,
		`DELETE FROM radreply WHERE username = $1`,
		`DELETE FROM radusergroup WHERE username = $1`,
	}
	for _, q := range queries {
		if _, err := tx.Exec(ctx, q, radiusUsername); err != nil {
			return fmt.Errorf("delete radius entries for %s: %w", radiusUsername, err)
		}
	}
	return nil
}

// SyncSubscriberTx atomically updates radcheck, radreply, and radusergroup for a subscriber.
func SyncSubscriberTx(ctx context.Context, tx pgx.Tx, oldRadiusUsername string, sub domain.Subscriber, plan *domain.Plan) error {
	if oldRadiusUsername != "" && oldRadiusUsername != sub.RadiusUsername {
		if err := DeleteSubscriberTx(ctx, tx, oldRadiusUsername); err != nil {
			return err
		}
	}
	if err := DeleteSubscriberTx(ctx, tx, sub.RadiusUsername); err != nil {
		return err
	}

	spec := BuildSyncPlan(sub, plan)
	if !spec.Active {
		return nil
	}

	if spec.Check != nil {
		_, err := tx.Exec(ctx,
			`INSERT INTO radcheck (username, attribute, op, value) VALUES ($1, $2, $3, $4)`,
			spec.Check.Username, spec.Check.Attribute, spec.Check.Op, spec.Check.Value,
		)
		if err != nil {
			return fmt.Errorf("insert radcheck for %s: %w", sub.RadiusUsername, err)
		}
	}

	if spec.Group != "" {
		_, err := tx.Exec(ctx,
			`INSERT INTO radusergroup (username, groupname, priority) VALUES ($1, $2, 1)`,
			sub.RadiusUsername, spec.Group,
		)
		if err != nil {
			return fmt.Errorf("insert radusergroup for %s: %w", sub.RadiusUsername, err)
		}
	}

	for _, r := range spec.Reply {
		_, err := tx.Exec(ctx,
			`INSERT INTO radreply (username, attribute, op, value) VALUES ($1, $2, $3, $4)`,
			r.Username, r.Attribute, r.Op, r.Value,
		)
		if err != nil {
			return fmt.Errorf("insert radreply for %s: %w", sub.RadiusUsername, err)
		}
	}

	return nil
}

// SyncPlanGroupTx updates radgroupreply attributes for a plan's RADIUS group.
func SyncPlanGroupTx(ctx context.Context, tx pgx.Tx, plan domain.Plan) error {
	group := strings.TrimSpace(plan.RadiusGroup)
	if group == "" {
		return nil
	}

	if _, err := tx.Exec(ctx, `DELETE FROM radgroupreply WHERE groupname = $1`, group); err != nil {
		return fmt.Errorf("clear radgroupreply %s: %w", group, err)
	}

	entries := []struct {
		attr string
		val  string
	}{
		{"Service-Type", "Framed-User"},
		{"Framed-Protocol", "PPP"},
	}
	if plan.DownloadKbps > 0 {
		entries = append(entries, struct{ attr, val string }{"WISPr-Bandwidth-Max-Down", fmt.Sprintf("%d", plan.DownloadKbps*1000)})
	}
	if plan.UploadKbps > 0 {
		entries = append(entries, struct{ attr, val string }{"WISPr-Bandwidth-Max-Up", fmt.Sprintf("%d", plan.UploadKbps*1000)})
	}

	for _, e := range entries {
		if _, err := tx.Exec(ctx,
			`INSERT INTO radgroupreply (groupname, attribute, op, value) VALUES ($1, $2, ':=', $3)`,
			group, e.attr, e.val,
		); err != nil {
			return fmt.Errorf("insert radgroupreply %s/%s: %w", group, e.attr, err)
		}
	}
	return nil
}

// ResyncProvider recomputes radius_username for all subscribers of a provider and resyncs FreeRADIUS tables.
func ResyncProvider(ctx context.Context, pool *pgxpool.Pool, providerID int64) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin resync transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var mode, prefix, realm string
	err = tx.QueryRow(ctx,
		`SELECT radius_username_mode, radius_prefix, radius_realm FROM providers WHERE id = $1`,
		providerID,
	).Scan(&mode, &prefix, &realm)
	if err != nil {
		return 0, fmt.Errorf("load provider %d: %w", providerID, err)
	}

	rows, err := tx.Query(ctx, `
		SELECT s.id, s.username, s.radius_username, s.password_plain, s.static_ip, s.status,
		       p.id, p.radius_group, p.sync_radius
		FROM subscribers s
		LEFT JOIN plans p ON p.id = s.plan_id
		WHERE s.provider_id = $1
		ORDER BY s.id
	`, providerID)
	if err != nil {
		return 0, fmt.Errorf("query provider subscribers: %w", err)
	}

	type subRow struct {
		sub  domain.Subscriber
		old  string
		plan *domain.Plan
	}
	var items []subRow
	for rows.Next() {
		var item subRow
		var planID *int64
		var planGroup *string
		var planSync *bool
		if err := rows.Scan(
			&item.sub.ID, &item.sub.Username, &item.old, &item.sub.PasswordPlain,
			&item.sub.StaticIP, &item.sub.Status, &planID, &planGroup, &planSync,
		); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan subscriber during resync: %w", err)
		}
		if planID != nil {
			item.plan = &domain.Plan{
				ID:          *planID,
				RadiusGroup: *planGroup,
				SyncRadius:  *planSync,
			}
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate subscribers during resync: %w", err)
	}

	for _, item := range items {
		newRadUser, err := domain.FormatRadiusUsername(mode, prefix, realm, item.sub.Username)
		if err != nil {
			return 0, fmt.Errorf("format radius username for %s: %w", item.sub.Username, err)
		}
		item.sub.RadiusUsername = newRadUser

		if newRadUser != item.old {
			if _, err := tx.Exec(ctx,
				`UPDATE subscribers SET radius_username = $1, updated_at = NOW() WHERE id = $2`,
				newRadUser, item.sub.ID,
			); err != nil {
				return 0, fmt.Errorf("update subscriber %d radius_username: %w", item.sub.ID, err)
			}
		}

		if err := SyncSubscriberTx(ctx, tx, item.old, item.sub, item.plan); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit provider resync: %w", err)
	}
	return len(items), nil
}

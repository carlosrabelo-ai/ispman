package store

import (
	"context"
	"fmt"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
)

// ListOnlineSessions returns active RADIUS sessions scoped cleanly to a provider via subscriber ownership.
func (s *Store) ListOnlineSessions(ctx context.Context, providerID int64) ([]domain.OnlineSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.radacctid, s.username, s.radius_username, s.id, s.name,
		       COALESCE(HOST(r.nasipaddress), ''), COALESCE(HOST(r.framedipaddress), ''),
		       COALESCE(r.callingstationid, ''), r.acctstarttime,
		       COALESCE(r.acctsessiontime, 0), COALESCE(r.acctinputoctets, 0), COALESCE(r.acctoutputoctets, 0)
		FROM radacct r
		INNER JOIN subscribers s ON s.radius_username = r.username
		WHERE r.acctstoptime IS NULL AND s.provider_id = $1
		ORDER BY r.acctstarttime DESC, s.username ASC
	`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list online sessions: %w", err)
	}
	defer rows.Close()

	var out []domain.OnlineSession
	for rows.Next() {
		var sess domain.OnlineSession
		if err := rows.Scan(
			&sess.RadAcctID, &sess.Username, &sess.RadiusUser, &sess.SubscriberID, &sess.Subscriber,
			&sess.NASIPAddress, &sess.FramedIP, &sess.CallingID, &sess.StartTime,
			&sess.SessionTime, &sess.InputOctets, &sess.OutputOctets,
		); err != nil {
			return nil, fmt.Errorf("scan online session: %w", err)
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// ListStaticIPs returns Framed-IP-Address allocations in radreply scoped to a provider.
func (s *Store) ListStaticIPs(ctx context.Context, providerID int64) ([]domain.StaticIPEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT s.id, s.username, s.radius_username, s.name, s.status, rr.value
		FROM radreply rr
		INNER JOIN subscribers s ON s.radius_username = rr.username
		WHERE rr.attribute = 'Framed-IP-Address' AND s.provider_id = $1
		ORDER BY rr.value ASC, s.username ASC
	`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list static ips: %w", err)
	}
	defer rows.Close()

	var out []domain.StaticIPEntry
	for rows.Next() {
		var item domain.StaticIPEntry
		if err := rows.Scan(&item.SubscriberID, &item.Username, &item.RadiusUsername, &item.Name, &item.Status, &item.IP); err != nil {
			return nil, fmt.Errorf("scan static ip: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

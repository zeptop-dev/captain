package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/zeptop-dev/bosun/pkg/agentproto"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/zeptop-dev/bosun/pkg/spec"

	"github.com/zeptop-dev/captain/internal/agentendpoint"
	"github.com/zeptop-dev/captain/internal/domain"
)

const nodeCols = "id, name, token_hash, pair_code, public_addr, internal_addr, v6_addr, domain, monitor_url, version, platform, hostname, last_seen_at, applied_revision, upgrade_to, created_at, decoy_enabled, decoy_upstream, user_speed_limit_mbps, mita_quotas, egress_by_ingress, dstatus_sid, domain_shared, node_mode, reported_mode, mode_reported_at, mode_error, mode_managed, mode_revision, reported_mode_revision, monitor_group, agent_url, download_source, COALESCE((SELECT name_zh FROM node_display_groups WHERE name=nodes.monitor_group),''), COALESCE((SELECT name_en FROM node_display_groups WHERE name=nodes.monitor_group),'')"

func scanNode(row interface{ Scan(...any) error }) (*domain.Node, error) {
	var n domain.Node
	var tokenHash, pairCode sql.NullString
	var lastSeen sql.NullInt64
	var created, modeReported int64
	var decoy, mitaQ, egress, shared, modeManaged int
	if err := row.Scan(&n.ID, &n.Name, &tokenHash, &pairCode, &n.PublicAddr, &n.InternalAddr, &n.V6Addr, &n.Domain, &n.MonitorURL,
		&n.Version, &n.Platform, &n.Hostname, &lastSeen, &n.AppliedRevision, &n.UpgradeTo, &created, &decoy, &n.DecoyUpstream, &n.UserSpeedLimitMbps, &mitaQ, &egress, &n.DStatusSID, &shared, &n.Mode, &n.ReportedMode, &modeReported, &n.ModeError, &modeManaged, &n.ModeRevision, &n.ReportedModeRevision, &n.MonitorGroup, &n.AgentURL, &n.DownloadSource, &n.MonitorGroupZH, &n.MonitorGroupEN); err != nil {
		return nil, wrapNotFound(err)
	}
	n.ModeManaged = modeManaged != 0
	if modeReported > 0 {
		t := unix(modeReported)
		n.ModeReportedAt = &t
	}
	n.Paired = tokenHash.Valid && tokenHash.String != ""
	n.DomainShared = shared != 0
	n.DecoyEnabled = decoy != 0
	n.MitaQuotas = mitaQ != 0
	n.EgressByIngress = egress != 0
	n.PairCode = pairCode.String
	n.LastSeenAt = unixPtr(lastSeen)
	n.CreatedAt = unix(created)
	return &n, nil
}

// CreateNode inserts a node with a fresh pairing code valid for ttl.
func (s *Store) CreateNode(ctx context.Context, n *domain.Node, pairCode string, ttl time.Duration) error {
	return s.CreateNodeWithAddressPolicy(ctx, n, pairCode, ttl, false, false)
}

// CreateNodeWithAddressPolicy atomically saves a new node and its explicit
// address policy. Legacy callers retain fixed addresses.
func (s *Store) CreateNodeWithAddressPolicy(ctx context.Context, n *domain.Node, pairCode string, ttl time.Duration, auto4, auto6 bool) error {
	var err error
	if n.AgentURL, err = agentendpoint.NormalizeURL(n.AgentURL); err != nil {
		return err
	}
	if n.DownloadSource, err = agentendpoint.NormalizeDownloadSource(n.DownloadSource); err != nil {
		return err
	}
	n.Mode = n.Mode.Effective()
	if n.Mode == spec.NodeMonitor {
		n.ModeRevision = 1
	}
	if err := n.Mode.Validate(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := validateNodeDomain(ctx, tx, n, nil); err != nil {
		return err
	}
	ts := now()
	res, err := tx.ExecContext(ctx, `INSERT INTO nodes (name, pair_code, pair_code_expires_at, public_addr, internal_addr, v6_addr, domain, monitor_url, dstatus_sid, created_at, updated_at, domain_shared, node_mode, mode_managed, mode_revision, address_auto_v4, address_auto_v6, display_order, region_mode, probe_info_json, agent_url, download_source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(display_order),0)+1 FROM nodes), 'auto', '{"traffic_reset":{"mode":"expiry"}}', ?, ?)`,
		n.Name, pairCode, time.Now().Add(ttl).Unix(), n.PublicAddr, n.InternalAddr, n.V6Addr, n.Domain, n.MonitorURL, n.DStatusSID, ts, ts, boolInt(n.DomainShared), n.Mode, boolInt(n.Mode == spec.NodeMonitor), n.ModeRevision, boolInt(auto4), boolInt(auto6), n.AgentURL, n.DownloadSource)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	n.ID, _ = res.LastInsertId()
	n.PairCode = pairCode
	n.ModeManaged = n.Mode == spec.NodeMonitor
	n.CreatedAt = unix(ts)
	return nil
}

func (s *Store) NodeByID(ctx context.Context, id int64) (*domain.Node, error) {
	return scanNode(s.db.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE id = ?`, id))
}

func (s *Store) NodeByTokenHash(ctx context.Context, hash string) (*domain.Node, error) {
	return scanNode(s.db.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE token_hash = ?`, hash))
}

// RedeemPairCode consumes a valid pairing code: sets the token hash, clears
// the code, records agent details. Returns the node or ErrNotFound.
func (s *Store) RedeemPairCode(ctx context.Context, code, tokenHash, hostname, version, platform string) (*domain.Node, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE nodes SET token_hash = ?, pair_code = NULL, pair_code_expires_at = NULL,
		address_json = '{}', address_dns_pending = 0, wireguard_json = 'null', wireguard_reported_at = NULL, runtime_reported_at = NULL, runtime_report_seq = 0, runtime_report_json = 'null', probe_renewal_json = '{}', hostname = ?, version = ?, platform = ?, last_seen_at = ?, updated_at = ?
		WHERE pair_code = ? AND pair_code_expires_at > ? AND token_hash IS NULL`,
		tokenHash, hostname, version, platform, now(), now(), code, now())
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.NodeByTokenHash(ctx, tokenHash)
}

// FillPublicAddr records the address a node paired from when the operator
// left public_addr blank, so a fresh node is reachable in subscriptions
// without a second edit. Automatic nodes wait for confirmed observations;
// an address already set is never touched.
func (s *Store) FillPublicAddr(ctx context.Context, id int64, addr string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET public_addr = ?, updated_at = ? WHERE id = ? AND address_auto_v4 = 0 AND (public_addr IS NULL OR public_addr = '')`, addr, now(), id)
	return err
}

func (s *Store) ListNodes(ctx context.Context) ([]*domain.Node, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+nodeCols+` FROM nodes ORDER BY display_order,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// TouchNode records a report: liveness, applied revision, host and core status.
func (s *Store) TouchNode(ctx context.Context, id int64, version, revision string, host spec.SystemStatus, cores any, certs any) error {
	hostJSON, _ := json.Marshal(MonitorSnapshot(host, time.Now()))
	coresJSON, _ := json.Marshal(cores)
	certsJSON, _ := json.Marshal(certs)
	if certs == nil {
		certsJSON = []byte("[]")
	}
	// A node that reports the requested release has finished upgrading.
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET last_seen_at = ?, version = COALESCE(NULLIF(?, ''), version), applied_revision = ?, host_status_json = ?, host_reported_at = ?, cores_json = ?, certs_json = ?,
		upgrade_to = CASE WHEN upgrade_to = ? THEN '' ELSE upgrade_to END, updated_at = ? WHERE id = ?`,
		now(), version, revision, string(hostJSON), now(), string(coresJSON), string(certsJSON), version, now(), id)
	return err
}

const inboundCols = "id, node_id, tag, protocol, listen, port, core, settings_json, group_id, enabled, sort, ingress_id"

func inboundColsPrefixed(p string) string {
	return p + ".id, " + p + ".node_id, " + p + ".tag, " + p + ".protocol, " + p + ".listen, " + p + ".port, " + p + ".core, " + p + ".settings_json, " + p + ".group_id, " + p + ".enabled, " + p + ".sort, " + p + ".ingress_id"
}

func unmarshalSettings(raw string, ib *domain.Inbound) error {
	return json.Unmarshal([]byte(raw), &ib.Settings)
}

func scanInbound(row interface{ Scan(...any) error }) (*domain.Inbound, error) {
	var ib domain.Inbound
	var settings string
	var group, ingress sql.NullInt64
	var enabled int
	if err := row.Scan(&ib.ID, &ib.NodeID, &ib.Tag, &ib.Protocol, &ib.Listen, &ib.Port, &ib.Core, &settings, &group, &enabled, &ib.Sort, &ingress); err != nil {
		return nil, wrapNotFound(err)
	}
	if err := json.Unmarshal([]byte(settings), &ib.Settings); err != nil {
		return nil, err
	}
	ib.GroupID, ib.IngressID = int64Ptr(group), int64Ptr(ingress)
	ib.Enabled = enabled == 1
	return &ib, nil
}

func (s *Store) CreateInbound(ctx context.Context, ib *domain.Inbound) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	next := *ib
	if err = writeInboundTx(ctx, tx, &next, true); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	*ib = next
	return nil
}

// writeInboundTx is shared by individual writes and atomic topology changesets.
// Callers must refresh affected line intent in the same transaction after edits.
func writeInboundTx(ctx context.Context, tx *sql.Tx, ib *domain.Inbound, create bool) error {
	if err := guardStandaloneInboundTx(ctx, tx, ib, create); err != nil {
		return err
	}
	settings, err := json.Marshal(ib.Settings)
	if err != nil {
		return err
	}
	if err = checkRolloutInboundTx(ctx, tx, ib); err != nil {
		return err
	}
	if !create && ib.Settings.Standalone == nil {
		if err = guardLegacyAccessTx(ctx, tx, ib); err != nil {
			return err
		}
	}
	if !create && ib.Settings.Standalone != nil {
		if err := writeAccess(ctx, tx, ib.ID, domain.AccessNone, nil); err != nil {
			return err
		}
	}
	ts := now()
	if create {
		res, err := tx.ExecContext(ctx, `INSERT INTO inbounds (node_id, tag, protocol, listen, port, core, settings_json, group_id, enabled, sort, ingress_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, ib.NodeID, ib.Tag, ib.Protocol, ib.Listen, ib.Port, ib.Core, string(settings), nullInt64(ib.GroupID), boolInt(ib.Enabled), ib.Sort, nullInt64(ib.IngressID), ts, ts)
		if err != nil {
			return err
		}
		ib.ID, err = res.LastInsertId()
		if err == nil && (ib.AccessPolicy != "" || planAccessCreation(ctx) || ib.Settings.Standalone != nil) {
			if ib.AccessPolicy != "" && ib.AccessPolicy != "none" {
				return ErrInvalidAccess
			}
			return writeAccess(ctx, tx, ib.ID, domain.AccessNone, nil)
		}
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE inbounds SET tag=?, protocol=?, listen=?, port=?, core=?, settings_json=?, group_id=?, enabled=?, sort=?, ingress_id=?, updated_at=? WHERE id=?`, ib.Tag, ib.Protocol, ib.Listen, ib.Port, ib.Core, string(settings), nullInt64(ib.GroupID), boolInt(ib.Enabled), ib.Sort, nullInt64(ib.IngressID), ts, ib.ID)
	return err
}

// InboundsByNode lists enabled inbounds of a node.
func (s *Store) InboundsByNode(ctx context.Context, nodeID int64) ([]*domain.Inbound, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+inboundCols+` FROM inbounds WHERE node_id = ? AND enabled = 1 ORDER BY sort, id`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Inbound
	for rows.Next() {
		ib, err := scanInbound(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ib)
	}
	return out, rows.Err()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// UpdateNode changes editable node fields.
func (s *Store) UpdateNode(ctx context.Context, n *domain.Node) error {
	return s.UpdateNodeWithAgentSettings(ctx, n, nil, nil)
}

// UpdateNodeWithAgentSettings updates installation choices atomically with the
// legacy node edit. Nil preserves them, so older callers cannot reset them.
// No change is sent to an already running agent's local configuration.
func (s *Store) UpdateNodeWithAgentSettings(ctx context.Context, n *domain.Node, agentURL, downloadSource *string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	old, err := scanNode(tx.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE id = ?`, n.ID))
	if err != nil {
		return err
	}
	n.AgentURL, n.DownloadSource = old.AgentURL, old.DownloadSource
	if agentURL != nil {
		if n.AgentURL, err = agentendpoint.NormalizeURL(*agentURL); err != nil {
			return err
		}
	}
	if downloadSource != nil {
		if n.DownloadSource, err = agentendpoint.NormalizeDownloadSource(*downloadSource); err != nil {
			return err
		}
	}
	if err := validateNodeDomain(ctx, tx, n, old); err != nil {
		return err
	}
	// An explicit edit to a published address opts that family back into fixed
	// mode. Old clients that leave the value unchanged preserve following.
	if n.PublicAddr != old.PublicAddr {
		if _, err = tx.ExecContext(ctx, `UPDATE nodes SET address_auto_v4=0,address_fallback_changed_v4=MAX(address_fallback_changed_v4,unixepoch()),address_json=json_remove(address_json,'$.fallback_follow_ipv4') WHERE id=?`, n.ID); err != nil {
			return err
		}
	}
	if n.V6Addr != old.V6Addr {
		if _, err = tx.ExecContext(ctx, `UPDATE nodes SET address_auto_v6=0,address_fallback_changed_v6=MAX(address_fallback_changed_v6,unixepoch()),address_json=json_remove(address_json,'$.fallback_follow_ipv6') WHERE id=?`, n.ID); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE nodes SET name = ?, public_addr = ?, internal_addr = ?, v6_addr = ?, domain = ?, monitor_url = ?, decoy_enabled = ?, decoy_upstream = ?, user_speed_limit_mbps = ?, mita_quotas = ?, egress_by_ingress = ?, dstatus_sid = ?, domain_shared = ?, agent_url = ?, download_source = ?, updated_at = ? WHERE id = ?`,
		n.Name, n.PublicAddr, n.InternalAddr, n.V6Addr, n.Domain, n.MonitorURL, boolInt(n.DecoyEnabled), n.DecoyUpstream, n.UserSpeedLimitMbps, boolInt(n.MitaQuotas), boolInt(n.EgressByIngress), n.DStatusSID, boolInt(n.DomainShared), n.AgentURL, n.DownloadSource, now(), n.ID)
	if err != nil {
		return err
	}
	if n.PublicAddr != old.PublicAddr || n.V6Addr != old.V6Addr {
		if err = refreshInheritedIngressesTx(ctx, tx, n.ID); err != nil {
			return err
		}
	}
	if n.PublicAddr != old.PublicAddr || n.V6Addr != old.V6Addr || n.Domain != old.Domain || n.DomainShared != old.DomainShared || n.InternalAddr != old.InternalAddr {
		if err = refreshLinesForNodeTx(ctx, tx, n.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ResetPairCode issues a fresh pairing code and revokes the current token.
// ResetPairCode must be called under Topology when serving requests.
func (s *Store) ResetPairCode(ctx context.Context, id int64, code string, ttl time.Duration) error {
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET pair_code = ?, pair_code_expires_at = ?, token_hash = NULL, cores_json = 'null', address_json = '{}', address_dns_pending = 0, wireguard_json = 'null', wireguard_reported_at = NULL, runtime_reported_at = NULL, runtime_report_seq = 0, runtime_report_json = 'null', probe_renewal_json = '{}', reported_mode = '', mode_reported_at = 0, reported_mode_revision = 0, mode_error = '', updated_at = ? WHERE id = ?`,
		code, time.Now().Add(ttl).Unix(), now(), id)
	return err
}

func (s *Store) DeleteNode(ctx context.Context, id int64) error {
	if err := s.CheckClientChainRemoval(ctx, "node", id); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if used, err := nodeHasLines(ctx, tx, id); err != nil {
		return err
	} else if used {
		return ErrLineInUse
	}
	if err := bumpDetachedInfraAssetTx(ctx, tx, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM nodes WHERE id = ?`, id); err != nil {
		return err
	}
	// Rows the node reported, which carry no foreign key (see DeleteUser).
	for _, q := range []string{
		`DELETE FROM conn_log WHERE node_id = ?`,
		`DELETE FROM audit_log WHERE node_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// NodeStatus is the last reported host/core state.
type NodeStatus struct {
	WireGuard     json.RawMessage `json:"wireguard"`
	CoreInventory json.RawMessage `json:"core_inventory"`
	Host          json.RawMessage `json:"host"`
	Cores         json.RawMessage `json:"cores"`
	Certs         json.RawMessage `json:"certs"`
	Doctor        json.RawMessage `json:"doctor"` // last agentproto.DoctorReport, or null
	WARP          json.RawMessage `json:"warp"`   // public part of the node's WARP account, or null
}

// SetNodeWARP stores the public part of the node's registered WARP account.
func (s *Store) SetNodeWARP(ctx context.Context, id int64, account json.RawMessage) error {
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET warp_json = ? WHERE id = ?`, string(account), id)
	return err
}

// SetNodeDoctor stores the node's latest self-check report.
func (s *Store) SetNodeDoctor(ctx context.Context, id int64, report any) error {
	b, err := json.Marshal(report)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = setNodeDoctorTx(ctx, tx, id, b); err != nil {
		return err
	}
	return tx.Commit()
}

// DoctorFails returns, per node, whether the last self-check had failures.
func (s *Store) DoctorFails(ctx context.Context) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, doctor_json FROM nodes WHERE doctor_json <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var rep struct {
			Summary struct {
				Fail int `json:"fail"`
			} `json:"summary"`
		}
		if json.Unmarshal([]byte(raw), &rep) == nil && rep.Summary.Fail > 0 {
			out[id] = true
		}
	}
	return out, rows.Err()
}

func (s *Store) NodeStatus(ctx context.Context, id int64) (*NodeStatus, error) {
	var host, cores, certs, doctor, warp, inventory, wireguard string
	if err := s.db.QueryRowContext(ctx, `SELECT host_status_json, cores_json, certs_json, doctor_json, warp_json, core_inventory_json, wireguard_json FROM nodes WHERE id = ?`, id).Scan(&host, &cores, &certs, &doctor, &warp, &inventory, &wireguard); err != nil {
		return nil, wrapNotFound(err)
	}
	if warp == "" {
		warp = "null"
	}
	if certs == "" {
		certs = "[]"
	}
	if doctor == "" {
		doctor = "null"
	}
	return &NodeStatus{WireGuard: json.RawMessage(wireguard), CoreInventory: json.RawMessage(inventory), Host: json.RawMessage(host), Cores: json.RawMessage(cores), Certs: json.RawMessage(certs), Doctor: json.RawMessage(doctor), WARP: json.RawMessage(warp)}, nil
}

// AllInboundsByNode lists inbounds of a node including disabled ones.
func (s *Store) AllInboundsByNode(ctx context.Context, nodeID int64) ([]*domain.Inbound, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+inboundCols+` FROM inbounds WHERE node_id = ? ORDER BY sort, id`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Inbound
	for rows.Next() {
		ib, err := scanInbound(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ib)
	}
	return out, rows.Err()
}

func (s *Store) InboundByID(ctx context.Context, id int64) (*domain.Inbound, error) {
	return scanInbound(s.db.QueryRowContext(ctx, `SELECT `+inboundCols+` FROM inbounds WHERE id = ?`, id))
}

func (s *Store) UpdateInbound(ctx context.Context, ib *domain.Inbound) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = writeInboundTx(ctx, tx, ib, false); err != nil {
		return err
	}
	if err = refreshFollowingEntriesTx(ctx, tx, ib.NodeID); err != nil {
		return err
	}
	if err = refreshLinesForNodeTx(ctx, tx, ib.NodeID); err != nil {
		return err
	}
	if err = validateInboundEntryIPVersionsTx(ctx, tx, ib); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteInbound(ctx context.Context, id int64) error {
	if err := s.CheckClientChainRemoval(ctx, "inbound", id); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if used, err := rolloutInboundReferencedTx(ctx, tx, id); err != nil {
		return err
	} else if used {
		return ErrLineInUse
	}
	if used, err := hasInternalForwardReference(ctx, tx, 0, id); err != nil {
		return err
	} else if used {
		return ErrLineInUse
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM inbounds WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// NodeTrafficToday sums today's traffic per node from daily buckets.
func (s *Store) NodeTrafficToday(ctx context.Context, day time.Time) (map[int64]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.node_id, SUM(t.up_bytes + t.down_bytes) FROM traffic_daily t JOIN inbounds i ON i.id = t.inbound_id WHERE t.day = ? GROUP BY i.node_id`,
		day.UTC().Truncate(24*time.Hour).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, sum int64
		if err := rows.Scan(&id, &sum); err != nil {
			return nil, err
		}
		out[id] = sum
	}
	return out, rows.Err()
}

// SetNodeUpgrade records the release a node should upgrade to ("" cancels).
func (s *Store) SetNodeUpgrade(ctx context.Context, id int64, version string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requestNodeUpgradeTx(ctx, tx, id, version, time.Now()); err != nil {
		return err
	}
	return tx.Commit()
}

// SetAllNodesUpgrade asks every paired node not already on version to upgrade.
func (s *Store) SetAllNodesUpgrade(ctx context.Context, version string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM nodes WHERE token_hash<>'' AND version<>? ORDER BY id`, version)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return 0, err
	}
	at := time.Now()
	for _, id := range ids {
		if err = requestNodeUpgradeTx(ctx, tx, id, version, at); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), tx.Commit()
}

// CertProblems returns, per node, whether any automatic certificate has an
// error or expires within 14 days.
func (s *Store) CertProblems(ctx context.Context, at time.Time) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, certs_json FROM nodes WHERE certs_json <> '' AND certs_json <> '[]'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var certs []agentproto.CertStatus
		_ = json.Unmarshal([]byte(raw), &certs)
		for _, c := range certs {
			if c.Error != "" || (!c.NotAfter.IsZero() && c.NotAfter.Before(at.Add(14*24*time.Hour))) {
				out[id] = true
			}
		}
	}
	return out, rows.Err()
}

// PairCodeValid reports whether code can still be redeemed.
func (s *Store) PairCodeValid(ctx context.Context, code string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE pair_code = ? AND pair_code_expires_at > ? AND token_hash IS NULL`, code, now()).Scan(&n)
	return n > 0, err
}

// TrafficSeqSeen reports whether the node's report batch was already
// applied, and records it when it is new. An agent that does not number
// its batches (seq 0, before bosun 0.46) is always applied, as before.
//
// A batch is new when its number is ahead of the last one, or so far
// behind that the agent must have restarted with a fresh series (bosun
// ≥ 0.46.1 seeds it from the clock, so a restart moves it forward
// instead). Everything in between is a repeat: an agent re-sends a batch
// it could not acknowledge under the same number, and a copy delayed past
// the following batch must not be charged twice — when in doubt, drop it
// rather than bill it.
const seqRestartGap = 1000

func (s *Store) TrafficSeqSeen(ctx context.Context, nodeID int64, seq uint64) (bool, error) {
	if seq == 0 {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx, `UPDATE nodes SET traffic_seq = ? WHERE id = ? AND (traffic_seq < ? OR traffic_seq - ? > ?)`,
		int64(seq), nodeID, int64(seq), int64(seq), int64(seqRestartGap))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 0, nil
}

// ObserveNodeHostname preserves the last known name for old agents and failed
// reads. A report from a replaced pairing must not update the new identity.
func (s *Store) ObserveNodeHostname(ctx context.Context, id int64, tokenHash, hostname string) error {
	if hostname == "" || len(hostname) > 255 || !utf8.ValidString(hostname) || strings.IndexFunc(hostname, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET hostname = ? WHERE id = ? AND token_hash = ? AND hostname <> ?`, hostname, id, tokenHash, hostname)
	return err
}

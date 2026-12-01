package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/zeptop-dev/bosun/pkg/agentproto"
)

type AgentChannel struct {
	Revision   uint64 `json:"revision"`
	Mode       string `json:"mode"`
	Active     string `json:"active"`
	Reason     string `json:"reason"`
	ObservedAt int64  `json:"observed_at"`
}

func (s *Store) AgentChannel(ctx context.Context, id int64) (AgentChannel, error) {
	out := AgentChannel{Mode: "auto"}
	if _, err := s.NodeByID(ctx, id); err != nil {
		return out, err
	}
	err := s.db.QueryRowContext(ctx, `SELECT c.revision,c.mode,CASE WHEN c.token_hash=n.token_hash THEN c.active ELSE '' END,CASE WHEN c.token_hash=n.token_hash THEN c.reason ELSE '' END,CASE WHEN c.token_hash=n.token_hash THEN c.observed_at ELSE 0 END FROM node_agent_channels c JOIN nodes n ON n.id=c.node_id WHERE c.node_id=?`, id).Scan(&out.Revision, &out.Mode, &out.Active, &out.Reason, &out.ObservedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return out, err
}
func (s *Store) SetAgentChannel(ctx context.Context, id int64, mode string) error {
	if !agentproto.ValidChannelMode(mode) {
		return ErrAgentHTTPSInvalid
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO node_agent_channels(node_id,mode,revision) VALUES(?,?,1) ON CONFLICT(node_id) DO UPDATE SET mode=excluded.mode,revision=node_agent_channels.revision+1`, id, mode)
	return err
}
func (s *Store) ObserveAgentChannel(ctx context.Context, id int64, hash, active, reason string) error {
	if active != "websocket" && active != "http" && active != "pull" {
		return nil
	}
	switch reason {
	case "", "websocket_unavailable", "http_unavailable", "proxy_transport":
	default:
		reason = ""
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO node_agent_channels(node_id,token_hash,active,reason,observed_at) SELECT id,?,?,?,? FROM nodes WHERE id=? AND token_hash=? ON CONFLICT(node_id) DO UPDATE SET token_hash=excluded.token_hash,active=excluded.active,reason=excluded.reason,observed_at=excluded.observed_at`, hash, active, reason, time.Now().Unix(), id, hash)
	return err
}

// Feedback keeps delivery/session/sequence fences and rendered evidence atomic,
// without touching billing receipts or counter sampling boundaries.
func (s *Store) RecordAgentFeedback(ctx context.Context, id int64, hash string, in agentproto.Feedback) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var found int
	if err = tx.QueryRowContext(ctx, `SELECT 1 FROM nodes WHERE id=? AND token_hash=?`, id, hash).Scan(&found); err != nil {
		return wrapNotFound(err)
	}
	var previous uint64
	if in.ConfigReceipt != nil {
		if err = tx.QueryRowContext(ctx, `SELECT receipt_sequence FROM node_config_sessions WHERE node_id=? AND token_identity=? AND session=?`, id, hash, in.ConfigReceipt.Session).Scan(&previous); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if err = recordNodeConfigReceiptTx(ctx, tx, id, hash, in.ConfigReceipt, in.AppliedRevision, time.Now(), in.RenderedConfig); err != nil {
		return err
	}
	var accepted uint64
	if in.ConfigReceipt != nil {
		if err = tx.QueryRowContext(ctx, `SELECT receipt_sequence FROM node_config_sessions WHERE node_id=? AND token_identity=? AND session=? AND retired_at IS NULL`, id, hash, in.ConfigReceipt.Session).Scan(&accepted); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if accepted > previous && in.ConfigReceipt != nil && accepted == in.ConfigReceipt.Sequence && len(in.Doctor) > 0 && string(in.Doctor) != "null" {
		if err = setNodeDoctorTx(ctx, tx, id, in.Doctor); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Regular reports and independent feedback can finish in either order. Compare
// parsed timestamps (not RFC3339 strings, whose fractions vary) in one write
// transaction so a late accounting report cannot restore an older Doctor.
func setNodeDoctorTx(ctx context.Context, tx *sql.Tx, id int64, raw []byte) error {
	var existing string
	if err := tx.QueryRowContext(ctx, `SELECT doctor_json FROM nodes WHERE id=?`, id).Scan(&existing); err != nil {
		return wrapNotFound(err)
	}
	var old, new struct {
		At time.Time `json:"at"`
	}
	oldErr := json.Unmarshal([]byte(existing), &old)
	newErr := json.Unmarshal(raw, &new)
	if oldErr == nil && newErr == nil && !old.At.IsZero() && !new.At.IsZero() && old.At.After(new.At) && old.At.Before(time.Now().Add(30*time.Second)) {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE nodes SET doctor_json=? WHERE id=?`, string(raw), id)
	return err
}

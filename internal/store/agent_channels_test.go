package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/zeptop-dev/bosun/pkg/agentproto"
)

func TestFeedbackDoctorCannotReplayOrCrossIdentity(t *testing.T) {
	s, id, at, _ := configEvidenceRig(t)
	ctx := context.Background()
	d := configDelivery(t, s, id, configSessionA, "cfg1-structure", "state-one", at)
	r := configReceipt(d, "cfg1-structure", "state-one", 1, at)
	in := agentproto.Feedback{AppliedRevision: r.StateRevision, ConfigReceipt: r, Doctor: json.RawMessage(`{"checks":[]}`)}
	if err := s.RecordAgentFeedback(ctx, id, configTestToken, in); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := s.db.QueryRow(`SELECT doctor_json FROM nodes WHERE id=?`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != string(in.Doctor) {
		t.Fatal("doctor evidence not accepted", raw)
	}
	in.Doctor = json.RawMessage(`{"checks":[{"status":"fail"}]}`)
	if err := s.RecordAgentFeedback(ctx, id, configTestToken, in); err != nil {
		t.Fatal(err)
	}
	s.db.QueryRow(`SELECT doctor_json FROM nodes WHERE id=?`, id).Scan(&raw)
	if raw == string(in.Doctor) {
		t.Fatal("replayed receipt overwrote Doctor")
	}
	r.Sequence++
	r.ObservedAt = time.Now()
	if err := s.RecordAgentFeedback(ctx, id, "other-identity", in); err == nil {
		t.Fatal("other identity accepted")
	}
}

func TestLateRegularDoctorCannotReplaceFeedback(t *testing.T) {
	s, id, _, _ := configEvidenceRig(t)
	ctx := context.Background()
	now := time.Now().UTC()
	newer := agentproto.DoctorReport{At: now}
	older := agentproto.DoctorReport{At: now.Add(-time.Second)}
	if err := s.SetNodeDoctor(ctx, id, newer); err != nil {
		t.Fatal(err)
	}
	if err := s.SetNodeDoctor(ctx, id, older); err != nil {
		t.Fatal(err)
	}
	var raw string
	s.db.QueryRow(`SELECT doctor_json FROM nodes WHERE id=?`, id).Scan(&raw)
	var actual agentproto.DoctorReport
	if json.Unmarshal([]byte(raw), &actual) != nil || !actual.At.Equal(now) {
		t.Fatal("late report replaced newer Doctor", raw)
	}
}

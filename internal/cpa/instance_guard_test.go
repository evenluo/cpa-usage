package cpa

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memoryInstanceBindingStore struct {
	binding InstanceBinding
	found   bool
	saves   int
}

func (s *memoryInstanceBindingStore) LoadCPAInstanceBinding(context.Context) (InstanceBinding, bool, error) {
	return s.binding, s.found, nil
}

func (s *memoryInstanceBindingStore) SaveCPAInstanceBinding(_ context.Context, binding InstanceBinding) error {
	s.binding = binding
	s.found = true
	s.saves++
	return nil
}

type scriptedServerIDProber struct {
	serverID  string
	supported bool
	err       error
	calls     int
}

func (p *scriptedServerIDProber) FetchServerID(context.Context) (string, bool, error) {
	p.calls++
	return p.serverID, p.supported, p.err
}

func newTestGuard(t *testing.T, store *memoryInstanceBindingStore, prober serverIDProber) (*InstanceGuard, *time.Time) {
	t.Helper()
	guard, err := NewInstanceGuard(context.Background(), store, prober)
	if err != nil {
		t.Fatalf("NewInstanceGuard: %v", err)
	}
	now := time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)
	guard.now = func() time.Time { return now }
	return guard, &now
}

func TestInstanceGuardBindsFirstObservedServerID(t *testing.T) {
	store := &memoryInstanceBindingStore{}
	guard, _ := newTestGuard(t, store, nil)

	if err := guard.AdmitResponse(context.Background(), " instance-a "); err != nil {
		t.Fatalf("first admission: %v", err)
	}
	if store.binding.ServerID != "instance-a" || store.saves != 1 {
		t.Fatalf("binding not persisted: %#v saves=%d", store.binding, store.saves)
	}
	if err := guard.AdmitResponse(context.Background(), "instance-a"); err != nil {
		t.Fatalf("matching admission: %v", err)
	}
	if status := guard.Status(); status.State != InstanceStateVerified || status.LastVerifiedAt.IsZero() || store.saves != 1 {
		t.Fatalf("unexpected status %#v saves=%d", status, store.saves)
	}
}

func TestInstanceGuardIgnoresResponsesWithoutIdentity(t *testing.T) {
	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "instance-a"}, found: true}
	guard, _ := newTestGuard(t, store, nil)

	if err := guard.AdmitResponse(context.Background(), ""); err != nil {
		t.Fatalf("missing header is not evidence: %v", err)
	}
	if guard.Status().State != InstanceStatePending {
		t.Fatalf("missing header must not change the verdict: %#v", guard.Status())
	}
}

func TestInstanceGuardLatchesMismatchUntilConfirmed(t *testing.T) {
	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "instance-a"}, found: true}
	guard, _ := newTestGuard(t, store, nil)

	if err := guard.AdmitResponse(context.Background(), "instance-b"); !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("expected mismatch, got %v", err)
	}
	// Even the bound instance answering again stays blocked: alternating
	// instances behind one address must not interleave into one database.
	if err := guard.AdmitResponse(context.Background(), "instance-a"); !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("mismatch must latch, got %v", err)
	}
	if err := guard.AdmitResponse(context.Background(), ""); !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("latched mismatch must block responses without identity too, got %v", err)
	}
	status := guard.Status()
	if status.State != InstanceStateMismatch || status.ObservedServerID != "instance-b" || status.MismatchAt.IsZero() {
		t.Fatalf("unexpected mismatch status %#v", status)
	}

	if _, err := guard.ConfirmBinding(context.Background(), "instance-c"); !errors.Is(err, ErrInstanceBindingConflict) {
		t.Fatalf("unknown server id must conflict, got %v", err)
	}

	status, err := guard.ConfirmBinding(context.Background(), "instance-b")
	if err != nil {
		t.Fatalf("rebind: %v", err)
	}
	if status.BoundServerID != "instance-b" || store.binding.ServerID != "instance-b" || status.State != InstanceStatePending {
		t.Fatalf("rebind not applied: %#v store=%#v", status, store.binding)
	}
	if err := guard.AdmitResponse(context.Background(), "instance-b"); err != nil {
		t.Fatalf("new binding should admit: %v", err)
	}
}

func TestInstanceGuardKeepBindingResumesWhenBoundInstanceAnswers(t *testing.T) {
	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "instance-a"}, found: true}
	guard, _ := newTestGuard(t, store, nil)
	_ = guard.AdmitResponse(context.Background(), "instance-b")

	if _, err := guard.ConfirmBinding(context.Background(), "instance-a"); err != nil {
		t.Fatalf("keep binding: %v", err)
	}
	if store.saves != 0 {
		t.Fatalf("keeping the binding must not rewrite it")
	}
	if err := guard.AdmitResponse(context.Background(), "instance-a"); err != nil {
		t.Fatalf("bound instance should admit after keep: %v", err)
	}
}

func TestInstanceGuardVerifyBeforeIngestProbesEveryPull(t *testing.T) {
	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "instance-a"}, found: true}
	prober := &scriptedServerIDProber{serverID: "instance-a", supported: true}
	guard, _ := newTestGuard(t, store, prober)

	for range 3 {
		if err := guard.VerifyBeforeIngest(context.Background()); err != nil {
			t.Fatalf("verify: %v", err)
		}
	}
	if prober.calls != 3 {
		t.Fatalf("a destructive pull must be preceded by a fresh probe, got %d probes", prober.calls)
	}
	prober.serverID = "instance-b"
	if err := guard.VerifyBeforeIngest(context.Background()); !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("expected mismatch, got %v", err)
	}
	if err := guard.VerifyBeforeIngest(context.Background()); !errors.Is(err, ErrInstanceMismatch) || prober.calls != 4 {
		t.Fatalf("latched mismatch should block without probing, err=%v calls=%d", err, prober.calls)
	}
}

func TestInstanceGuardVerifyBeforeIngestDoesNotBlockWithoutEvidence(t *testing.T) {
	store := &memoryInstanceBindingStore{}
	prober := &scriptedServerIDProber{err: errors.New("connection refused")}
	guard, _ := newTestGuard(t, store, prober)

	if err := guard.VerifyBeforeIngest(context.Background()); err != nil {
		t.Fatalf("probe failure must not block ingestion: %v", err)
	}
	if guard.Status().LastProbeError == "" {
		t.Fatal("probe failure should be visible in status")
	}

	prober.err = nil
	prober.supported = false
	if err := guard.VerifyBeforeIngest(context.Background()); err != nil {
		t.Fatalf("an unbound database must accept an older CPA: %v", err)
	}
	if status := guard.Status(); status.State != InstanceStateUnsupported || status.LastProbeError != "" {
		t.Fatalf("unexpected status for older CPA: %#v", status)
	}
}

func TestInstanceGuardLatchesWhenCPAWithoutIdentityAnswersAfterBinding(t *testing.T) {
	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "instance-a"}, found: true}
	prober := &scriptedServerIDProber{supported: false}
	guard, _ := newTestGuard(t, store, prober)

	if err := guard.VerifyBeforeIngest(context.Background()); !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("a bound database must not accept an unverifiable CPA, got %v", err)
	}
	status := guard.Status()
	if status.State != InstanceStateMismatch || status.ObservedServerID != "" {
		t.Fatalf("unexpected status %#v", status)
	}
	if _, err := guard.ConfirmBinding(context.Background(), ""); err == nil {
		t.Fatal("an empty server id cannot become the binding")
	}
	if _, err := guard.ConfirmBinding(context.Background(), "instance-a"); err != nil {
		t.Fatalf("keeping the binding must be possible: %v", err)
	}
}

func TestInstanceGuardConfirmBindingRequiresLatchedMismatch(t *testing.T) {
	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "instance-a"}, found: true}
	guard, _ := newTestGuard(t, store, nil)
	if _, err := guard.ConfirmBinding(context.Background(), "instance-a"); !errors.Is(err, ErrInstanceBindingConflict) {
		t.Fatalf("confirm without a mismatch must conflict, got %v", err)
	}
}

type blockingServerIDProber struct {
	started chan struct{}
	release chan struct{}
}

func (p *blockingServerIDProber) FetchServerID(context.Context) (string, bool, error) {
	close(p.started)
	<-p.release
	return "", false, errors.New("probe timed out")
}

func TestInstanceGuardVerifyBeforeIngestHonoursMismatchLatchedDuringProbe(t *testing.T) {
	store := &memoryInstanceBindingStore{binding: InstanceBinding{ServerID: "instance-a"}, found: true}
	prober := &blockingServerIDProber{started: make(chan struct{}), release: make(chan struct{})}
	guard, _ := newTestGuard(t, store, prober)

	result := make(chan error, 1)
	go func() { result <- guard.VerifyBeforeIngest(context.Background()) }()
	<-prober.started
	_ = guard.AdmitResponse(context.Background(), "instance-b")
	close(prober.release)
	if err := <-result; !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("a mismatch latched during the probe must block the pull, got %v", err)
	}
}

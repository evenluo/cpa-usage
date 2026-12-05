package cpa

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// ServerIDHeader is set by CPA >= v8.1.0 on every authenticated management
// response and names the instance that produced it.
const ServerIDHeader = "X-CPA-SERVER-ID"

// ErrInstanceMismatch means CPA answered with a server ID other than the one
// this database is bound to. Data from it must not be stored until an operator
// resolves the binding.
var ErrInstanceMismatch = errors.New("cpa instance mismatch")

// ErrInstanceBindingConflict means a binding request named neither the bound
// nor the currently observed server ID, usually a stale page.
var ErrInstanceBindingConflict = errors.New("cpa instance binding request does not match the bound or observed server id")

// InstanceState is the guard's current verdict about the connected CPA.
type InstanceState string

const (
	// InstanceStatePending: no identity evidence since this process started.
	InstanceStatePending InstanceState = "pending"
	// InstanceStateVerified: the latest identity matched the binding.
	InstanceStateVerified InstanceState = "verified"
	// InstanceStateUnsupported: CPA has no server identity (< v8.1.0); nothing is enforced.
	InstanceStateUnsupported InstanceState = "unsupported"
	// InstanceStateMismatch: a different instance answered, or a CPA without
	// server identity answered after a binding exists; ingestion and CPA
	// requests stay blocked until an operator chooses a binding.
	InstanceStateMismatch InstanceState = "mismatch"
)

// InstanceBinding is the persisted CPA identity this database belongs to.
type InstanceBinding struct {
	ServerID string
	BoundAt  time.Time
}

// InstanceBindingStore persists the single binding next to the usage data it protects.
type InstanceBindingStore interface {
	LoadCPAInstanceBinding(ctx context.Context) (InstanceBinding, bool, error)
	SaveCPAInstanceBinding(ctx context.Context, binding InstanceBinding) error
}

// InstanceStatus is a point-in-time view of the guard for the operations page.
type InstanceStatus struct {
	State            InstanceState
	BoundServerID    string
	BoundAt          time.Time
	ObservedServerID string
	LastVerifiedAt   time.Time
	MismatchAt       time.Time
	LastProbeError   string
}

type serverIDProber interface {
	FetchServerID(ctx context.Context) (string, bool, error)
}

// InstanceGuard binds this database to the first CPA server ID it sees and
// refuses data from any other instance. Absence of evidence (older CPA,
// unreachable probe) never blocks; only a positive mismatch does, and it
// latches until an operator confirms which instance to keep.
type InstanceGuard struct {
	store  InstanceBindingStore
	prober serverIDProber
	now    func() time.Time

	mu             sync.Mutex
	binding        InstanceBinding
	state          InstanceState
	observed       string
	lastVerifiedAt time.Time
	mismatchAt     time.Time
	lastProbeError string
}

// NewInstanceGuard loads the persisted binding. prober may be nil when only
// response-header admission is wanted.
func NewInstanceGuard(ctx context.Context, store InstanceBindingStore, prober serverIDProber) (*InstanceGuard, error) {
	if store == nil {
		return nil, fmt.Errorf("cpa instance binding store is nil")
	}
	guard := &InstanceGuard{store: store, prober: prober, now: time.Now, state: InstanceStatePending}
	binding, found, err := store.LoadCPAInstanceBinding(ctx)
	if err != nil {
		return nil, fmt.Errorf("load cpa instance binding: %w", err)
	}
	if found {
		guard.binding = binding
	}
	return guard, nil
}

// AdmitResponse checks the server ID header of one successful CPA response.
// An empty header (CPA < v8.1.0, or a non-management route such as /v1/models)
// carries no evidence and is admitted.
func (g *InstanceGuard) AdmitResponse(ctx context.Context, serverID string) error {
	serverID = strings.TrimSpace(serverID)
	if g == nil || serverID == "" {
		return g.Blocked()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.admitLocked(ctx, serverID)
}

// Blocked returns ErrInstanceMismatch while a mismatch is latched; callers
// check it before sending any request to CPA.
func (g *InstanceGuard) Blocked() error {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.state == InstanceStateMismatch {
		return g.mismatchErrorLocked()
	}
	return nil
}

func (g *InstanceGuard) admitLocked(ctx context.Context, serverID string) error {
	now := g.now().UTC()
	if g.state == InstanceStateMismatch {
		if serverID != g.binding.ServerID {
			g.observed = serverID
		}
		return g.mismatchErrorLocked()
	}
	if g.binding.ServerID == "" {
		binding := InstanceBinding{ServerID: serverID, BoundAt: now}
		if err := g.store.SaveCPAInstanceBinding(ctx, binding); err != nil {
			return fmt.Errorf("bind cpa instance %s: %w", serverID, err)
		}
		g.binding = binding
	}
	if serverID != g.binding.ServerID {
		return g.latchMismatchLocked(serverID)
	}
	g.state = InstanceStateVerified
	g.observed = serverID
	g.lastVerifiedAt = now
	return nil
}

func (g *InstanceGuard) mismatchErrorLocked() error {
	observed := g.observed
	if observed == "" {
		observed = "a CPA without server identity"
	}
	return fmt.Errorf("%w: bound to %s, observed %s", ErrInstanceMismatch, g.binding.ServerID, observed)
}

func (g *InstanceGuard) latchMismatchLocked(observed string) error {
	if g.state != InstanceStateMismatch {
		g.mismatchAt = g.now().UTC()
		slog.Error("cpa instance mismatch: usage ingestion and CPA requests paused until an operator confirms the binding",
			"bound_server_id", g.binding.ServerID, "observed_server_id", observed)
	}
	g.state = InstanceStateMismatch
	g.observed = observed
	return g.mismatchErrorLocked()
}

// VerifyBeforeIngest re-reads the server ID before every pull from the Redis
// data stream, which carries no identity itself; a pull is destructive, so a
// stale verdict could move another instance's records into the local inbox.
// It returns ErrInstanceMismatch while a mismatch is latched. A failed probe is
// recorded but does not block: it is not evidence of a different instance.
func (g *InstanceGuard) VerifyBeforeIngest(ctx context.Context) error {
	if g == nil {
		return nil
	}
	if err := g.Blocked(); err != nil || g.prober == nil {
		return err
	}

	serverID, supported, err := g.prober.FetchServerID(ctx)

	g.mu.Lock()
	defer g.mu.Unlock()
	if g.state == InstanceStateMismatch {
		// A concurrent response latched a mismatch while the probe was in flight.
		return g.mismatchErrorLocked()
	}
	if err != nil {
		g.lastProbeError = err.Error()
		return nil
	}
	g.lastProbeError = ""
	if !supported {
		if g.binding.ServerID != "" {
			// The bound instance had an identity; a CPA without one answering
			// now cannot be shown to be the same deployment.
			return g.latchMismatchLocked("")
		}
		g.state = InstanceStateUnsupported
		return nil
	}
	return g.admitLocked(ctx, serverID)
}

// ConfirmBinding resolves a latched mismatch. serverID must be either the
// observed instance (rebind this database to it) or the currently bound one
// (keep the binding and resume once that instance answers again).
func (g *InstanceGuard) ConfirmBinding(ctx context.Context, serverID string) (InstanceStatus, error) {
	serverID = strings.TrimSpace(serverID)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.state != InstanceStateMismatch || serverID == "" || (serverID != g.binding.ServerID && serverID != g.observed) {
		return g.statusLocked(), ErrInstanceBindingConflict
	}
	if serverID != g.binding.ServerID {
		binding := InstanceBinding{ServerID: serverID, BoundAt: g.now().UTC()}
		if err := g.store.SaveCPAInstanceBinding(ctx, binding); err != nil {
			return g.statusLocked(), fmt.Errorf("rebind cpa instance %s: %w", serverID, err)
		}
		g.binding = binding
	}
	g.state = InstanceStatePending
	g.observed = ""
	g.mismatchAt = time.Time{}
	return g.statusLocked(), nil
}

// Status returns the current verdict and binding.
func (g *InstanceGuard) Status() InstanceStatus {
	if g == nil {
		return InstanceStatus{State: InstanceStatePending}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.statusLocked()
}

func (g *InstanceGuard) statusLocked() InstanceStatus {
	return InstanceStatus{
		State:            g.state,
		BoundServerID:    g.binding.ServerID,
		BoundAt:          g.binding.BoundAt,
		ObservedServerID: g.observed,
		LastVerifiedAt:   g.lastVerifiedAt,
		MismatchAt:       g.mismatchAt,
		LastProbeError:   g.lastProbeError,
	}
}

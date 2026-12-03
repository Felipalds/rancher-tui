package views

import (
	"context"
	"sync"
)

// opManager coordinates the long-running background operations (deploy / delete)
// that act on a single cluster's OpenTofu state, so two of them never run at
// once and an in-flight deploy can be cancelled before a delete tears the same
// state down underneath it.
type opManager struct {
	mu  sync.Mutex
	ops map[string]*clusterOp
}

type clusterOp struct {
	isDeploy bool
	cancel   context.CancelFunc
	done     chan struct{}
}

// deployMgr is the process-wide coordinator used by deployCluster/destroyCluster.
var deployMgr = newOpManager()

func newOpManager() *opManager {
	return &opManager{ops: map[string]*clusterOp{}}
}

// begin registers an operation for a cluster and returns a cancellable context
// plus a release func to call when it finishes. ok is false when an operation is
// already running for that cluster (the caller must not proceed).
func (m *opManager) begin(name string, isDeploy bool) (ctx context.Context, release func(), ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.ops[name]; exists {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	op := &clusterOp{isDeploy: isDeploy, cancel: cancel, done: make(chan struct{})}
	m.ops[name] = op
	release = func() {
		m.mu.Lock()
		delete(m.ops, name)
		m.mu.Unlock()
		close(op.done)
	}
	return ctx, release, true
}

// cancelDeploy cancels an in-flight *deploy* for name (if any) and blocks until
// it has fully stopped, so a subsequent delete won't race it on the tofu state.
// No-op if there is no deploy running (e.g. only a delete, or nothing).
func (m *opManager) cancelDeploy(name string) {
	m.mu.Lock()
	op := m.ops[name]
	m.mu.Unlock()
	if op == nil || !op.isDeploy {
		return
	}
	op.cancel()
	<-op.done
}

// requestAbort cancels an in-flight deploy for name without waiting, for the
// interactive "abort" action. Returns false when no deploy is running.
func (m *opManager) requestAbort(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	op := m.ops[name]
	if op == nil || !op.isDeploy {
		return false
	}
	op.cancel()
	return true
}

// isBusy reports whether any operation is currently running for the cluster.
func (m *opManager) isBusy(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.ops[name]
	return ok
}

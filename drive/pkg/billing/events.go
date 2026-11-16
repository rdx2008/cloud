package billing

import (
	"context"
	"sync"
)

// PlanHook is called after a user's paid plan was activated or ended. Other parts of the platform
// (for example the mailbox provisioning) subscribe to these.
type PlanHook func(ctx context.Context, userID, planID int)

var (
	hooksMu        sync.RWMutex
	activatedHooks []PlanHook
	expiredHooks   []PlanHook
)

// OnActivated registers a hook called after a paid order activates (or renews) a user's plan.
func OnActivated(fn PlanHook) {
	hooksMu.Lock()
	defer hooksMu.Unlock()
	activatedHooks = append(activatedHooks, fn)
}

// OnExpired registers a hook called after a user was moved off a paid plan.
func OnExpired(fn PlanHook) {
	hooksMu.Lock()
	defer hooksMu.Unlock()
	expiredHooks = append(expiredHooks, fn)
}

func fireHooks(hooks *[]PlanHook, ctx context.Context, userID, planID int) {
	hooksMu.RLock()
	list := append([]PlanHook(nil), *hooks...)
	hooksMu.RUnlock()
	for _, fn := range list {
		fn(ctx, userID, planID)
	}
}

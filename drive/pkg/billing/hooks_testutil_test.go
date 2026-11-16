package billing

func resetHooks() {
	hooksMu.Lock()
	defer hooksMu.Unlock()
	activatedHooks, expiredHooks = nil, nil
}

//go:build !windows

package main

import "sync"

// Non-Windows fallback (development/tests only): in-memory store.
// The shipped helper is Windows-only and uses Credential Manager.
var (
	credMu    sync.Mutex
	credStore = map[string]string{}
)

func credSet(loc *localizer, profileID, username, password string) error {
	credMu.Lock()
	defer credMu.Unlock()
	credStore[profileID] = password
	return nil
}

func credGet(loc *localizer, profileID string) (string, bool, error) {
	credMu.Lock()
	defer credMu.Unlock()
	pw, ok := credStore[profileID]
	return pw, ok, nil
}

func credDelete(loc *localizer, profileID string) error {
	credMu.Lock()
	defer credMu.Unlock()
	delete(credStore, profileID)
	return nil
}

func credPurgeAll(loc *localizer) (int, error) {
	credMu.Lock()
	defer credMu.Unlock()
	n := len(credStore)
	credStore = map[string]string{}
	return n, nil
}

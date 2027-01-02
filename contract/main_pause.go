//go:build !nopause

package main

import "magi_token/sdk"

// Part of the pause switch, which the nopause build leaves out (nopause.go). The
// four *_pause.go files sit where these functions always were in file order, so
// the default build stays byte for byte what it was.

// =========================
// Pausable Functions
// =========================

// isPaused returns true if the contract is paused.
func isPaused() bool {
	p := sdk.StateGetObject("paused")
	if p == nil {
		return false
	}
	return *p == "1"
}

// assertNotPaused aborts execution if contract is paused.
func assertNotPaused() {
	if isPaused() {
		sdk.Abort("Contract is paused")
	}
}

// assertOwnerChangeable has something to say only in the migration build.
func assertOwnerChangeable() {}

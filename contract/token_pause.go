//go:build !nopause

package main

import "magi_token/sdk"

// Part of the pause switch, which the nopause build leaves out (nopause.go). The
// four *_pause.go files sit where these functions always were in file order, so
// the default build stays byte for byte what it was.

// Pause pauses all token transfers. Only owner can pause.
//
//go:wasmexport pause
func Pause(_ *string) *string {
	assertInit()
	owner, isOwner := getOwner()
	if !isOwner {
		sdk.Abort("Not owner")
	}
	if isPaused() {
		sdk.Abort("Already paused")
	}
	sdk.StateSetObject("paused", "1")
	emitPaused(owner)
	return jsonResponse(SuccessResponse{Success: true})
}

// Unpause unpauses all token transfers. Only owner can unpause.
//
//go:wasmexport unpause
func Unpause(_ *string) *string {
	assertInit()
	owner, isOwner := getOwner()
	if !isOwner {
		sdk.Abort("Not owner")
	}
	if !isPaused() {
		sdk.Abort("Not paused")
	}
	sdk.StateSetObject("paused", "0")
	emitUnpaused(owner)
	return jsonResponse(SuccessResponse{Success: true})
}

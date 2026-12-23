//go:build !nopause

package main

// Part of the pause switch, which the nopause build leaves out (nopause.go). The
// four *_pause.go files sit where these functions always were in file order, so
// the default build stays byte for byte what it was.

// IsPausedExport returns whether the contract is paused.
//
//go:wasmexport isPaused
func IsPausedExport(_ *string) *string {
	assertInit()
	return jsonResponse(PausedResponse{Paused: isPaused()})
}

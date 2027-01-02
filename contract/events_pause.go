//go:build !nopause

package main

import (
	"magi_token/sdk"

	"github.com/CosmWasm/tinyjson/jwriter"
)

// Part of the pause switch, which the nopause build leaves out (nopause.go). The
// four *_pause.go files sit where these functions always were in file order, so
// the default build stays byte for byte what it was.

// ======================
// Pause Events
// ======================

func emitPaused(by string) {
	event := PausedEvent{
		Type:       "paused",
		Attributes: PausedAttributes{By: by},
	}
	w := jwriter.Writer{}
	event.MarshalTinyJSON(&w)
	sdk.Log(string(w.Buffer.BuildBytes()))
}

func emitUnpaused(by string) {
	event := UnpausedEvent{
		Type:       "unpaused",
		Attributes: UnpausedAttributes{By: by},
	}
	w := jwriter.Writer{}
	event.MarshalTinyJSON(&w)
	sdk.Log(string(w.Buffer.BuildBytes()))
}

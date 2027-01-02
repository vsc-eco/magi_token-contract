//go:build nopause && !migration

package main

// The build for tokens that list themselves: nobody can stop its transfers, the
// owner included. It is today's token without pause, unpause and isPaused, and
// it never reads the "paused" key.

// assertNotPaused is the gate transfer, transferFrom, mint and burn go through.
// This build has nothing to check there.
func assertNotPaused() {}

// assertOwnerChangeable has something to say only in the migration build.
func assertOwnerChangeable() {}

// asRequested: nobody but the owner starts a reward of a token that did not come from
// Hive Engine.
func asRequested(_, _, _ string) bool { return false }

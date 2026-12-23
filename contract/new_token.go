//go:build !migration

package main

import (
	"magi_token/sdk"
	"magi_token/tokencore"
	"math/big"

	"github.com/CosmWasm/tinyjson/jlexer"
)

// How a token starts in every build but the migration build, which has
// init_migration in its place (migration.go).

// Init initializes the token contract.
// Can only be called once by the contract owner (deployment account).
// Payload: {"name": "Token Name", "symbol": "TKN", "decimals": 3, "maxSupply": "1000000000"}
//
//go:wasmexport init
func Init(payload *string) *string {
	if isInit() {
		sdk.Abort("Already initialized")
	}

	// Only contract owner can initialize
	owner := sdk.GetEnvKey("contract.owner")
	caller := sdk.ActiveCaller()
	// TOKEN-01: nil-check both owner and caller before any dereference.
	if msg, ok := tokencore.CheckInitAuth(owner, caller); !ok {
		sdk.Abort(msg)
	}

	// Parse payload
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}
	var p InitPayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	// Validate payload
	if p.Name == "" {
		sdk.Abort("Name required")
	}
	if len(p.Name) > maxNameLen {
		sdk.Abort("Name exceeds maximum length")
	}
	if p.Symbol == "" {
		sdk.Abort("Symbol required")
	}
	if len(p.Symbol) > maxSymbolLen {
		sdk.Abort("Symbol exceeds maximum length")
	}
	if p.MaxSupply == nil || p.MaxSupply.Sign() == 0 {
		sdk.Abort("MaxSupply must be greater than 0")
	}
	if p.Decimals > 18 {
		sdk.Abort("decimals must be <= 18")
	}

	// Store token properties
	sdk.StateSetObject("token_name", p.Name)
	sdk.StateSetObject("token_symbol", p.Symbol)
	sdk.StateSetObject("token_decimals", tokencore.EncodeDecimals(p.Decimals))
	sdk.StateSetObject("token_max_supply", string(bigIntToBytes(p.MaxSupply)))

	// Initialize contract state
	sdk.StateSetObject("isInit", "1")
	sdk.StateSetObject("supply", string(bigIntToBytes(new(big.Int))))
	sdk.StateSetObject("owner", *owner)

	emitInit(*owner, p.Name, p.Symbol, int(p.Decimals), p.MaxSupply)
	return jsonResponse(SuccessResponse{Success: true})
}

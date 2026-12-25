package main

import (
	"magi_token/sdk"
	"strconv"

	"github.com/CosmWasm/tinyjson/jlexer"
)

// ===================================
// Read-Only Queries
// ===================================

// BalanceOf returns the token balance of an address.
// Payload: {"account": "hive:user"}
//
//go:wasmexport balanceOf
func BalanceOf(payload *string) *string {
	assertInit()
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p BalancePayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.Account == "" {
		sdk.Abort("Account required")
	}

	bal := getBalanceInternal(p.Account)
	return jsonResponse(BalanceResponse{Balance: bal})
}

// TotalSupply returns the current total supply.
//
//go:wasmexport totalSupply
func TotalSupply(_ *string) *string {
	assertInit()
	supply := getSupply()
	return jsonResponse(SupplyResponse{TotalSupply: supply})
}

// GetOwnerExport returns the current contract owner.
//
//go:wasmexport getOwner
func GetOwnerExport(_ *string) *string {
	assertInit()
	owner, _ := getOwner()
	return jsonResponse(OwnerResponse{Owner: owner})
}

// Allowance returns the allowance for a spender on owner's tokens.
// Payload: {"owner": "hive:owner", "spender": "hive:spender"}
//
//go:wasmexport allowance
func Allowance(payload *string) *string {
	assertInit()
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p AllowanceQueryPayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.Owner == "" {
		sdk.Abort("Owner required")
	}
	if p.Spender == "" {
		sdk.Abort("Spender required")
	}

	alw := getAllowanceInternal(p.Owner, p.Spender)
	return jsonResponse(AllowanceResponse{Allowance: alw})
}

// GetInfo returns token metadata.
//
//go:wasmexport getInfo
func GetInfo(_ *string) *string {
	assertInit()
	return jsonResponse(InfoResponse{
		Name:      getTokenName(),
		Symbol:    getTokenSymbol(),
		Decimals:  strconv.Itoa(int(getTokenDecimals())),
		MaxSupply: getMaxSupply(),
	})
}

package main

import (
	"magi_token/sdk"
	"math/big"

	"github.com/CosmWasm/tinyjson/jlexer"
)

// ===================================
// MAGI Token - Exported WASM Functions
// ===================================

// ===================================
// Token Supply Actions
// ===================================

// Mint creates new tokens and assigns them to the owner.
// Payload: {"amount": "1000"}
// Only the owner can mint tokens.
//
//go:wasmexport mint
func Mint(payload *string) *string {
	assertInit()
	assertNotPaused()
	owner, isOwner := getOwner()
	if !isOwner {
		sdk.Abort("Must be owner to mint")
	}
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p MintPayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.Amount == nil || p.Amount.Sign() == 0 {
		sdk.Abort("Amount must be greater than 0")
	}
	supply := getSupply()
	newSupply := safeAdd(supply, p.Amount)
	if newSupply.Cmp(getMaxSupply()) > 0 {
		sdk.Abort("Exceeded max supply")
	}
	setSupply(newSupply)
	incBalance(owner, p.Amount)
	emitTransfer("", owner, p.Amount) // ERC-20: mint is transfer from zero address
	return jsonResponse(SuccessResponse{Success: true})
}

// Burn destroys tokens from the caller's balance.
// Payload: {"amount": "500"}
//
//go:wasmexport burn
func Burn(payload *string) *string {
	assertInit()
	assertNotPaused()
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p BurnPayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.Amount == nil || p.Amount.Sign() == 0 {
		sdk.Abort("Amount must be greater than 0")
	}
	caller := sdk.RequireActiveCaller()
	decBalance(caller, p.Amount)
	supply := getSupply()
	newSupply := safeSub(supply, p.Amount)
	setSupply(newSupply)
	emitTransfer(caller, "", p.Amount) // ERC-20: burn is transfer to zero address
	return jsonResponse(SuccessResponse{Success: true})
}

// ===================================
// Token Transfer Actions
// ===================================

// Transfer moves tokens from caller to recipient.
// Payload: {"to": "hive:recipient", "amount": "100"}
//
//go:wasmexport transfer
func Transfer(payload *string) *string {
	assertInit()
	assertNotPaused()
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p TransferPayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.To == "" {
		sdk.Abort("Recipient required")
	}
	validateAddress(p.To)
	if p.Amount == nil || p.Amount.Sign() == 0 {
		sdk.Abort("Amount must be greater than 0")
	}

	caller := sdk.RequireActiveCaller()
	from := caller

	if from == p.To {
		sdk.Abort("Cannot transfer to self")
	}

	decBalance(from, p.Amount)
	incBalance(p.To, p.Amount)
	emitTransfer(from, p.To, p.Amount)
	return jsonResponse(SuccessResponse{Success: true})
}

// TransferFrom moves tokens from one address to another using allowance.
// Payload: {"from": "hive:owner", "to": "hive:recipient", "amount": "100"}
// Caller must have sufficient allowance from 'from' address.
//
//go:wasmexport transferFrom
func TransferFrom(payload *string) *string {
	assertInit()
	assertNotPaused()
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p TransferFromPayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.From == "" {
		sdk.Abort("From address required")
	}
	validateAddress(p.From)
	if p.To == "" {
		sdk.Abort("To address required")
	}
	validateAddress(p.To)
	if p.Amount == nil || p.Amount.Sign() == 0 {
		sdk.Abort("Amount must be greater than 0")
	}

	caller := sdk.RequireActiveCaller()
	spender := caller

	if p.From == p.To {
		sdk.Abort("Cannot transfer to same address")
	}

	// Check and deduct allowance
	allowance := getAllowanceInternal(p.From, spender)
	if allowance.Cmp(p.Amount) < 0 {
		sdk.Abort("Insufficient allowance")
	}
	newAllowance := safeSub(allowance, p.Amount)
	setAllowanceInternal(p.From, spender, newAllowance)
	emitApproval(p.From, spender, newAllowance)

	// Transfer tokens
	decBalance(p.From, p.Amount)
	incBalance(p.To, p.Amount)
	emitTransfer(p.From, p.To, p.Amount)
	return jsonResponse(SuccessResponse{Success: true})
}

// ===================================
// Allowance Actions
// ===================================

// Approve sets the allowance for a spender to spend caller's tokens.
// Payload: {"spender": "hive:spender", "amount": "100"}
//
//go:wasmexport approve
func Approve(payload *string) *string {
	assertInit()
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p ApprovePayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.Spender == "" {
		sdk.Abort("Spender required")
	}
	validateAddress(p.Spender)

	caller := sdk.RequireActiveCaller()
	owner := caller

	if owner == p.Spender {
		sdk.Abort("Cannot approve self")
	}

	if p.Amount == nil {
		p.Amount = new(big.Int)
	}

	setAllowanceInternal(owner, p.Spender, p.Amount)
	emitApproval(owner, p.Spender, p.Amount)
	return jsonResponse(SuccessResponse{Success: true})
}

// IncreaseAllowance atomically increases the allowance for a spender.
// This is to prevent race conditions.
// Payload: {"spender": "hive:spender", "amount": "100"}
//
//go:wasmexport increaseAllowance
func IncreaseAllowance(payload *string) *string {
	assertInit()
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p AllowancePayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.Spender == "" {
		sdk.Abort("Spender required")
	}
	validateAddress(p.Spender)

	caller := sdk.RequireActiveCaller()
	owner := caller

	if owner == p.Spender {
		sdk.Abort("Cannot approve self")
	}

	if p.Amount == nil {
		p.Amount = new(big.Int)
	}

	currentAllowance := getAllowanceInternal(owner, p.Spender)
	newAllowance := safeAdd(currentAllowance, p.Amount)
	setAllowanceInternal(owner, p.Spender, newAllowance)
	emitApproval(owner, p.Spender, newAllowance)
	return jsonResponse(SuccessResponse{Success: true})
}

// DecreaseAllowance atomically decreases the allowance for a spender.
// This is to prevent race conditions.
// Payload: {"spender": "hive:spender", "amount": "100"}
//
//go:wasmexport decreaseAllowance
func DecreaseAllowance(payload *string) *string {
	assertInit()
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p AllowancePayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.Spender == "" {
		sdk.Abort("Spender required")
	}
	validateAddress(p.Spender)

	caller := sdk.RequireActiveCaller()
	owner := caller

	if owner == p.Spender {
		sdk.Abort("Cannot approve self")
	}

	if p.Amount == nil {
		p.Amount = new(big.Int)
	}

	currentAllowance := getAllowanceInternal(owner, p.Spender)
	if currentAllowance.Cmp(p.Amount) < 0 {
		sdk.Abort("Decreased allowance below zero")
	}
	newAllowance := safeSub(currentAllowance, p.Amount)
	setAllowanceInternal(owner, p.Spender, newAllowance)
	emitApproval(owner, p.Spender, newAllowance)
	return jsonResponse(SuccessResponse{Success: true})
}

// ===================================
// Contract Management Actions
// ===================================

// ChangeOwner transfers contract ownership to a new address.
// Payload: {"newOwner": "hive:newowner"}
//
//go:wasmexport changeOwner
func ChangeOwner(payload *string) *string {
	assertInit()
	assertOwnerChangeable()
	previousOwner, isOwner := getOwner()
	if !isOwner {
		sdk.Abort("Not owner")
	}
	if payload == nil || *payload == "" {
		sdk.Abort("Payload required")
	}

	var p ChangeOwnerPayload
	r := jlexer.Lexer{Data: []byte(*payload)}
	p.UnmarshalTinyJSON(&r)
	if r.Error() != nil {
		sdk.Abort("Invalid payload")
	}

	if p.NewOwner == "" {
		sdk.Abort("New owner required")
	}
	validateAddress(p.NewOwner)

	sdk.StateSetObject("owner", p.NewOwner)
	emitOwnerChange(previousOwner, p.NewOwner)
	return jsonResponse(SuccessResponse{Success: true})
}

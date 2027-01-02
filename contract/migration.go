//go:build nopause && migration

package main

import (
	"encoding/hex"
	"magi_token/sdk"
	"magi_token/tokencore"
	"math/big"
	"strconv"
	"strings"
)

// HE-MIGRATE-1: the build that takes a Hive Engine token over to Magi.
//
//	deployed -> init_migration -> run -> last migrate_mint -> done -> finalize -> live
//	run or done -> cancel_migration -> dead
//
// The balances come from a published holder list. Its hash chain is fixed before
// the first batch: the HE list contract holds the head, posted by two services
// that computed it apart, and the issuer signs the same head in init_migration.
// So anyone may push the batches: a batch with other content, another order, sent
// twice, or meant for another token fails on the hash.
//
// Until live nothing moves: transfer, transferFrom, mint, burn and changeOwner
// are refused. There is no timer and no deadline; a batch that runs out of RC is
// dropped whole by the node and can be sent again. Once live this is the nopause
// build and nothing more.

// listContract is the HE list contract, fixed at build time:
//
//	-tags "nopause migration" -ldflags "-X main.listContract=vsc1..."
var listContract string

const (
	keyMigration = "mig"      // absent (a token that never migrated), or one of the states below
	keyCursor    = "mig_cur"  // {next batch number}|{holders so far}|{last account}|{hash the next batch must have}
	keyWant      = "mig_want" // {name}|{network}|{liquid total}|{holders}|{batches}|{staked total}

	migRunning = "run"
	migDone    = "done"
	migLive    = "live"
	migDead    = "dead"

	chainEnd = "0000000000000000000000000000000000000000000000000000000000000000"
)

func migrationState() string { return state(keyMigration) }

func state(key string) string {
	if v := sdk.StateGetObject(key); v != nil {
		return *v
	}
	return ""
}

func orAbort(ok bool, msg string) {
	if !ok {
		sdk.Abort(msg)
	}
}

// assertNotPaused is the gate transfer, transferFrom, mint and burn go through:
// here, that no migration is under way. A token that was started by the nopause
// build and updated to this one never migrated and passes.
func assertNotPaused() {
	m := migrationState()
	orAbort(m == "" || m == migLive, "the token is not live: its migration is not finished")
}

// assertOwnerChangeable: the issuer who claimed the name finishes the migration.
func assertOwnerChangeable() { assertNotPaused() }

// issuerOnly: the owner, with its active key, calling directly.
func issuerOnly() string {
	caller := sdk.ActiveCaller()
	owner := sdk.GetEnvKey("contract.owner")
	msg, ok := tokencore.CheckInitAuth(owner, caller)
	orAbort(ok, msg)
	orAbort(strings.HasPrefix(*caller, "hive:"), "the issuer must call this directly")
	return *caller
}

// issuerOrMover answers the issuer: the caller, or the owner when the caller is the
// mover, the account the DAO named on the HE list contract to carry out what the issuer
// asked for there.
func issuerOrMover() string {
	caller, owner := sdk.ActiveCaller(), sdk.GetEnvKey("contract.owner")
	if isMover(caller) && owner != nil && strings.HasPrefix(*owner, "hive:") {
		return *owner
	}
	return issuerOnly()
}

func onList(key string) string {
	if v := sdk.ContractStateGet(listContract, key); v != nil {
		return *v
	}
	return ""
}

func isMover(caller *string) bool {
	m := onList("mv")
	return m != "" && caller != nil && *caller == "hive:"+m
}

// asRequested: the mover starts a reward for the first time, exactly as the issuer's
// request on the HE list contract says, for a staking contract that is live there. Not
// when the token was sold since: then its new owner says what it prints.
func asRequested(stake, units, hours string) bool {
	name, _, _ := strings.Cut(state(keyWant), "|")
	owner, _ := getOwner()
	issuer, _, _ := strings.Cut(onList("r|"+name), "|")
	if !isMover(sdk.ActiveCaller()) || state(keyReward+stake) != "" || owner != "hive:"+issuer {
		return false
	}
	cfg := sdk.ContractStateGet(stake, "cfg")
	if cfg == nil {
		return false
	}
	staked, _, _ := strings.Cut(*cfg, "|")
	want := "," + name + ":" + staked + ":" + units + ":" + hours + ","
	return onList("s|"+staked) == stake && onList("f|"+staked) != "" &&
		(strings.Contains(","+onList("w|"+name)+",", want) || strings.Contains(","+onList("w|"+staked)+",", want))
}

// callList calls the HE list contract, which aborts the whole call if it refuses.
func callList(method, name string) string {
	r := sdk.ContractCall(listContract, method, name, nil)
	if r == nil {
		return ""
	}
	return *r
}

// InitMigration claims the token's name on the HE list contract and takes every
// setting from the entry there. The issuer or the mover. Payload: "{name}|{root}", the
// root both services posted.
//
//go:wasmexport init_migration
func InitMigration(payload *string) *string {
	orAbort(listContract != "", "this build names no HE list contract")
	orAbort(!isInit(), "Already initialized")
	issuer := issuerOrMover()
	orAbort(payload != nil, "Payload required")
	name, root, ok := strings.Cut(*payload, "|")
	orAbort(ok, "Payload must be name|root")

	// {network}|{symbol}|{token name}|{decimals}|{max supply}|{total}|{staked total}|{holders}|{batches}|{root}
	f := strings.Split(callList("claim", *payload), "|")
	orAbort(len(f) == 10, "unexpected answer from the HE list contract")
	orAbort(f[9] == root && len(root) == 64, "the entry has another root")
	symbol := f[1]
	orAbort(strings.ToLower(symbol) == name, "the entry is for another token")
	decimals, err := strconv.ParseUint(f[3], 10, 8)
	orAbort(err == nil && decimals <= 18, "decimals must be <= 18")
	maxSupply, total, staked := parseBigInt(f[4]), parseBigInt(f[5]), parseBigInt(f[6])
	orAbort(total.Sign() > 0 && total.Cmp(maxSupply) <= 0, "the total must be positive and within the max supply")
	liquid := safeSub(total, staked)

	sdk.StateSetObject("token_name", f[2])
	sdk.StateSetObject("token_symbol", symbol)
	sdk.StateSetObject("token_decimals", tokencore.EncodeDecimals(uint8(decimals)))
	sdk.StateSetObject("token_max_supply", string(bigIntToBytes(maxSupply)))
	sdk.StateSetObject("isInit", "1")
	setSupply(new(big.Int))
	sdk.StateSetObject("owner", issuer)
	sdk.StateSetObject(keyWant, name+"|"+f[0]+"|"+liquid.String()+"|"+f[7]+"|"+f[8]+"|"+staked.String())
	if root == chainEnd {
		// Every token is staked: no liquid holder, no batch.
		orAbort(liquid.Sign() == 0 && f[7] == "0" && f[8] == "0", "the entry has holders but no batches")
		sdk.StateSetObject(keyMigration, migDone)
	} else {
		sdk.StateSetObject(keyMigration, migRunning)
		sdk.StateSetObject(keyCursor, "0|0||"+root)
	}
	emitInit(issuer, f[2], symbol, int(decimals), maxSupply)
	sdk.Log("mig_init|" + name) // not live yet: wallets leave it out until mig_live
	return jsonResponse(SuccessResponse{Success: true})
}

// MigrateMint credits the next batch of holders. Anyone may call it, with any key,
// but not through another contract: a batch writes no line per holder (it would
// double its RC), so indexers read the holders from the transaction itself.
// Payload: "{hash of the batch after this one}|{account}:{amount},{account}:{amount},..."
//
//go:wasmexport migrate_mint
func MigrateMint(payload *string) *string {
	orAbort(migrationState() == migRunning, "no migration is running")
	caller := sdk.GetEnvKey("msg.caller")
	orAbort(caller != nil && !strings.HasPrefix(*caller, "contract:"), "send the batch directly, not through a contract")
	orAbort(payload != nil, "Payload required")
	next, batch, ok := strings.Cut(*payload, "|")
	orAbort(ok && len(next) == 64, "Payload must be next hash|batch")

	want := strings.Split(state(keyWant), "|")
	cur := strings.Split(state(keyCursor), "|")
	number, last, expect := cur[0], cur[2], cur[3]
	pre := "HEM1|" + want[1] + "|" + listContract + "|" + getTokenSymbol() + "|" + number + "|" + batch + "|" + next
	orAbort(hex.EncodeToString(sdk.Keccak256([]byte(pre))) == expect, "not the next batch: hash mismatch at batch "+number)

	holders, _ := strconv.ParseUint(cur[1], 10, 64)
	sum := new(big.Int)
	for row := range strings.SplitSeq(batch, ",") {
		account, amount, ok := strings.Cut(row, ":")
		orAbort(ok && hiveAccount(account) && account > last, "bad account or order: "+account)
		orAbort(positiveAmount(amount), "bad amount for "+account)
		// The account cannot have a balance: names only rise, and nothing else
		// writes one before the token is live.
		n := parseBigInt(amount)
		sdk.StateSetObject(balanceKey("hive:"+account), string(bigIntToBytes(n)))
		sum.Add(sum, n)
		last = account
		holders++
	}
	supply := safeAdd(getSupply(), sum)
	liquid := parseBigInt(want[2])
	orAbort(supply.Cmp(liquid) <= 0, "more than the entry's total")
	setSupply(supply)

	i, _ := strconv.ParseUint(number, 10, 64)
	done := strconv.FormatUint(i+1, 10)
	count := strconv.FormatUint(holders, 10)
	if next == chainEnd {
		orAbort(supply.Cmp(liquid) == 0 && count == want[3] && done == want[4], "the totals do not match the entry")
		sdk.StateSetObject(keyMigration, migDone)
	}
	sdk.StateSetObject(keyCursor, done+"|"+count+"|"+last+"|"+next)
	sdk.Log("mig|" + done + "|" + count)
	return nil
}

// Finalize makes the token live. The issuer or the mover, only after the last batch.
//
//go:wasmexport finalize
func Finalize(_ *string) *string {
	issuerOrMover()
	orAbort(migrationState() == migDone, "the last batch is not in")
	want := strings.Split(state(keyWant), "|")
	stakeContract := callList("finalize", want[0])
	if staked := parseBigInt(want[5]); staked.Sign() > 0 {
		orAbort(sdk.VerifyAddress("contract:"+stakeContract) == "contract", "the list names no staking contract")
		sdk.StateSetObject(balanceKey("contract:"+stakeContract), string(bigIntToBytes(staked)))
		setSupply(safeAdd(getSupply(), staked))
		emitTransfer("", "contract:"+stakeContract, staked)
	}
	sdk.StateSetObject(keyMigration, migLive)
	sdk.Log("mig_live|" + want[0])
	return jsonResponse(SuccessResponse{Success: true})
}

// CancelMigration ends an unfinished migration for good and frees the name on the
// HE list contract, so the issuer can start again with a new contract.
//
//go:wasmexport cancel_migration
func CancelMigration(_ *string) *string {
	issuerOnly()
	m := migrationState()
	orAbort(m == migRunning || m == migDone, "nothing to cancel")
	want := strings.Split(state(keyWant), "|")
	callList("cancel", want[0])
	sdk.StateSetObject(keyMigration, migDead)
	sdk.Log("mig_cancel|" + want[0])
	return jsonResponse(SuccessResponse{Success: true})
}

// hiveAccount: 3 to 16 of a-z, 0-9, '.' and '-'. Anything else would be a balance
// nobody can ever reach.
func hiveAccount(s string) bool {
	if len(s) < 3 || len(s) > 16 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}

// positiveAmount: decimal digits, no leading zero.
func positiveAmount(s string) bool {
	if s == "" || s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

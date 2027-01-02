//go:build nopause

package main

import (
	"magi_token/sdk"
	"math/big"
	"strconv"
	"strings"
)

// Rewards for stakers, as a mining pool pays them on Hive Engine: the owner says how
// many new tokens every how many hours, and the staking contract shares them out by
// stake. The token keeps the clock and the count, so a staking contract can never
// print more than the owner's schedule had printed by then, whatever its code does.

// keyReward + {staking contract id}:
// {amount}|{seconds}|{since, unix}|{printed on earlier settings}|{where it ends}|{paid out so far}
// The staking contract reads this row too, up to and including the fifth field.
//
// It ends at what the max supply left when it was set. Shared out beyond that, the last
// tokens would go to whoever collects first and not to who had earned them. To go on
// after a burn the owner sets it again.
const keyReward = "rw|"

const maxRewardHours = 720 // Hive Engine's limit for a pool's interval

// blockTime is the block's time in unix seconds.
func blockTime() int64 {
	v := sdk.GetEnvKey("block.timestamp")
	bad := func(ok bool) {
		if !ok {
			sdk.Abort("no block time")
		}
	}
	bad(v != nil && len(*v) >= 19)
	s := *v
	bad(s[4] == '-' && s[7] == '-' && s[10] == 'T' && s[13] == ':' && s[16] == ':')
	part := func(from, to int) int64 {
		n, err := strconv.ParseInt(s[from:to], 10, 64)
		bad(err == nil)
		return n
	}
	y, m, d := part(0, 4), part(5, 7), part(8, 10)
	// days since 1970, counting the year from March
	if m <= 2 {
		y, m = y-1, m+12
	}
	days := 365*y + y/4 - y/100 + y/400 + (153*(m-3)+2)/5 + d - 719469
	return days*86400 + part(11, 13)*3600 + part(14, 16)*60 + part(17, 19)
}

// printed: what the schedule has come to by now, rounded down, and where it ends at most.
func printed(row []string, now int64) *big.Int {
	seconds, _ := strconv.ParseInt(row[1], 10, 64)
	since, _ := strconv.ParseInt(row[2], 10, 64)
	n := parseBigInt(row[0])
	n.Mul(n, big.NewInt(max(now-since, 0)))
	n.Quo(n, big.NewInt(seconds))
	if n.Add(n, parseBigInt(row[3])); n.Cmp(parseBigInt(row[4])) > 0 {
		return parseBigInt(row[4])
	}
	return n
}

// SetReward says what the stakers of a staking contract earn from now on: {amount}
// new tokens every {hours}, shared by all of them. 0 ends it. What they have earned
// until now stays theirs. Only the token's owner, or see asRequested.
//
// The staking contract gets a turn in this call, to count until now. One whose code went
// bad can use it to refuse, or to burn all the RC. Hours 0 (with amount 0) ends the
// reward without that turn, so it can always be ended. Only for that: a sound one would
// go on sharing out by its copy until somebody calls sync_reward there.
// Payload: "{staking contract id}|{amount in base units}|{hours}"
//
//go:wasmexport set_reward
func SetReward(payload *string) *string {
	assertInit()
	assertNotPaused()
	if payload == nil {
		sdk.Abort("Payload required")
	}
	f := strings.Split(*payload, "|")
	if len(f) != 3 || sdk.VerifyAddress("contract:"+f[0]) != "contract" {
		sdk.Abort("Payload must be staking contract|amount|hours")
	}
	if _, isOwner := getOwner(); !isOwner && !asRequested(f[0], f[1], f[2]) {
		sdk.Abort("Must be owner to set a reward")
	}
	if f[1] != "0" && !digits(f[1]) || parseBigInt(f[1]).Cmp(getMaxSupply()) > 0 {
		sdk.Abort("The amount must be a number of base units within the max supply")
	}
	hours, err := strconv.ParseInt(f[2], 10, 64)
	alone := f[1] == "0" && f[2] == "0"
	if alone {
		hours = 1
	}
	if err != nil || hours < 1 || hours > maxRewardHours {
		sdk.Abort("The hours must be 1 to 720")
	}
	now, before, paid := blockTime(), "0", "0"
	if old := sdk.StateGetObject(keyReward + f[0]); old != nil && *old != "" {
		row := strings.Split(*old, "|")
		before, paid = printed(row, now).String(), row[5]
	}
	end := new(big.Int).Sub(getMaxSupply(), getSupply())
	end.Add(end, parseBigInt(paid))
	sdk.StateSetObject(keyReward+f[0], strings.Join([]string{f[1], strconv.FormatInt(hours*3600, 10), strconv.FormatInt(now, 10), before, end.String(), paid}, "|"))
	// The staking contract counts by a copy of the schedule. It takes the new one over in
	// this same call: counted late, a raise would go to whoever stakes just before.
	if !alone {
		self := *sdk.GetEnvKey("contract.id")
		if p := sdk.ContractStateGet(f[0], "p|"+self); p != nil {
			if pool := strings.SplitN(*p, "|", 4); len(pool) == 4 && pool[2] == "1" {
				sdk.ContractCall(f[0], "sync_reward", self, nil)
			}
		}
	}
	sdk.Log("reward|" + f[0] + "|" + f[1] + "|" + strconv.FormatInt(hours, 10))
	return jsonResponse(SuccessResponse{Success: true})
}

// PayReward prints a staker's reward. Only a staking contract that SetReward names,
// and never more than its schedule has printed by now or than the max supply leaves.
// Payload: "{address}|{amount}". Answers how much it paid.
//
//go:wasmexport pay_reward
func PayReward(payload *string) *string {
	assertInit()
	assertNotPaused()
	caller := sdk.GetEnvKey("msg.caller")
	if caller == nil || !strings.HasPrefix(*caller, "contract:") {
		sdk.Abort("Only a staking contract")
	}
	key := keyReward + strings.TrimPrefix(*caller, "contract:")
	v := sdk.StateGetObject(key)
	if v == nil || *v == "" {
		sdk.Abort("No reward is set for this contract")
	}
	if payload == nil {
		sdk.Abort("Payload required")
	}
	to, want, ok := strings.Cut(*payload, "|")
	if !ok || to == "" || !digits(want) {
		sdk.Abort("Payload must be address|amount")
	}
	validateAddress(to)

	row := strings.Split(*v, "|")
	paid, supply := parseBigInt(row[5]), getSupply()
	n := parseBigInt(want)
	for _, left := range []*big.Int{new(big.Int).Sub(printed(row, blockTime()), paid), new(big.Int).Sub(getMaxSupply(), supply)} {
		if n.Cmp(left) > 0 {
			n = left
		}
	}
	if n.Sign() <= 0 {
		none := "0"
		return &none
	}
	row[5] = paid.Add(paid, n).String()
	sdk.StateSetObject(key, strings.Join(row, "|"))
	setSupply(safeAdd(supply, n))
	incBalance(to, n)
	emitTransfer("", to, n)
	answer := n.String()
	return &answer
}

// digits: a decimal number above 0, no leading zero, at most 100 digits.
func digits(s string) bool {
	if s == "" || len(s) > 100 || s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

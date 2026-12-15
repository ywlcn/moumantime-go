package gameplay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"shiguang/pkg/storage"
	"strings"
	"unicode"
)

type RedeemReward struct {
	ID    int64 `json:"id"`
	Count int64 `json:"count"`
}
type RedeemCode struct {
	Code    string         `json:"code"`
	Begin   int64          `json:"begin"`
	End     int64          `json:"end"`
	MaxUses int64          `json:"maxUses"`
	Rewards []RedeemReward `json:"rewards"`
}
type redeemCounter struct {
	Total    int64           `json:"total"`
	Accounts map[string]bool `json:"accounts"`
}
type redeemLedger struct {
	Codes map[string]*redeemCounter `json:"codes"`
}

func redeemHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}
func validRedeemRule(rule RedeemCode) bool {
	if rule.Code == "" || len(rule.Code) > 64 || strings.TrimSpace(rule.Code) != rule.Code || strings.IndexFunc(rule.Code, unicode.IsControl) >= 0 || rule.MaxUses < 1 || rule.MaxUses > 1000000 || rule.Begin < 0 || rule.End < 0 || rule.End > 0 && rule.End <= rule.Begin || len(rule.Rewards) == 0 || len(rule.Rewards) > 20 {
		return false
	}
	for _, reward := range rule.Rewards {
		if reward.ID <= 0 || reward.Count <= 0 || reward.Count > 9007199254740991 {
			return false
		}
	}
	return true
}

// Codes come only from an explicitly supplied server-side file, never a client
// request or the public resource bundle. Empty configuration issues no gifts.
func LoadRedeemCodes(path string) (map[string]RedeemCode, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 1024*1024))
	d.DisallowUnknownFields()
	var rules []RedeemCode
	if err = d.Decode(&rules); err != nil {
		return nil, fmt.Errorf("invalid redeem configuration")
	}
	if len(rules) > 10000 {
		return nil, fmt.Errorf("redeem configuration too large")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("invalid trailing redeem configuration")
	}
	out := map[string]RedeemCode{}
	for _, rule := range rules {
		if !validRedeemRule(rule) {
			return nil, fmt.Errorf("invalid redeem rule")
		}
		hash := redeemHash(rule.Code)
		if _, ok := out[hash]; ok {
			return nil, fmt.Errorf("duplicate redeem rule")
		}
		rule.Code = ""
		out[hash] = rule
	}
	return out, nil
}

func (e *Engine) RedeemCode(shared, actor *storage.Role, code string) (*Award, error) {
	code = strings.TrimSpace(code)
	if code == "" || len(code) > 64 || strings.IndexFunc(code, unicode.IsControl) >= 0 {
		return nil, Deny("invalid redemption code")
	}
	hash := redeemHash(code)
	rule, ok := e.RedeemCodes[hash]
	if !ok || e.Sec() < rule.Begin || rule.End > 0 && e.Sec() >= rule.End {
		return nil, Deny("redemption code unavailable or expired")
	}
	ledger, err := readPrivate[redeemLedger](shared, "redeem:claims")
	if err != nil {
		return nil, err
	}
	if ledger.Codes == nil {
		ledger.Codes = map[string]*redeemCounter{}
	}
	counter := ledger.Codes[hash]
	if counter == nil {
		counter = &redeemCounter{Accounts: map[string]bool{}}
		ledger.Codes[hash] = counter
	}
	if counter.Accounts == nil {
		counter.Accounts = map[string]bool{}
	}
	if counter.Accounts[actor.Account] {
		return nil, Deny("redemption code already claimed")
	}
	if counter.Total >= rule.MaxUses {
		return nil, Deny("redemption code exhausted")
	}
	award := NewAward()
	for _, reward := range rule.Rewards {
		if err = e.Grant(actor, award, reward.ID, reward.Count); err != nil {
			return nil, err
		}
	}
	counter.Total++
	counter.Accounts[actor.Account] = true
	return award, writePrivate(shared, "redeem:claims", ledger)
}

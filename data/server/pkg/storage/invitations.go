package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
)

const inviteAccount = "\x00system/invitations"

type invitationLedger struct {
	Codes    map[string]string `json:"codes"`
	Owners   map[string]string `json:"owners"`
	Inviters map[string]string `json:"inviters"`
	Counts   map[string]int64  `json:"counts"`
}

func invitationInitial() *Role {
	return &Role{ID: 9000000000002, Account: inviteAccount, Attributes: map[string]any{}}
}

// One authoritative ledger commits the binding and counter together. It uses
// the same file/MySQL transaction guarantees as rooms, without a schema change.
func (s *Store) invitationChange(change func(*invitationLedger) error) error {
	_, err := s.Transaction(inviteAccount, invitationInitial, func(r *Role) error {
		l := invitationLedger{}
		if b := r.Data["invitations"]; len(b) != 0 {
			if err := json.Unmarshal(b, &l); err != nil {
				return err
			}
		}
		if l.Codes == nil {
			l.Codes = map[string]string{}
		}
		if l.Owners == nil {
			l.Owners = map[string]string{}
		}
		if l.Inviters == nil {
			l.Inviters = map[string]string{}
		}
		if l.Counts == nil {
			l.Counts = map[string]int64{}
		}
		if err := change(&l); err != nil {
			return err
		}
		b, err := json.Marshal(l)
		if err != nil {
			return err
		}
		if r.Data == nil {
			r.Data = map[string]json.RawMessage{}
		}
		r.Data["invitations"] = b
		return nil
	})
	return err
}

func (s *Store) PlayerInviteCode(account string) (string, error) {
	var code string
	err := s.invitationChange(func(l *invitationLedger) error {
		code = l.Codes[account]
		if code != "" {
			return nil
		}
		for {
			b := make([]byte, 16)
			if _, err := rand.Read(b); err != nil {
				return err
			}
			code = hex.EncodeToString(b)
			if l.Owners[code] == "" {
				break
			}
		}
		l.Codes[account], l.Owners[code] = code, account
		return nil
	})
	return code, err
}

// Local compatibility: an account may bind one other account once, regardless
// of role age. Invalid/self links do not block login or award invitation credit.
// A previously accepted code stays authoritative across retries and restarts.
func (s *Store) AcceptInvitation(account, code string) error {
	if len(code) != 32 {
		return nil
	}
	return s.invitationChange(func(l *invitationLedger) error {
		owner := l.Owners[code]
		if owner == "" || owner == account || l.Inviters[account] != "" {
			return nil
		}
		l.Inviters[account] = owner
		l.Counts[owner]++
		return nil
	})
}

// Read outside a role transaction (file storage has a single writer lock).
func (s *Store) InvitationCount(account string) (int64, error) {
	r, err := s.LoadOrCreate(inviteAccount, invitationInitial)
	if err != nil {
		return 0, err
	}
	l := invitationLedger{}
	if b := r.Data["invitations"]; len(b) != 0 {
		if err = json.Unmarshal(b, &l); err != nil {
			return 0, err
		}
	}
	return l.Counts[account], nil
}

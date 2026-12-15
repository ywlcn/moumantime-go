package gameplay

import (
	"golang.org/x/crypto/bcrypt"
	"shiguang/pkg/storage"
)

func validInventPassword(password string) bool {
	if len(password) != 6 {
		return false
	}
	for _, c := range password {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func (e *Engine) InventPassword(r *storage.Role, op, password, newPassword string, remember bool) error {
	if err := e.inventAvailable(r); err != nil {
		return err
	}
	p, err := e.inventProgress(r)
	if err != nil {
		return err
	}
	switch op {
	case "setPassword":
		if p.PasswordHash != "" || !validInventPassword(password) {
			return Deny("invention secondary password cannot be set")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		p.PasswordHash = string(hash)
		p.Verified = true
		p.Remember = false
		p.ForceResetMS = 0
	case "verifyPassword", "changePassword":
		if p.PasswordHash == "" || !validInventPassword(password) || bcrypt.CompareHashAndPassword([]byte(p.PasswordHash), []byte(password)) != nil {
			return Deny("invention secondary password mismatch")
		}
		if op == "changePassword" {
			if !validInventPassword(newPassword) {
				return Deny("secondary password must be six digits")
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			p.PasswordHash = string(hash)
			p.Remember = false
			p.ForceResetMS = 0
		} else {
			p.Remember = remember
		}
		p.Verified = true
	case "startForceReset":
		if p.PasswordHash == "" {
			return Deny("secondary password not set")
		}
		if p.ForceResetMS == 0 {
			seconds := e.Config.Constants.N("INVENT_SECOND_PWD_RESET_HOUR")
			if seconds <= 0 {
				return Deny("missing secondary reset duration")
			}
			p.ForceResetMS = (e.Sec() + seconds) * 1000
		}
	case "cancelForceReset":
		p.ForceResetMS = 0
	default:
		return Deny("unknown secondary password operation")
	}
	return e.saveInventProgress(r, p)
}

func (e *Engine) InventAuthorize(r *storage.Role, password string) error {
	p, err := e.inventProgress(r)
	if err != nil {
		return err
	}
	if p.PasswordHash == "" || p.Verified {
		return nil
	}
	if validInventPassword(password) && bcrypt.CompareHashAndPassword([]byte(p.PasswordHash), []byte(password)) == nil {
		return nil
	}
	return Deny("invention secondary password verification required")
}

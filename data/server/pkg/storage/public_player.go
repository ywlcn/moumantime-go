package storage

import "strings"

const (
	publicRoleIDMin int64 = 10000000000
	publicRoleIDMax int64 = 14294967295 // uint32 max + publicRoleIDMin
)

// PublicPlayerRole is a role the client rank board can render.
// Official IDs are a uint32 digest plus 10_000_000_000. Real logins use acc:<hex>.
// Test leftovers use other account names and IDs outside that range.
func PublicPlayerRole(r *Role) bool {
	if r == nil || r.ID < publicRoleIDMin || r.ID > publicRoleIDMax {
		return false
	}
	return strings.HasPrefix(r.Account, "acc:")
}

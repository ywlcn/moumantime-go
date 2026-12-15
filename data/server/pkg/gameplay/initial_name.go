package gameplay

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"shiguang/pkg/storage"
)

// Mirrors the client's nameUtil.randRoleName composition from NameLib.
// The result is stored in the role transaction, never regenerated on relogin.
func (e *Engine) reconcileInitialName(r *storage.Role) error {
	name, _ := r.Attributes["7001"].(string)
	if name != "" && name != "本地族长" {
		return nil
	}
	rows := e.Config.Tables["NameLib"]
	if len(rows) == 0 {
		return fmt.Errorf("missing NameLib configuration")
	}
	row := rows[0]
	for _, candidate := range rows {
		if candidate["language"] == r.Attributes["28001"] {
			row = candidate
			break
		}
	}
	pick := func(key string) (string, error) {
		list := row.A(key)
		if len(list) == 0 {
			return "", fmt.Errorf("empty NameLib %s", key)
		}
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(list))))
		if err != nil {
			return "", err
		}
		value, ok := list[n.Int64()].(string)
		if !ok || value == "" {
			return "", fmt.Errorf("invalid NameLib %s", key)
		}
		return value, nil
	}
	key := "male"
	if Get(r, 9003) == 2 {
		key = "female"
	}
	last, err := pick(key)
	if err != nil {
		return err
	}
	name = last
	if row.N("type") != 3 {
		first, err := pick("first_name")
		if err != nil {
			return err
		}
		separator := ""
		if row.N("type") == 2 {
			separator = " "
		}
		name = first + separator + last
	}
	r.Set(7001, name)
	return nil
}

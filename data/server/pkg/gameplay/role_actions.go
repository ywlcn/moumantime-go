package gameplay

import (
	"shiguang/pkg/storage"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

func (e *Engine) Rename(r *storage.Role, name string) error {
	if !utf8.ValidString(name) || strings.TrimSpace(name) != name {
		return Deny("invalid role name")
	}
	maxLength := e.Config.Constants.N("NAME_MAX_LENGTH")
	switch r.Attributes["28001"] {
	case "vi_vn":
		maxLength = 18
	case "en_us", "th_th":
		maxLength = 12
	}
	n := int64(len(utf16.Encode([]rune(name))))
	if n < e.Config.Constants.N("NAME_MIN_LENGTH") || n > maxLength {
		return Deny("invalid role name length")
	}
	space := false
	for _, ch := range name {
		if ch == ' ' || ch == '\u3000' {
			if space {
				return Deny("repeated name whitespace")
			}
			space = true
			continue
		}
		space = false
		if unicode.IsControl(ch) || unicode.IsSpace(ch) || unicode.In(ch, unicode.Cf, unicode.Co) || ch > 0xffff {
			return Deny("unsupported name character")
		}
	}
	if name == r.Attributes["7001"] {
		return Deny("role name unchanged")
	}
	if err := Spend(r, 110063, 1); err != nil {
		return err
	}
	r.Set(7001, name)
	return nil
}

// Records only the start request. This is not proof of a completed external ad
// and never grants a paid entitlement or an advertisement reward.
func (e *Engine) StartAd(r *storage.Role, id int64) error {
	if id < 0 || id > 1000000 {
		return Deny("invalid ad placement")
	}
	state(r)["ad:started-placement"] = id
	state(r)["ad:started-at"] = e.Sec()
	state(r)["ad:sequence"]++
	return nil
}

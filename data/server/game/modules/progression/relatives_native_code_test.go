package progression

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
)

func TestRelativesNativeCodeLengthAndLegacy(t *testing.T) {
	f := newRelativeFixture(t)
	code := f.code(0)
	if len(code) != 20 {
		t.Fatalf("native EditBox maxLength=20, got %d", len(code))
	}
	if f.code(0) != code {
		t.Fatal("new code rotated")
	}
	relativeOK(t, f.call(1, "parseCode", map[string]any{"code": code}))
	relativeOK(t, f.call(1, "bind", relativeBind(code)))
	for _, bad := range []string{code[:19], code + "a", code + "aaa", code + "aaaaa", "A" + code[1:], "gggggggggggggggggggg"} {
		if f.call(2, "parseCode", map[string]any{"code": bad}).Response.Code == nil {
			t.Fatal("bad code accepted", len(bad))
		}
	}
	// This test-only persisted legacy state represents a code issued by v269.
	legacy := "0123456789abcdef01234567"
	old := f.code(2)
	_, err := f.store.TransactionMany(map[string]func() *storage.Role{
		relativesWorldAccount: relativesWorld,
		f.roles[2].Account:    func() *storage.Role { return nil },
	}, func(rs map[string]*storage.Role) error {
		r := rs[f.roles[2].Account]
		s, e := gameplay.ReadRelatives(r)
		if e != nil {
			return e
		}
		world := rs[relativesWorldAccount]
		codes, e := gameplay.ReadRelativesCodes(world)
		if e != nil {
			return e
		}
		delete(codes.Codes, old)
		s.Code = legacy
		codes.Codes[legacy] = s.Owner
		buf, e := json.Marshal(s)
		if e != nil {
			return e
		}
		r.Data[gameplay.RelativesKey] = buf
		buf, e = json.Marshal(codes)
		if e != nil {
			return e
		}
		world.Data[gameplay.RelativesCodesKey] = buf
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.code(2) != legacy {
		t.Fatal("legacy code rotated")
	}
	relativeOK(t, f.call(3, "parseCode", map[string]any{"code": legacy}))
	relativeOK(t, f.call(3, "onlyBind", relativeBind(legacy)))
	f.store.Close()
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.setup()
	if f.code(2) != legacy || f.code(0) != code {
		t.Fatal("reopen rotated code")
	}
	relativeOK(t, f.call(0, "parseCode", map[string]any{"code": legacy}))
	relativeOK(t, f.call(0, "bind", relativeBind(legacy)))
	if out := os.Getenv("RELATIVES_NATIVE_CODE_OUT"); out != "" {
		buf, _ := json.Marshal(map[string]string{"generated": code, "legacy": legacy})
		if err := os.WriteFile(out, buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

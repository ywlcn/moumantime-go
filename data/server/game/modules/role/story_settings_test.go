package role

import (
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestStorySettingsPersistence(t *testing.T) {
	testStorySettings(t, "")
}

func TestStorySettingsMySQL(t *testing.T) {
	config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if config == "" {
		t.Skip("explicit MySQL test opt-in required")
	}
	testStorySettings(t, config)
}

func testStorySettings(t *testing.T, config string) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if config != "" {
			return storage.OpenConfig(config)
		}
		return storage.New(dir)
	}
	account := fmt.Sprintf("settings-test-%d", time.Now().UnixNano())
	st, err := open()
	if err != nil {
		t.Fatal(err)
	}
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(1012, 201), 1)
		r.Set(gameplay.Key(6011, 1), true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}).RegisterHandlers(reg)
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(v []any, ok bool) {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: v})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("response=%+v error=%v", out.Response, err)
		}
	}
	call([]any{504014, true}, false)
	call([]any{404014, true, 504014, true, 132003, 1, 1014, true}, true)
	call([]any{604014, true}, false)
	call([]any{404014, false}, false)
	call([]any{132003, 9}, false)
	call([]any{99999932003, 1}, false)
	call([]any{132003, 2, 5001, 99}, false) // Save notification, report rejected authoritative level.
	saved, err := st.LoadOrCreate(account, nil)
	if err != nil || gameplay.Get(saved, 132003) != 2 || gameplay.Get(saved, 5001) != 1 {
		t.Fatal("mixed batch lost valid preference or accepted forged level", err)
	}
	call([]any{5001, 99}, false)
	call([]any{132003, 1}, true)
	st.Close()
	st, err = open()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	r, err = st.LoadOrCreate(account, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{404014, 504014, 132003, 1014} {
		if gameplay.Get(r, id) != 1 {
			t.Fatalf("lost marker %d", id)
		}
	}
	if gameplay.Get(r, 5001) != 1 {
		t.Fatal("client changed level")
	}
	// A fresh session must receive the persisted markers through actual login bootstrap.
	login := message.NewRegistry()
	(&user.Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial, ValidateTicket: func(string, int64) (string, bool) { return account, true }}}).RegisterHandlers(login)
	out, err := login.Dispatch(&message.Session{}, proto.Request{Sequence: 2, Module: "user", Operation: "login", Data: map[string]any{"playerId": r.ID, "token": "isolated-test-ticket"}})
	if err != nil || out.Response.Code != nil {
		t.Fatalf("relogin failed: %v %v", err, out.Response.Code)
	}
	dt := out.Response.Data.(map[string]any)["dt"].([]any)
	for _, id := range []int64{404014, 504014, 132003, 1014} {
		found := false
		for i := 0; i < len(dt); i += 2 {
			if fmt.Sprint(dt[i]) == fmt.Sprint(id) {
				found = fmt.Sprint(dt[i+1]) == "1" || dt[i+1] == true
			}
		}
		if !found {
			t.Fatalf("login omitted marker %d", id)
		}
	}
}

package game_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/account"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

func TestInvitationLoginAndRewardTransaction(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg}, Initialize: user.Initial}
	reg := game.New(ctx).Registry
	owner := &message.Session{Account: "invite-owner", Authenticated: true}
	if _, err = store.Transaction(owner.Account, func() *storage.Role { return user.Initial(owner.Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 1005), 1); return nil }); err != nil {
		t.Fatal(err)
	}
	call := func(mod, op string, data any, success bool) message.Result {
		t.Helper()
		// Exercise the actual MessagePack request decoder and response encoder.
		wire, err := msgpack.Marshal(map[string]any{"": int64(1), "mod": mod, "op": op, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		var q proto.Request
		if err = msgpack.Unmarshal(wire, &q); err != nil {
			t.Fatal(err)
		}
		out, err := reg.Dispatch(owner, q)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s.%s: %v %#v", mod, op, err, out.Response.Code)
		}
		if _, err = msgpack.Marshal(out.Response); err != nil {
			t.Fatal(err)
		}
		return out
	}
	code := call("treasureBowl", "getPlayerInviteCode", nil, true).Response.Data.(map[string]any)["inviteCode"].(string)
	if err = store.CreateAccount(storage.Account{Username: "guest", RoleAccount: "invite-guest", PasswordHash: "unused-fixture"}); err != nil {
		t.Fatal(err)
	}
	session := strings.Repeat("c", 64)
	if err = store.CreateAuthSession(session, "guest", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	auth := account.New(store, "http://game.test")
	mux := http.NewServeMux()
	auth.Register(mux)
	for i := 0; i < 2; i++ {
		body, _ := json.Marshal(map[string]any{"uId": "forged-identity", "shareData": code})
		r := httptest.NewRequest("POST", "http://game.test/player/testLogin", bytes.NewReader(body))
		r.AddCookie(&http.Cookie{Name: "sg_session", Value: session})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("login %d", w.Code)
		}
	}
	count, err := store.InvitationCount(owner.Account)
	if err != nil || count != 1 {
		t.Fatal("login invite credit", count, err)
	}
	call("activity", "detail", map[string]any{"activityId": gameplay.InviteActivityID}, true)
	claim := func(ids ...int64) map[string]any {
		return map[string]any{"activityId": gameplay.InviteActivityID, "idList": ids}
	}
	call("activity", "getConditionRewards", claim(1, 2), false)
	load := func() *storage.Role {
		r, err := ctx.Store.LoadOrCreate(owner.Account, func() *storage.Role { return user.Initial(owner.Account) })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != 0 {
		t.Fatal("partial invitation reward persisted")
	}
	call("activity", "getConditionRewards", claim(1), true)
	ctx.Store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	call("activity", "getConditionRewards", claim(1), false)
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != 10 {
		t.Fatal("reward lost or duplicated")
	}
	if len(ctx.Engine.ActivityConditions(load())) == 0 {
		t.Fatal("missing invitation progress push")
	}
}

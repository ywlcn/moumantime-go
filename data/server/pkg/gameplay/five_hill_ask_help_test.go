package gameplay

import (
	"encoding/json"
	"errors"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFiveHillAskHelpConcurrentRollbackAndPersistence(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Now: func() time.Time { return time.Unix(1000, 0) }}
	inits := map[string]func() *storage.Role{"world": func() *storage.Role { return &storage.Role{ID: 9000000000863, Account: "world"} }, "one": func() *storage.Role { return &storage.Role{ID: 11, Account: "one", Attributes: map[string]any{}} }}
	p := FiveHillSocial{Begin: 800, End: 1200, ShowEnd: 1300, Server: 1, Members: map[int64]FiveHillSocialMember{11: {Account: "one", Team: 1}, 12: {Account: "two", Team: 1}, 21: {Account: "other", Team: 2}}, Teams: map[int64][]int64{1: {11, 12}, 2: {21}}, Traps: map[int64]FiveHillTrap{11: {Begin: 900, Info: FiveHillFogInfo{PlayerID: 11, EndTime: 1100}}}}
	_, err = st.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		rs["one"].Set(1061, 1)
		rs["one"].Set(Key(2004, 5037), 1)
		return writePrivate(rs["world"], FiveHillSocialKey, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	abort := errors.New("after-write rollback")
	_, err = st.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		if _, er := e.FiveHillAskHelp(rs["world"], rs["one"], 863); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	w, err := st.LoadOrCreate("world", inits["world"])
	if err != nil {
		t.Fatal(err)
	}
	state, _ := readPrivate[FiveHillSocial](w, FiveHillSocialKey)
	if len(state.Requests) != 0 {
		t.Fatal("rollback published request")
	}
	var wins atomic.Int64
	var wg sync.WaitGroup
	for j := 0; j < 16; j++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := st.TransactionMany(inits, func(rs map[string]*storage.Role) error {
				notices, x := e.FiveHillAskHelp(rs["world"], rs["one"], 863)
				if x == nil && len(notices) != 2 {
					t.Error("notice audience")
				}
				return x
			})
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate request", wins.Load())
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w, _ = st.LoadOrCreate("world", inits["world"])
	a, _ := st.LoadOrCreate("one", inits["one"])
	state, _ = readPrivate[FiveHillSocial](w, FiveHillSocialKey)
	if len(state.Requests) != 1 || state.Requests[0].AskedAt != 1000 || state.Traps[11].Info.EndTime != 1100 {
		t.Fatal("request persistence/trap changed")
	}
	n := &FiveHillHelpPush{World: "world", Begin: 800, Team: 1, Target: 11, End: 1100, TrapBegin: 900}
	data, err := e.RefreshFiveHillHelpPush(a, w, n)
	if err != nil || data == nil {
		t.Fatal(data, err)
	}
	raw, _ := json.Marshal(data)
	if string(raw) != "{\"playerId\":11,\"endTime\":1100,\"eventId\":0,\"monsterId\":0}" {
		t.Fatal(string(raw))
	}
	old := state.Traps[11]
	replacement := old
	replacement.Begin = 950
	state.Traps[11] = replacement
	_ = writePrivate(w, FiveHillSocialKey, state)
	if data, err = e.RefreshFiveHillHelpPush(a, w, n); err != nil || data != nil {
		t.Fatal("old request replayed for replacement trap", data, err)
	}
	if _, err = e.FiveHillAskHelp(w, a, 863); err != nil {
		t.Fatal("old trap request blocked a replacement trap", err)
	}
	state, _ = readPrivate[FiveHillSocial](w, FiveHillSocialKey)
	n.TrapBegin = 950
	e.Now = func() time.Time { return time.Unix(1100, 0) }
	if data, err = e.RefreshFiveHillHelpPush(a, w, n); err != nil || data != nil {
		t.Fatal("expired trap notice survived", data, err)
	}
	e.Now = func() time.Time { return time.Unix(1000, 0) }
	delete(state.Traps, 11)
	_ = writePrivate(w, FiveHillSocialKey, state)
	if data, err = e.RefreshFiveHillHelpPush(a, w, n); err != nil || data != nil {
		t.Fatal("resolved trap replayed", data, err)
	}
	result, err := e.FiveHillSocialQuery(w, a, 863, "getFogAssistList")
	if err != nil || len(result.(map[string]any)["fogInfoList"].([]FiveHillFogInfo)) != 0 {
		t.Fatal("resolved trap remained visible")
	}
	n.Begin = 799
	if data, err = e.RefreshFiveHillHelpPush(a, w, n); err != nil || data != nil {
		t.Fatal("old period push")
	}
}

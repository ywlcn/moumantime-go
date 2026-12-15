package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBudoChampionsArchiveScope(t *testing.T) {
	e := &Engine{Now: func() time.Time { return time.Unix(1000, 0) }}
	a := &storage.Role{ID: 11, Account: "reader", Attributes: map[string]any{}}
	a.Set(1061, 1)
	a.Set(Key(2004, 5070), 1)
	w := &storage.Role{ID: 9000000000864, Account: "world"}
	p := BudoChampionsArchive{Server: 1, Sessions: map[int64]BudoChampionSession{4: {CompletedAt: 900, Readers: map[int64]string{11: "reader"}, Champions: []BudoChampion{{AreaID: 1, BranchID: 2, PlayerID: 21, NickName: "fixture-one", ServerID: 1, Sex: 1}, {AreaID: 2, BranchID: 1, PlayerID: 22, NickName: "fixture-two", ServerID: 2, Sex: 0}}}}}
	if _, err := e.BudoChampions(w, a, 864, 4); !IsRefusal(err) {
		t.Fatal("missing accepted", err)
	}
	_ = writePrivate(w, BudoChampionsKey, p)
	before, _ := json.Marshal([]*storage.Role{a, w})
	out, err := e.BudoChampions(w, a, 864, 4)
	if err != nil || out.Session != 4 || len(out.Champion) != 2 {
		t.Fatal(out, err)
	}
	after, _ := json.Marshal([]*storage.Role{a, w})
	if string(before) != string(after) {
		t.Fatal("query mutated state")
	}
	for name, change := range map[string]func(*BudoChampionsArchive){
		"wrong server":  func(p *BudoChampionsArchive) { p.Server = 2 },
		"wrong account": func(p *BudoChampionsArchive) { s := p.Sessions[4]; s.Readers[11] = "other"; p.Sessions[4] = s },
		"future":        func(p *BudoChampionsArchive) { s := p.Sessions[4]; s.CompletedAt = 1001; p.Sessions[4] = s },
		"empty":         func(p *BudoChampionsArchive) { s := p.Sessions[4]; s.Champions = nil; p.Sessions[4] = s },
		"duplicate group": func(p *BudoChampionsArchive) {
			s := p.Sessions[4]
			s.Champions = append(s.Champions, s.Champions[0])
			p.Sessions[4] = s
		},
		"unsafe player": func(p *BudoChampionsArchive) {
			s := p.Sessions[4]
			s.Champions[0].PlayerID = 9007199254740992
			p.Sessions[4] = s
		},
		"missing name": func(p *BudoChampionsArchive) { s := p.Sessions[4]; s.Champions[0].NickName = ""; p.Sessions[4] = s },
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := json.Marshal(p)
			var q BudoChampionsArchive
			_ = json.Unmarshal(b, &q)
			change(&q)
			_ = writePrivate(w, BudoChampionsKey, q)
			if _, err := e.BudoChampions(w, a, 864, 4); !IsRefusal(err) {
				t.Fatal(err)
			}
		})
	}
	_ = writePrivate(w, BudoChampionsKey, p)
	for _, session := range []int64{0, 3, 9007199254740992} {
		if _, err := e.BudoChampions(w, a, 864, session); !IsRefusal(err) {
			t.Fatal("unknown session", session, err)
		}
	}
	a.Set(Key(2004, 5070), 0)
	if _, err := e.BudoChampions(w, a, 864, 4); !IsRefusal(err) {
		t.Fatal("locked accepted", err)
	}
}

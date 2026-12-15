package gameplay

import (
	"fmt"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func TestWarEnterDoesNotInventAppointmentEvent(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC) }}
	shared := &storage.Role{Account: "world", ID: 9000000000611, Attributes: map[string]any{}}
	roles := map[string]*storage.Role{"world": shared}
	g := &UnionData{ID: 1, Level: 5, Leader: 882025100000, Members: map[int64]UnionMember{}, WarCommand: &WarCommandState{Commanders: map[int64]bool{}}}
	for i := int64(0); i < 5; i++ {
		r := &storage.Role{Account: fmt.Sprintf("appointment-%d", i), ID: g.Leader + i, Attributes: map[string]any{}}
		roles[r.Account] = r
		g.Members[r.ID] = UnionMember{ID: r.ID, Account: r.Account}
		r.Set(3061, e.Sec()-8*86400)
		r.Set(Key(2004, 5006), true)
		r.Set(Key(2021, 1), 101)
		if err := e.WarFoundationSync(r); err != nil {
			t.Fatal(err)
		}
	}
	actor := roles["appointment-0"]
	for _, commander := range []bool{false, true} {
		g.WarCommand.Commanders[actor.ID] = commander
		if err := writePrivate(shared, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{1: g}}); err != nil {
			t.Fatal(err)
		}
		for attempt := 0; attempt < 2; attempt++ {
			out, err := e.WarMassCommand(shared, actor, roles, "enter", nil)
			if err != nil {
				t.Fatal(err)
			}
			wire, err := msgpack.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			var decoded map[string]any
			if err := msgpack.Unmarshal(wire, &decoded); err != nil {
				t.Fatal(err)
			}
			if event, exists := decoded["appointCommander"]; !exists || event != nil {
				t.Fatalf("commander=%v attempt=%d invents event %#v", commander, attempt, event)
			}
		}
	}
}

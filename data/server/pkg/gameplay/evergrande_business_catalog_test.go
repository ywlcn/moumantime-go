package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestEvergrandeBusinessCatalogTradeAndReload(t *testing.T) {
	e := teamPveTestEngine(t)
	c := evergrandeBusinessCatalog
	for table, ids := range map[string][]int64{"EvergrandeCustomerName": c.CustomerNames, "EvergrandeEventNpc": c.NPCs, "EvergrandeWord": c.LocationWords} {
		for _, id := range ids {
			if e.Config.Get(table, id) == nil {
				t.Fatal("missing native resource", table, id)
			}
		}
	}
	for _, id := range c.LocationWords {
		row := e.Config.Get("EvergrandeWord", id)
		if row.N("word_type") != 2 || row.N("base_completion_day") != 0 || row.N("base_hype_day") != 0 {
			t.Fatal("unexpected location semantics", id)
		}
	}
	names, npcs, locations := map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
	for id := int64(1); id <= 96; id++ {
		actor := &storage.Role{ID: id, Account: "trader", Attributes: map[string]any{}}
		actor.Set(Key(2004, 6000), 1)
		world := &storage.Role{ID: 999, Account: "world"}
		unions := &storage.Role{ID: 998, Account: "unions"}
		if err := writePrivate(unions, "unions", UnionRegistry{Guilds: map[int64]*UnionData{55: {ID: 55, Members: map[int64]UnionMember{id: {ID: id, Account: actor.Account, Job: 1}}}}}); err != nil {
			t.Fatal(err)
		}
		roles := map[string]*storage.Role{actor.Account: actor}
		call := func(op string, args gameconfig.Row) map[string]any {
			t.Helper()
			v, err := e.LocalEvergrandeBusiness(world, unions, actor, roles, op, args)
			if err != nil {
				t.Fatal(id, op, err)
			}
			return v.(map[string]any)
		}
		entry := call("enter", nil)["detail"].(map[string]any)
		npcs[entry["npc"].(int64)] = true
		event := call("welcome", nil)["event"].(*evergrandeEvent)
		names[event.CustomerName] = true
		locations[event.Estate.Words[2]] = true
		price := event.Options[0].Quote
		before := Get(actor, Key(13005, 156103))
		call("select", gameconfig.Row{"index": int64(0)})
		if Get(actor, Key(13005, 156103)) != before-price {
			t.Fatal("purchase not debited")
		}
		raw, _ := json.Marshal(actor)
		var reopened storage.Role
		json.Unmarshal(raw, &reopened)
		actor = &reopened
		roles[actor.Account] = actor
		if _, err := e.LocalEvergrandeBusiness(world, unions, actor, roles, "select", gameconfig.Row{"index": int64(0)}); !IsRefusal(err) {
			t.Fatal("replayed trade after reload", err)
		}
		call("next", nil)
		// The existing rule occasionally buys again; force the next normal sale
		// round through persisted state without replacing the trading path.
		p, err := readPrivate[*evergrandeBusiness](actor, "evergrande:local-business:865")
		if err != nil {
			t.Fatal(err)
		}
		if (actor.ID+p.Round)%10 == 0 {
			p.Round++
			writePrivate(actor, "evergrande:local-business:865", p)
		}
		event = call("welcome", nil)["event"].(*evergrandeEvent)
		if event.Type != 3 {
			t.Fatal("missing sale")
		}
		price = event.Options[2].Quote
		before = Get(actor, Key(13005, 156103))
		call("select", gameconfig.Row{"index": int64(2)})
		if Get(actor, Key(13005, 156103)) != before+price {
			t.Fatal("sale not credited")
		}
	}
	if len(names) != 10 || len(npcs) != 96 || len(locations) != 43 {
		t.Fatal("unreachable catalog choices", len(names), len(npcs), len(locations))
	}
}

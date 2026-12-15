package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type UnionBargainMember struct {
	Cut    int64
	Bought bool
}

type UnionBargain struct {
	Tid, End, Price, Original int64
	Members                   map[int64]*UnionBargainMember
}

// Local compatibility: a deterministic daily offer after the configured first
// construction threshold. Original server probability/cut formula is absent.
func (e *Engine) startUnionBargain(g *UnionData) {
	day := (e.Sec() + 28800) / 86400
	if g.Bargain != nil || g.BargainDay >= day || g.BuildValue < e.Config.Constants.N("BARGAIN_FIRST_BUILD_COUNT") {
		return
	}
	rows := e.Config.Tables["Bargain"]
	if len(rows) == 0 || len(g.Members) == 0 {
		return
	}
	row := rows[day%int64(len(rows))]
	b := &UnionBargain{Tid: row.N("tid"), Original: row.N("price"), Price: row.N("price"), End: e.Sec() + e.Config.Constants.N("BARGAIN_DURING_TIME"), Members: map[int64]*UnionBargainMember{}}
	for id := range g.Members {
		b.Members[id] = &UnionBargainMember{}
	}
	g.Bargain, g.BargainDay = b, day
}

func (e *Engine) projectUnionBargain(r *storage.Role, g *UnionData) {
	for _, id := range []int64{16052, 17052, 18052, 19052, 20052, 12051, 13051} {
		r.Set(id, 0)
	}
	if g == nil || g.Bargain == nil || g.Bargain.End <= e.Sec() {
		return
	}
	b := g.Bargain
	r.Set(16052, b.Tid)
	r.Set(17052, len(b.Members))
	r.Set(18052, b.Price)
	r.Set(20052, b.End)
	var count int64
	for _, m := range b.Members {
		if m.Cut > 0 {
			count++
		}
	}
	r.Set(19052, count)
	if m := b.Members[r.ID]; m != nil {
		r.Set(12051, m.Cut > 0)
		r.Set(13051, m.Bought)
	}
}

func (e *Engine) unionBargainCommand(g *UnionData, r *storage.Role, op string) (any, error) {
	b := g.Bargain
	if b == nil || b.End <= e.Sec() || b.Members[r.ID] == nil {
		return nil, Deny("union bargain unavailable")
	}
	m := b.Members[r.ID]
	if op == "bargain" {
		if m.Cut > 0 || b.Price <= 0 {
			return nil, Deny("already bargained")
		}
		cut := min(b.Price, (b.Original+int64(len(b.Members))-1)/int64(len(b.Members)))
		m.Cut = cut
		b.Price -= cut
		return map[string]any{"cutDiamond": cut}, nil
	}
	if m.Bought {
		return nil, Deny("bargain already purchased")
	}
	row := e.Config.Get("Bargain", b.Tid)
	if row == nil {
		return nil, Deny("unknown bargain offer")
	}
	if err := Spend(r, 101000, b.Price); err != nil {
		return nil, err
	}
	a := NewAward()
	if err := e.grantLists(r, a, row.A("item"), row.A("count")); err != nil {
		return nil, err
	}
	m.Bought = true
	return map[string]any{"awards": a}, nil
}

func (e *Engine) unionBargainQuery(g *UnionData, op string) (any, error) {
	if g == nil || g.Bargain == nil || g.Bargain.End <= e.Sec() {
		return nil, Deny("union bargain unavailable")
	}
	list := []map[string]any{}
	for id, m := range g.Bargain.Members {
		if op == "noBargain" {
			if m.Cut == 0 {
				if _, exists := g.Members[id]; exists {
					list = append(list, map[string]any{"id": id, "offline": int64(0)})
				}
			}
		} else if m.Cut > 0 || m.Bought {
			list = append(list, map[string]any{"id": id, "cut": m.Cut, "buy": m.Bought})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["id"].(int64) < list[j]["id"].(int64) })
	if op == "noBargain" {
		return map[string]any{"list": list}, nil
	}
	return list, nil
}

package gameplay

import (
	"crypto/rand"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type bookDrawLeaf struct{ item, count, book int64 }
type bookDrawGroup struct {
	weight int64
	leaves []bookDrawLeaf
}

func (e *Engine) BookDaily(r *storage.Role) {
	if Get(r, Key(2004, 5900)) == 0 {
		return
	}
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["book:day"]; ok && old >= day {
		return
	}
	for _, c := range e.Config.Tables["BookChapter"] {
		r.Set(Key(2163, c.N("tid")), 0)
		r.Set(Key(12163, c.N("tid")), 0)
	}
	state(r)["book:day"] = day
}

func bookRoll(weights []int64) (int, error) {
	var total int64
	for _, w := range weights {
		if w < 0 || w > 1000000000 {
			return 0, Deny("invalid book weight")
		}
		total += w
	}
	if total <= 0 {
		return 0, Deny("empty book draw pool")
	}
	v, err := rand.Int(rand.Reader, big.NewInt(total))
	if err != nil {
		return 0, err
	}
	n := v.Int64()
	for i, w := range weights {
		if n < w {
			return i, nil
		}
		n -= w
	}
	return 0, Deny("book draw selection failed")
}

func (e *Engine) bookDrawPools(r *storage.Role, chapter int64) ([]bookDrawGroup, error) {
	books := map[int64]gameconfig.Row{}
	for _, b := range e.Config.Tables["Book"] {
		if b.N("chapter") == chapter && !b.B("limit_draw") && b.N("unlockDay") <= e.ServerOpenDay(r) {
			books[b.N("tid")] = b
			books[b.N("piece")] = b
		}
	}
	leaf := func(row gameconfig.Row) (bookDrawLeaf, bool) {
		item, count := row.N("item"), row.N("count")
		if count <= 0 {
			return bookDrawLeaf{}, false
		}
		if e.Config.Get("Book", item) != nil || e.Config.Get("Item", item).N("type") == 52 {
			b := books[item]
			if b == nil {
				return bookDrawLeaf{}, false
			}
			if item == b.N("tid") {
				item = b.N("piece")
				count *= b.N("piece_count")
			}
			return bookDrawLeaf{item, count, b.N("tid")}, true
		}
		return bookDrawLeaf{item, count, 0}, e.Config.Get("Item", item) != nil
	}
	pack := e.Config.Get("AwardPack", e.Config.Get("BookChapter", chapter).N("award"))
	if pack.N("type") != 1 {
		return nil, Deny("invalid book draw pack")
	}
	groups := []bookDrawGroup{}
	for _, raw := range pack.A("list") {
		row := e.Config.Get("AwardItem", gameconfig.Number(raw))
		g := bookDrawGroup{weight: row.N("weight")}
		if sub := e.Config.Get("AwardPack", row.N("item")); sub != nil {
			if sub.N("type") != 2 || row.N("count") != 1 {
				return nil, Deny("invalid book draw subpack")
			}
			for _, id := range sub.A("list") {
				if v, ok := leaf(e.Config.Get("AwardItem", gameconfig.Number(id))); ok {
					g.leaves = append(g.leaves, v)
				}
			}
		} else if v, ok := leaf(row); ok {
			g.leaves = append(g.leaves, v)
		}
		if g.weight > 0 && len(g.leaves) > 0 {
			groups = append(groups, g)
		}
	}
	if len(groups) == 0 {
		return nil, Deny("no published book rewards")
	}
	return groups, nil
}

func (e *Engine) BookDraw(r *storage.Role, chapter, count, item int64) (any, error) {
	c := e.Config.Get("BookChapter", chapter)
	if c == nil || Get(r, Key(2004, 5900)) == 0 || (count != 1 && count != e.Config.Constants.N("BOOK_TEN_DRAW")) {
		return nil, Deny("invalid book draw")
	}
	if err := e.Require(r, c["unlock_con"], 0); err != nil {
		return nil, err
	}
	day := (e.Sec() + 28800) / 86400
	key := "book:day"
	if state(r)[key] > day {
		return nil, Deny("book clock moved backwards")
	}
	e.BookDaily(r)
	if item == 0 {
		if count != 1 || Get(r, Key(2163, chapter)) >= e.Config.Constants.N("BOOK_AD_COUNT") {
			return nil, Deny("book free draw limit")
		}
	} else {
		allowed := item == c.N("cost_item")
		for _, v := range c.A("other_item") {
			allowed = allowed || item == gameconfig.Number(v)
		}
		if !allowed {
			return nil, Deny("invalid book draw payment")
		}
		if err := Spend(r, item, count); err != nil {
			return nil, err
		}
	}
	groups, err := e.bookDrawPools(r, chapter)
	if err != nil {
		return nil, err
	}
	weights := []int64{}
	for _, g := range groups {
		weights = append(weights, g.weight)
	}
	a := NewAward()
	params := []int64{}
	for i := int64(0); i < count; i++ {
		n := Get(r, Key(1163, chapter)) + i + 1
		// Local policy: repeating 300-draw cycle, configured 100/200/300
		// guarantee quality weights, then uniform eligible whole books.
		step := n % 300
		if step == 0 {
			step = 300
		}
		var chosen bookDrawLeaf
		if protect := e.Config.Get("BookProtect", step); protect != nil {
			qw := []int64{}
			for _, v := range protect.A("weight") {
				qw = append(qw, gameconfig.Number(v))
			}
			idx, er := bookRoll(qw)
			if er != nil {
				return nil, er
			}
			if idx >= len(protect.A("quality")) {
				return nil, Deny("invalid book guarantee")
			}
			quality := gameconfig.Number(protect.A("quality")[idx])
			pool := []bookDrawLeaf{}
			for _, g := range groups {
				for _, l := range g.leaves {
					if l.book > 0 && l.count == e.Config.Get("Book", l.book).N("piece_count") && e.Config.Get("Item", l.book).N("quality") == quality {
						pool = append(pool, l)
					}
				}
			}
			if len(pool) == 0 {
				return nil, Deny("empty book guarantee")
			}
			v, er := rand.Int(rand.Reader, big.NewInt(int64(len(pool))))
			if er != nil {
				return nil, er
			}
			chosen = pool[v.Int64()]
		} else {
			idx, er := bookRoll(weights)
			if er != nil {
				return nil, er
			}
			g := groups[idx]
			v, er := rand.Int(rand.Reader, big.NewInt(int64(len(g.leaves))))
			if er != nil {
				return nil, er
			}
			chosen = g.leaves[v.Int64()]
		}
		if chosen.book > 0 {
			b := e.Config.Get("Book", chosen.book)
			quality := e.Config.Get("Item", chosen.book).N("quality")
			star := Get(r, Key(6163, chosen.book))
			if star > 0 && ((!b.B("awake") && star >= e.Config.Constants.N("BOOK_STAR_LIMIT")) || e.bookCost("BookStarCost", "star", quality, star+1) == nil) {
				chosen.item = b.N("replace_item")
				chosen.count *= b.N("replace_count")
				chosen.book = 0
			}
		}
		if err := e.Grant(r, a, chosen.item, chosen.count); err != nil {
			return nil, err
		}
		params = append(params, chosen.book)
		if chosen.book > 0 && chosen.count >= e.Config.Get("Book", chosen.book).N("piece_count") {
			r.Set(Key(13163, chosen.book), true)
		}
	}
	r.Set(Key(1163, chapter), Get(r, Key(1163, chapter))+count)
	r.Set(Key(12163, chapter), Get(r, Key(12163, chapter))+count)
	if item == 0 {
		r.Set(Key(2163, chapter), Get(r, Key(2163, chapter))+1)
	}
	if err := e.astrologyTaskEvent(r, 358, count); err != nil {
		return nil, err
	}
	return map[string]any{"ids": a.IDs, "counts": a.Counts, "params": params}, nil
}

package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SchoolBookCost struct {
	BookTid int64 `json:"bookTid" msgpack:"bookTid"`
	Count   int64 `json:"count" msgpack:"count"`
}
type SchoolBookRead struct {
	GiantTid  int64            `json:"giantTid" msgpack:"giantTid"`
	CostBookL []SchoolBookCost `json:"costBookL" msgpack:"costBookL"`
}

func (e *Engine) UnlockSchoolBook(r *storage.Role, id int64) error {
	book := e.Config.Get("SchoolBook", id)
	if book == nil || Get(r, Key(2004, 3101)) == 0 || Get(r, Key(2004, 3106)) == 0 || Get(r, Key(1112, book.N("school"))) == 0 {
		return Deny("school book unavailable")
	}
	if Get(r, Key(26112, id)) > 0 {
		return nil
	}
	if err := e.Require(r, book["unlock_con"], 0); err != nil {
		return err
	}
	r.Set(Key(26112, id), 1)
	return nil
}

func (e *Engine) schoolBookReaders(r *storage.Role, book gameconfig.Row) []int64 {
	ids := []int64{}
	for _, giant := range e.Config.Tables["Giant"] {
		id := giant.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		match := false
		for _, a := range book.A("school_trends") {
			for _, b := range giant.A("school_trends") {
				if gameconfig.Number(a) == gameconfig.Number(b) {
					match = true
				}
			}
		}
		if match {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// Call inside Context.Mutate: a later book/overflow failure rolls back the entire batch.
// Local policy: quality-weighted independent readers, at most 10,000 books per request.
// No original durable retry ID exists; repeated single reads consume remaining inventory.
func (e *Engine) ReadSchoolBooks(r *storage.Role, id, count int64, all bool) ([]SchoolBookRead, error) {
	if Get(r, Key(2004, 3101)) == 0 || Get(r, Key(2004, 3106)) == 0 {
		return nil, Deny("school locked")
	}
	if !all && (count < 1 || count > 10000 || e.Config.Get("SchoolBook", id) == nil) {
		return nil, Deny("invalid school book request")
	}
	ids := []int64{id}
	if all {
		ids = []int64{}
		for id := range e.Config.Index["SchoolBook"] {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	result := []SchoolBookRead{}
	positions := map[int64]int{}
	remaining := int64(10000)
	for _, id := range ids {
		book := e.Config.Get("SchoolBook", id)
		owned := Get(r, Key(33112, id))
		unlocked := Get(r, Key(26112, id)) > 0
		readers := e.schoolBookReaders(r, book)
		if !unlocked || owned <= 0 || len(readers) == 0 {
			if all {
				continue
			}
			return nil, Deny("book locked, empty or no eligible reader")
		}
		n := count
		if all {
			n = min(owned, remaining)
		}
		if n > owned {
			return nil, Deny("insufficient school books")
		}
		if n == 0 {
			break
		}
		prestige := book.N("prestige")
		if prestige <= 0 || prestige > 9007199254740991/n {
			return nil, Deny("invalid book prestige")
		}
		weights := make([]int64, len(readers))
		total := int64(0)
		for i, g := range readers {
			weights[i] = max(1, e.giantEffect(r, g).N("quality"))
			total += weights[i]
		}
		counts := map[int64]int64{}
		for k := int64(0); k < n; k++ {
			v, err := randomBelow(total)
			if err != nil {
				return nil, err
			}
			for i, g := range readers {
				if v < weights[i] {
					counts[g]++
					break
				}
				v -= weights[i]
			}
		}
		for _, g := range readers {
			c := counts[g]
			if c == 0 {
				continue
			}
			current := Get(r, Key(13112, g))
			if current < 0 || current > 9007199254740991-c*prestige {
				return nil, Deny("school prestige overflow")
			}
			r.Set(Key(13112, g), current+c*prestige)
			pos, ok := positions[g]
			if !ok {
				pos = len(result)
				positions[g] = pos
				result = append(result, SchoolBookRead{GiantTid: g, CostBookL: []SchoolBookCost{}})
			}
			result[pos].CostBookL = append(result[pos].CostBookL, SchoolBookCost{BookTid: id, Count: c})
		}
		r.Set(Key(33112, id), owned-n)
		remaining -= n
	}
	return result, nil
}

// The client's 2356 sums officer, school-step, book, child-building and star
// prestige. Rebuild from durable state so repeated login/unlock cannot stack it.
func (e *Engine) schoolPower(r *storage.Role) (int64, error) {
	if Get(r, Key(2004, 3101)) == 0 {
		return 0, nil
	}
	total := int64(0)
	add := func(value int64) error {
		if value < 0 || value > 9007199254740991-total {
			return Deny("school power overflow")
		}
		total += value
		return nil
	}
	for _, book := range e.Config.Tables["SchoolBook"] {
		if Get(r, Key(26112, book.N("tid"))) > 0 {
			if err := add(book.N("power")); err != nil {
				return 0, err
			}
		}
	}
	for _, row := range e.Config.Tables["SchoolStep"] {
		if lv := Get(r, Key(2112, row.N("school"))); lv > 0 && lv == row.N("step_lv") {
			if err := add(row.N("step_power")); err != nil {
				return 0, err
			}
		}
	}
	for _, row := range e.Config.Tables["SchoolChild"] {
		lv := Get(r, Key(3112, row.N("tid")))
		cfg := e.Config.Get("SchoolChildLv", row.N("lv_cfg"))
		// Exact original applyChildSkill boundary is n < lv.length.
		if lv > 0 && lv < int64(len(cfg.A("lv"))) && lv <= int64(len(cfg.A("power"))) {
			if err := add(gameconfig.Number(cfg.A("power")[lv-1])); err != nil {
				return 0, err
			}
		}
	}
	for _, row := range e.Config.Tables["SchoolOfficer"] {
		count := Get(r, Key(27112, row.N("tid")))
		if count > 0 {
			value := row.N("power")
			if value < 0 || value > 9007199254740991/count {
				return 0, Deny("school officer power overflow")
			}
			if err := add(count * value); err != nil {
				return 0, err
			}
		}
	}
	if err := add(e.Config.Get("SchoolStar", Get(r, 6112)).N("power")); err != nil {
		return 0, err
	}
	return total, nil
}

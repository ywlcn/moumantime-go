package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Configured weighted quotas plus a bounded random remainder conserve every
// student and avoid one random draw per offline graduate. This is a local rule.
func schoolWeightedParts(n int64, weights []int64) ([]int64, error) {
	out := make([]int64, len(weights))
	var total int64
	for _, w := range weights {
		if w < 0 || w > 1000000000 || total > 1000000000-w {
			return nil, Deny("invalid school distribution weight")
		}
		total += w
	}
	if n < 0 || n > 1000000000 || total <= 0 {
		return nil, Deny("invalid school distribution size")
	}
	left := n
	for i, w := range weights {
		out[i] = (n/total)*w + (n%total)*w/total
		left -= out[i]
	}
	for ; left > 0; left-- {
		roll, er := randomBelow(total)
		if er != nil {
			return nil, er
		}
		for i, w := range weights {
			if roll < w {
				out[i]++
				break
			}
			roll -= w
		}
	}
	return out, nil
}
func (e *Engine) schoolAccrue(r *storage.Role, p *SchoolProduction, school, n, money, prestige int64) error {
	if n < 1 || n > 1000000000 || money < 0 || prestige < 0 || money > 9007199254740991/n || prestige > 9007199254740991/n || p.Money > 9007199254740991-money*n {
		return Deny("school graduation reward overflow")
	}
	p.Money += money * n
	if err := schoolSafeAdd(p.Schools, school, n); err != nil {
		return err
	}
	star := e.Config.Get("SchoolStar", Get(r, 6112))
	weights := []int64{}
	for _, raw := range star.A("officer_weight") {
		weights = append(weights, gameconfig.Number(raw))
	}
	parts, err := schoolWeightedParts(n, weights)
	if err != nil {
		return err
	}
	for i, count := range parts {
		if count == 0 {
			continue
		}
		quality := int64(i + 1)
		pool := []int64{}
		for _, row := range e.Config.Tables["SchoolOfficer"] {
			if row.N("quality") == quality {
				pool = append(pool, row.N("tid"))
			}
		}
		if len(pool) == 0 {
			return Deny("school officer pool unavailable")
		}
		w := make([]int64, len(pool))
		for j := range w {
			w[j] = 1
		}
		split, er := schoolWeightedParts(count, w)
		if er != nil {
			return er
		}
		for j, officer := range pool {
			if split[j] > 0 {
				if er = schoolSafeAdd(p.Officers, officer, split[j]); er != nil {
					return er
				}
			}
		}
	}
	eligible := []int64{}
	cfg := e.Config.Get("School", school)
	for _, g := range e.Config.Tables["Giant"] {
		if Get(r, Key(1022, g.N("tid"))) == 0 {
			continue
		}
		match := false
		for _, trend := range g.A("school_trends") {
			if inventContains(cfg.A("school_trends"), gameconfig.Number(trend)) {
				match = true
			}
		}
		if match {
			eligible = append(eligible, g.N("tid"))
		}
	}
	if len(eligible) > 0 && prestige > 0 {
		w := make([]int64, len(eligible))
		for i := range w {
			w[i] = 1
		}
		parts, er := schoolWeightedParts(n, w)
		if er != nil {
			return er
		}
		for i, id := range eligible {
			if parts[i] > 0 {
				if er = schoolSafeAdd(p.Prestige, id, parts[i]*prestige); er != nil {
					return er
				}
			}
		}
	}
	// Higher unlocked books consume their configured portion first, matching the
	// original schoolUtil.getBookRate priority and at most one book per graduate.
	books := []gameconfig.Row{}
	for _, b := range e.Config.Tables["SchoolBook"] {
		if b.N("school") == school && Get(r, Key(26112, b.N("tid"))) != 0 {
			books = append(books, b)
		}
	}
	sort.Slice(books, func(i, j int) bool { return books[i].N("tid") > books[j].N("tid") })
	remaining := int64(1000)
	bookWeights := []int64{}
	for _, b := range books {
		rate := min(remaining, max(int64(0), b.N("rate")))
		bookWeights = append(bookWeights, rate)
		remaining -= rate
	}
	bookWeights = append(bookWeights, remaining)
	if len(books) > 0 {
		parts, er := schoolWeightedParts(n, bookWeights)
		if er != nil {
			return er
		}
		for i, b := range books {
			if parts[i] > 0 {
				if er = schoolSafeAdd(p.Books, b.N("tid"), parts[i]); er != nil {
					return er
				}
			}
		}
	}
	return nil
}

type SchoolCount struct {
	Tid   int64 `json:"tid" msgpack:"tid"`
	Count int64 `json:"count" msgpack:"count"`
}
type SchoolHarvest struct {
	Money         int64         `json:"money" msgpack:"money"`
	SchoolInfoL   []SchoolCount `json:"schoolInfoL" msgpack:"schoolInfoL"`
	OfficerInfoL  []SchoolCount `json:"officerInfoL" msgpack:"officerInfoL"`
	PrestigeInfoL []SchoolCount `json:"prestigeInfoL" msgpack:"prestigeInfoL"`
	BookInfoL     []SchoolCount `json:"bookInfoL" msgpack:"bookInfoL"`
}

func schoolCountList(m map[int64]int64) []SchoolCount {
	out := []SchoolCount{}
	for id, n := range m {
		if n > 0 {
			out = append(out, SchoolCount{id, n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tid < out[j].Tid })
	return out
}
func (e *Engine) schoolClaim(r *storage.Role, p *SchoolProduction) (SchoolHarvest, error) {
	out := SchoolHarvest{Money: p.Money, SchoolInfoL: schoolCountList(p.Schools), OfficerInfoL: schoolCountList(p.Officers), PrestigeInfoL: schoolCountList(p.Prestige), BookInfoL: schoolCountList(p.Books)}
	if len(out.SchoolInfoL) == 0 {
		return out, Deny("no school graduates ready to claim")
	}
	if err := e.Grant(r, NewAward(), 110198, p.Money); err != nil {
		return out, err
	}
	for _, pair := range []struct {
		base int64
		rows []SchoolCount
	}{{27112, out.OfficerInfoL}, {13112, out.PrestigeInfoL}, {33112, out.BookInfoL}} {
		for _, v := range pair.rows {
			key := Key(pair.base, v.Tid)
			if Get(r, key) < 0 || Get(r, key) > 9007199254740991-v.Count {
				return out, Deny("school claim balance overflow")
			}
			r.Set(key, Get(r, key)+v.Count)
		}
	}
	for _, v := range out.SchoolInfoL {
		key := Key(21112, v.Tid)
		if Get(r, key) < 0 || Get(r, key) > 9007199254740991-v.Count {
			return out, Deny("school graduate total overflow")
		}
		r.Set(key, Get(r, key)+v.Count)
	}
	p.Money = 0
	p.Schools = map[int64]int64{}
	p.Officers = map[int64]int64{}
	p.Prestige = map[int64]int64{}
	p.Books = map[int64]int64{}
	r.Set(38112, e.Sec())
	r.Set(43112, Get(r, 43112)+1)
	return out, nil
}

package gameplay

import (
	"math"
	"shiguang/pkg/storage"
)

const SchoolProductionKey = "school:production"

type SchoolStream struct {
	Waiting int64   `json:"waiting"`
	Starts  []int64 `json:"starts"`
}
type SchoolProduction struct {
	LastMS      int64                   `json:"lastMS"`
	RoadMS      int64                   `json:"roadMS"`
	RoadTokens  int64                   `json:"roadTokens"`
	Cursor      int64                   `json:"cursor"`
	InitialTask int64                   `json:"initialTask"`
	Streams     map[int64]*SchoolStream `json:"streams"`
	Money       int64                   `json:"money"`
	Schools     map[int64]int64         `json:"schools"`
	Officers    map[int64]int64         `json:"officers"`
	Prestige    map[int64]int64         `json:"prestige"`
	Books       map[int64]int64         `json:"books"`
	Specials    map[int64]bool          `json:"specials"`
}
type SchoolEconomy struct {
	Values                map[int64]map[int64]int64
	SummonCD, SummonCount int64
}

func schoolSafeAdd(m map[int64]int64, id, n int64) error {
	if n < 0 || m[id] < 0 || m[id] > 9007199254740991-n {
		return Deny("school counter overflow")
	}
	m[id] += n
	return nil
}
func (e *Engine) schoolProduction(r *storage.Role) (*SchoolProduction, error) {
	p, err := readPrivate[*SchoolProduction](r, SchoolProductionKey)
	if err != nil {
		return nil, err
	}
	if p == nil {
		p = &SchoolProduction{LastMS: e.Sec() * 1000, RoadMS: e.Sec() * 1000, RoadTokens: e.Config.Constants.N("SCHOOL_ROAD_PEOPLE_MAX"), InitialTask: Get(r, 10112)}
	}
	if p.Streams == nil {
		p.Streams = map[int64]*SchoolStream{}
	}
	if p.Schools == nil {
		p.Schools = map[int64]int64{}
	}
	if p.Officers == nil {
		p.Officers = map[int64]int64{}
	}
	if p.Prestige == nil {
		p.Prestige = map[int64]int64{}
	}
	if p.Books == nil {
		p.Books = map[int64]int64{}
	}
	if p.Specials == nil {
		p.Specials = map[int64]bool{}
	}
	if Get(r, 38112) == 0 {
		r.Set(38112, e.Sec())
	}
	if Get(r, Key(1112, 701)) != 0 && Get(r, 16112) == 0 {
		r.Set(16112, p.LastMS)
	}
	return p, nil
}
func (e *Engine) SchoolEconomy(r *storage.Role) (SchoolEconomy, error) {
	return e.schoolEconomyAt(r, e.Sec())
}
func (e *Engine) schoolEconomyAt(r *storage.Role, at int64) (SchoolEconomy, error) {
	out := SchoolEconomy{Values: map[int64]map[int64]int64{}}
	var fixed57, fixed58, reduce int64
	for _, s := range e.Config.Tables["School"] {
		out.Values[s.N("tid")] = map[int64]int64{}
	}
	apply := func(effect, arg, v int64) error {
		ef := e.Config.Get("Effect", effect)
		prop := ef.N("prop")
		if prop == 1001 {
			if arg == 57 {
				fixed57 += v
			}
			if arg == 58 {
				fixed58 += v
			}
		}
		if prop == 509 {
			reduce += v
		}
		if e.Config.Get("Prop", prop).N("owner") == 10 {
			if ef.N("code_range") != 10 {
				return Deny("unsupported school effect range")
			}
			if values := out.Values[arg]; values != nil {
				values[prop] += v
			}
		}
		return nil
	}
	if err := e.researchEffects(r, apply); err != nil {
		return out, err
	}
	if err := e.companionEffects(r, apply); err != nil {
		return out, err
	}
	if schoolTrialActive(r, at) != schoolTrialActive(r, e.Sec()) {
		sign := int64(-1)
		if schoolTrialActive(r, at) {
			sign = 1
		}
		if err := apply(3107, 0, sign*e.Config.Constants.N("SCHOOL_RECHARGE_SUMMON")); err != nil {
			return out, err
		}
		for _, school := range e.Config.Tables["School"] {
			if school.N("tid") != 701 {
				if err := apply(3108, school.N("tid"), sign*e.Config.Constants.N("SCHOOL_RECHARGE_STUDY")); err != nil {
					return out, err
				}
			}
		}
	}
	out.SummonCD = max(int64(1), fixed57*(1000-min(int64(999), max(int64(0), reduce)))/1000)
	out.SummonCount = fixed58
	for id, values := range out.Values {
		for _, pair := range [][3]int64{{503, 501, 502}, {507, 505, 506}} {
			n := math.Ceil(float64(values[pair[1]]) * (1 + float64(values[pair[2]])/1000))
			if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 9007199254740991 {
				return out, Deny("school economy exceeds limit")
			}
			values[pair[0]] = int64(n)
		}
		values[-1] = max(int64(1), int64(math.Floor(1000*float64(e.Config.Constants.N("SCHOOL_INIT_STUDY_TIME"))/float64(max(int64(1), 1000+values[504])))*(1-float64(min(int64(999), max(int64(0), values[510])))/1000)))
		values[508] = min(e.Config.Constants.N("SCHOOL_STUDY_POS_MAX"), max(int64(0), values[508]))
		if id == 701 {
			values[508] = 0
		}
		for _, n := range []int64{values[503], values[507], values[-1]} {
			if n < 0 || n > 9007199254740991 {
				return out, Deny("school economy exceeds limit")
			}
		}
	}
	return out, nil
}
func (e *Engine) schoolStream(r *storage.Role, p *SchoolProduction, id, capacity int64) *SchoolStream {
	st := p.Streams[id]
	if st == nil {
		st = &SchoolStream{Waiting: Get(r, Key(15112, id)), Starts: []int64{}}
		for i := int64(0); i < capacity; i++ {
			start := Get(r, Key(14112, id*10+i+1))
			if start > 0 && st.Waiting > 0 {
				st.Starts = append(st.Starts, start)
				st.Waiting--
			} else {
				st.Starts = append(st.Starts, 0)
			}
		}
		p.Streams[id] = st
	}
	for len(st.Starts) < int(capacity) {
		st.Starts = append(st.Starts, 0)
	}
	return st
}
func schoolAdvanceStream(st *SchoolStream, now, cd int64) int64 {
	active := []int{}
	var potential int64
	for i, start := range st.Starts {
		if start > 0 {
			active = append(active, i)
			potential += max(int64(0), (now-start)/cd)
		}
	}
	if potential == 0 {
		return 0
	}
	if potential <= st.Waiting {
		for _, i := range active {
			st.Starts[i] += max(int64(0), (now-st.Starts[i])/cd) * cd
		}
		st.Waiting -= potential
		return potential
	}
	// Find the last queue replacement without iterating each graduate. Every
	// occupied slot emits a monotone arithmetic progression of completion times.
	replacements := st.Waiting
	low, high := int64(0), now
	count := func(at int64) int64 {
		var n int64
		for _, i := range active {
			n += max(int64(0), (at-st.Starts[i])/cd)
		}
		return n
	}
	if replacements > 0 {
		for low < high {
			mid := low + (high-low)/2
			if count(mid) >= replacements {
				high = mid
			} else {
				low = mid + 1
			}
		}
	}
	used := int64(0)
	for _, i := range active {
		n := int64(0)
		if replacements > 0 {
			n = max(int64(0), (low-1-st.Starts[i])/cd)
		}
		st.Starts[i] += n * cd
		used += n
	}
	for _, i := range active {
		if used >= replacements {
			break
		}
		if st.Starts[i]+cd == low {
			st.Starts[i] += cd
			used++
		}
	}
	completed := replacements
	st.Waiting = 0
	for _, i := range active {
		if st.Starts[i]+cd <= now {
			completed++
			st.Starts[i] = 0
		}
	}
	return completed
}
func (e *Engine) schoolAdvanceAt(r *storage.Role, p *SchoolProduction, props SchoolEconomy, now int64) error {
	if now < p.LastMS {
		return Deny("school clock moved backwards")
	}
	for _, school := range e.Config.Tables["School"] {
		id := school.N("tid")
		if id == 701 || Get(r, Key(1112, id)) == 0 {
			continue
		}
		v := props.Values[id]
		st := e.schoolStream(r, p, id, v[508])
		for i := range st.Starts {
			if st.Starts[i] == 0 && st.Waiting > 0 {
				st.Starts[i] = p.LastMS
				st.Waiting--
			}
		}
		completed := schoolAdvanceStream(st, now, v[-1])
		if completed > 0 {
			if err := e.schoolAccrue(r, p, id, completed, v[503], v[507]); err != nil {
				return err
			}
		}
	}
	p.LastMS = now
	return nil
}
func (e *Engine) schoolEnqueue(r *storage.Role, p *SchoolProduction, props SchoolEconomy, n, at int64) error {
	schools := []int64{}
	for _, s := range e.Config.Tables["School"] {
		id := s.N("tid")
		if id != 701 && Get(r, Key(1112, id)) != 0 && props.Values[id][508] > 0 {
			schools = append(schools, id)
		}
	}
	if len(schools) == 0 {
		return Deny("no school has an active study position")
	}
	if n < 1 || n > 1000000000 {
		return Deny("invalid school student batch")
	}
	shares := make([]int64, len(schools))
	for i := range shares {
		shares[i] = n / int64(len(shares))
	}
	for i := int64(0); i < n%int64(len(shares)); i++ {
		shares[(p.Cursor+i)%int64(len(shares))]++
	}
	p.Cursor = (p.Cursor + n) % int64(len(shares))
	for i, id := range schools {
		add := shares[i]
		if add == 0 {
			continue
		}
		st := e.schoolStream(r, p, id, props.Values[id][508])
		if st.Waiting > 1000000000-add {
			return Deny("school waiting queue full")
		}
		st.Waiting += add
		for j := range st.Starts {
			if st.Starts[j] == 0 && st.Waiting > 0 {
				st.Starts[j] = at
				st.Waiting--
			}
		}
		total := Get(r, Key(51112, id))
		if total > 9007199254740991-add {
			return Deny("school enrollment overflow")
		}
		r.Set(Key(51112, id), total+add)
	}
	if Get(r, 25112) > 9007199254740991-n {
		return Deny("school total enrollment overflow")
	}
	r.Set(25112, Get(r, 25112)+n)
	return nil
}
func (e *Engine) schoolProjectProduction(r *storage.Role, p *SchoolProduction, props SchoolEconomy) error {
	for _, school := range e.Config.Tables["School"] {
		id := school.N("tid")
		if Get(r, Key(1112, id)) == 0 {
			continue
		}
		v := props.Values[id]
		st := e.schoolStream(r, p, id, v[508])
		students := st.Waiting
		for i, start := range st.Starts {
			if start > 0 {
				students++
			}
			projected := start
			if projected == 0 {
				projected = p.LastMS
			}
			r.Set(Key(14112, id*10+int64(i)+1), projected)
		}
		r.Set(Key(15112, id), students)
		r.Set(Key(17112, id), p.Schools[id])
		r.Set(Key(52112, id), v[508])
		for prop, base := range map[int64]int64{502: 63099, 503: 64099, 506: 65099, 507: 66099, 504: 67099, 508: 68099} {
			r.Set(Key(base, id), v[prop])
		}
	}
	r.Set(53112, p.Money > 0 || len(p.Schools) > 0)
	return writePrivate(r, SchoolProductionKey, p)
}
func (e *Engine) SchoolProductionSync(r *storage.Role) error {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil
	}
	p, err := e.schoolProduction(r)
	if err != nil {
		return err
	}
	props, err := e.SchoolEconomy(r)
	if err != nil {
		return err
	}
	until := min(e.Sec()*1000, (Get(r, 38112)+e.Config.Constants.N("LEGEND_SETTLE_TIME_LIMIT"))*1000)
	if until >= p.LastMS {
		expire := Get(r, Key(1096, 3)) * 1000
		if Get(r, Key(2096, 3)) == 0 && expire > p.LastMS && expire <= until {
			prior, er := e.schoolEconomyAt(r, p.LastMS/1000)
			if er != nil {
				return er
			}
			if er = e.schoolAdvanceAt(r, p, prior, expire); er != nil {
				return er
			}
		}
		if err = e.schoolAdvanceAt(r, p, props, until); err != nil {
			return err
		}
	}
	return e.schoolProjectProduction(r, p, props)
}
func (e *Engine) schoolBeforeGrowth(r *storage.Role) error {
	if err := e.SchoolProductionSync(r); err != nil {
		return err
	}
	return e.SettleProduction(r)
}

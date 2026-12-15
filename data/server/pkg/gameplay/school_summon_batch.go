package gameplay

import "shiguang/pkg/storage"

// Small accelerations keep the original per-wave simulation. Larger stacks
// use the closed form so one click does not walk every enrollment.
var schoolSummonLoopLimit int64 = 2000

// schoolSummonShares is the closed form of waves calls to the per-wave
// enrollment split. Cursor advances by summonCount on every wave.
func schoolSummonShares(cursor, waves, summonCount, n int64) ([]int64, int64) {
	shares := make([]int64, n)
	if n <= 0 || waves <= 0 || summonCount <= 0 {
		return shares, cursor
	}
	base := summonCount / n
	extra := summonCount % n
	for i := range shares {
		shares[i] = waves * base
	}
	step := extra
	for j := int64(0); j < extra; j++ {
		start := (cursor + j) % n
		if step == 0 {
			shares[start] += waves
			continue
		}
		first := map[int64]int64{}
		pos := start
		for w := int64(0); w <= n; w++ {
			if _, ok := first[pos]; ok {
				break
			}
			first[pos] = w
			pos = (pos + step) % n
		}
		period := int64(len(first))
		if period == 0 {
			continue
		}
		for idx, w0 := range first {
			if w0 < waves {
				shares[idx] += (waves-1-w0)/period + 1
			}
		}
	}
	return shares, (cursor + waves*summonCount) % n
}

func (e *Engine) schoolAccelerateSummon(r *storage.Role, p *SchoolProduction, props SchoolEconomy, now, end, last int64) (int64, error) {
	if props.SummonCD <= 0 || props.SummonCount < 1 {
		return last, Deny("invalid school student batch")
	}
	next := max(now, last+props.SummonCD)
	if next > end {
		return last, nil
	}
	waves := (end-next)/props.SummonCD + 1
	if waves <= schoolSummonLoopLimit {
		for at := next; at <= end; at += props.SummonCD {
			if err := e.schoolAdvanceAt(r, p, props, at); err != nil {
				return last, err
			}
			if err := e.schoolEnqueue(r, p, props, props.SummonCount, at); err != nil {
				return last, err
			}
			if Get(r, 24112) > 9007199254740991-props.SummonCount {
				return last, Deny("school auto enrollment overflow")
			}
			r.Set(24112, Get(r, 24112)+props.SummonCount)
			last = at
		}
		return last, nil
	}
	if props.SummonCount > 9007199254740991/waves {
		return last, Deny("school acceleration exceeds event limit")
	}
	schools := []int64{}
	for _, s := range e.Config.Tables["School"] {
		id := s.N("tid")
		if id != 701 && Get(r, Key(1112, id)) != 0 && props.Values[id][508] > 0 {
			schools = append(schools, id)
		}
	}
	if len(schools) == 0 {
		return last, Deny("no school has an active study position")
	}
	n := int64(len(schools))
	shares, cursor := schoolSummonShares(p.Cursor, waves, props.SummonCount, n)
	total := waves * props.SummonCount
	if Get(r, 24112) > 9007199254740991-total || Get(r, 25112) > 9007199254740991-total {
		return last, Deny("school auto enrollment overflow")
	}
	for i, id := range schools {
		add := shares[i]
		if add == 0 {
			continue
		}
		if Get(r, Key(51112, id)) > 9007199254740991-add {
			return last, Deny("school enrollment overflow")
		}
		v := props.Values[id]
		st := e.schoolStream(r, p, id, v[508])
		studyCD := v[-1]
		if studyCD < 1 {
			return last, Deny("school economy exceeds limit")
		}
		for seat := range st.Starts {
			if st.Starts[seat] == 0 && st.Waiting > 0 {
				st.Starts[seat] = p.LastMS
				st.Waiting--
			}
		}
		seats := int64(len(st.Starts))
		arrivePerWave := float64(add) / float64(waves)
		studyPerWave := float64(seats) * float64(props.SummonCD) / float64(studyCD)
		saturated := st.Waiting > 0 || arrivePerWave > studyPerWave
		if saturated {
			if st.Waiting > 1000000000-add {
				return last, Deny("school waiting queue full")
			}
			st.Waiting += add
			completed := schoolAdvanceStream(st, end, studyCD)
			if completed > 0 {
				if err := e.schoolAccrue(r, p, id, completed, v[503], v[507]); err != nil {
					return last, err
				}
			}
		} else {
			completed := schoolAdvanceStream(st, end, studyCD)
			if completed > 0 {
				if err := e.schoolAccrue(r, p, id, completed, v[503], v[507]); err != nil {
					return last, err
				}
			}
			wFinish := int64(0)
			if end-studyCD >= next {
				wFinish = (end-studyCD-next)/props.SummonCD + 1
			}
			if wFinish > waves {
				wFinish = waves
			}
			finishedShares, _ := schoolSummonShares(p.Cursor, wFinish, props.SummonCount, n)
			finishers := finishedShares[i]
			if finishers > add {
				finishers = add
			}
			if finishers > 0 {
				if err := e.schoolAccrue(r, p, id, finishers, v[503], v[507]); err != nil {
					return last, err
				}
			}
			rest := add - finishers
			for seat := range st.Starts {
				if rest <= 0 {
					break
				}
				if st.Starts[seat] == 0 {
					st.Starts[seat] = end
					rest--
				}
			}
			if rest > 0 {
				if st.Waiting > 1000000000-rest {
					return last, Deny("school waiting queue full")
				}
				st.Waiting += rest
			}
		}
		r.Set(Key(51112, id), Get(r, Key(51112, id))+add)
	}
	p.Cursor = cursor
	r.Set(24112, Get(r, 24112)+total)
	r.Set(25112, Get(r, 25112)+total)
	return next + (waves-1)*props.SummonCD, nil
}

package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestWarOpeningEpochAllMapsIndicesAndRealBounds(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	opened := int64(1792000000)
	now := opened
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	for _, m := range []int64{1, 2, 3} {
		for _, mess := range []int64{0, 1} {
			for _, idx := range []int64{0, 1} {
				r := &storage.Role{Attributes: map[string]any{}}
				r.Set(36041, opened)
				r.Set(71041, m)
				r.Set(62041, mess)
				r.Set(84041, idx)
				base, er := e.warOpeningBase(r)
				if er != nil {
					t.Fatal(er)
				}
				latest := int64(0)
				field := "open_time"
				if mess != 0 {
					field = "mess_open_time"
				}
				for _, city := range cfg.Tables["WarCity"] {
					if city.N("map") != m {
						continue
					}
					delta := int64(0)
					if idx < int64(len(city.A(field))) {
						delta = gameconfig.Number(city.A(field)[idx])
					}
					latest = max(latest, delta)
					now = base + delta
					if er = e.warCityOpeningCheck(r, city.N("tid")); er != nil {
						t.Fatal(er)
					}
					if delta > 0 {
						now--
						if e.warCityOpeningCheck(r, city.N("tid")) == nil {
							t.Fatal("city opened a second early", m, mess, idx, city.N("tid"))
						}
					}
				}
				if base+latest != opened+5*86400 {
					t.Fatal("latest city not on day five", m, mess, idx)
				}
				if e.warEventOpeningTime(r, 3*86400) != base+3*86400 || e.warEventOpeningTime(r, 0) != 0 {
					t.Fatal("event epoch differs")
				}
				r.Set(84041, 999)
				if _, er = e.warOpeningBase(r); er == nil {
					t.Fatal("invalid index accepted")
				}
			}
		}
	}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(3061, opened)
	r.Set(Key(2004, 5006), 1)
	for round := int64(1); round <= 3; round++ {
		now = opened + (round-1)*7*86400 + 5*86400
		if er := e.WarFoundationSync(r); er != nil {
			t.Fatal(er)
		}
		start := opened + (round-1)*7*86400
		if Get(r, 36041) != start || Get(r, 39041) != start+7*86400 || Get(r, Key(86041, 12)) != (start+6*86400)*1000 || Get(r, Key(86041, 13)) != (start+7*86400)*1000 {
			t.Fatal("actual season bounds moved")
		}
		if round > 1 && Get(r, Key(49041, round-1)) != 0 {
			t.Fatal("historical group still visible")
		}
		b, er := e.warOpeningBase(r)
		if er != nil || Get(r, Key(50041, round)) != b*1000 {
			t.Fatal("client epoch differs", er)
		}
	}
}

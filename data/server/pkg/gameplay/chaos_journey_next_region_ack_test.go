package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestChaosNextRegionAckDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	start, end, _ := e.activityPeriod()
	now := time.Unix(start+2*86400, 0)
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("chaos-next-ack-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := teamPveTestRole(t, e, 112233, account)
		r.Set(Key(2004, 8022), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 176052), 2)
		r.Set(Key(13005, 101000), 0)
		return r
	}
	ack := func(s *storage.Store, id, v int64, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			er := e.ChaosJourneyNextRegionAck(r, id, v)
			if er == nil && abort {
				return errors.New("forced rollback")
			}
			return er
		})
		return er
	}
	if !IsRefusal(ack(a, 18326, 1, false)) {
		t.Fatal("unentered")
	}
	_, err := a.Transaction(account, maker, func(r *storage.Role) error { _, er := e.ChaosJourneyExplore(r, "enter", 818, 0, 0, 0); return er })
	if err != nil {
		t.Fatal(err)
	}
	if !IsRefusal(ack(a, 18326, 1, false)) {
		t.Fatal("no threshold")
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		if _, er := e.ChaosJourneyExplore(r, "explore", 818, 1, 0, 0); er != nil {
			return er
		}
		_, er := e.ChaosJourneyExplore(r, "executeEvent", 818, 0, 0, 1)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if ack(a, 18326, 1, true) == nil {
		t.Fatal("abort")
	}
	r, _ := b.LoadOrCreate(account, maker)
	if Get(r, 18326) != 0 || Get(r, Key(13005, 101000)) != 1 {
		t.Fatal("rollback")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := ack(s, 18326, 1, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil || Get(r, 18326) != 1 || Get(r, Key(13005, 101000)) != 1 || Get(r, Key(13005, 176052)) != 1 {
		t.Fatal("durable/no assets", err)
	}
	p, _ := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
	if p.Region != 1 || p.Score != 1 {
		t.Fatal("changed progression")
	}
	for _, pair := range [][2]int64{{18326, 0}, {18326, 2}, {18326, -1}, {118326, 1}, {81818326, 1}} {
		if !IsRefusal(ack(c, pair[0], pair[1], false)) {
			t.Fatal("invalid", pair)
		}
	}
	r.Set(Key(13005, 101000), 0)
	if er := e.ChaosJourneyNextRegionAck(r, 18326, 1); er != nil {
		t.Fatal("monotonic replay", er)
	}
	r.Set(18326, false)
	p.Score = 10
	writePrivate(r, chaosJourneyStateKey, p)
	if er := e.ChaosJourneyNextRegionAck(r, 18326, 1); er != nil {
		t.Fatal("score threshold", er)
	}
	r.Set(18326, false)
	p.Region = 7
	writePrivate(r, chaosJourneyStateKey, p)
	r.Set(Key(13005, 101000), 1)
	if er := e.ChaosJourneyNextRegionAck(r, 18326, 1); !IsRefusal(er) {
		t.Fatal("last region")
	}
	p.Region = 1
	writePrivate(r, chaosJourneyStateKey, p)
	now = time.Unix(end, 0)
	if er := e.ChaosJourneyNextRegionAck(r, 18326, 1); !IsRefusal(er) {
		t.Fatal("display")
	}
	now = time.Unix(start+7*86400+2*86400, 0)
	if er := e.ChaosJourneyNextRegionAck(r, 18326, 1); !IsRefusal(er) {
		t.Fatal("old week")
	}
	now = time.Unix(start+2*86400, 0)
	r.Set(Key(2004, 8022), 0)
	if er := e.ChaosJourneyNextRegionAck(r, 18326, 1); !IsRefusal(er) {
		t.Fatal("locked")
	}
}

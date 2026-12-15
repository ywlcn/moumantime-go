package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSongFollowConcurrentReassignmentArrivalRollbackAndReopen(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	account := fmt.Sprintf("song-follow-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := songTravelRole(t, e, account)
		r.Set(21164, 5)
		r.Set(Key(1071, 115022), true)
		return r
	}
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			pos := int64(101)
			if i%2 == 1 {
				s = b
				pos = 201
			}
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { return e.SongFollow(r, pos, 115022) })
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	saved, err := b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, pos := range e.Config.Tables["SongFollowPos"] {
		if Get(saved, Key(20164, pos.N("tid"))) == 115022 {
			count++
			if Get(saved, Key(72164, 115022)) != pos.N("tid") {
				t.Fatal("reverse index inconsistent")
			}
		}
	}
	if count != 1 {
		t.Fatal("pet assigned multiple times", count)
	}
	saved, err = a.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongTravel(r, "moveToCity", []int64{21}, 0); return err })
	if err != nil {
		t.Fatal(err)
	}
	now += Get(saved, 4164) + 1
	before, _ := json.Marshal(saved)
	injected := errors.New("after pet exp rollback")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongTravel(r, "arriveCity", nil, 0); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	saved, err = b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(saved)
	if string(before) != string(after) {
		t.Fatal("pet arrival rollback changed state")
	}
	results = make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongTravel(r, "arriveCity", nil, 0); return err })
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	n := 0
	for err := range results {
		if err == nil {
			n++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatal("experience awarded repeatedly", n)
	}
	reopened := open()
	defer reopened.Close()
	saved, err = reopened.LoadOrCreate(account, initial)
	if err != nil || Get(saved, Key(41071, 115022)) != state(saved)["song:trip:petexp"] || Get(saved, Key(41071, 115022)) <= 0 {
		t.Fatal("pet experience lost after reopen", err)
	}
}

func TestSongFollowOwnershipAssignmentEffectsTravelAndPotentialExperience(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songTravelRole(t, e, "song-follow")
	r.Set(21164, 5)
	r.Set(Key(1071, 115022), true)
	r.Set(Key(1071, 115018), true)
	before, _ := json.Marshal(r)
	for _, pair := range [][2]int64{{101, 115031}, {103, 115022}, {999, 115022}} {
		if err := e.SongFollow(r, pair[0], pair[1]); !IsRefusal(err) {
			t.Fatal("invalid follow accepted", pair, err)
		}
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal changed assignments")
	}
	base, err := e.SongCarAttributes(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.SongFollow(r, 101, 115022); err != nil {
		t.Fatal(err)
	}
	with, err := e.SongCarAttributes(r)
	if err != nil || with.Speed != base.Speed+27 {
		t.Fatal("native speed effect", base, with, err)
	}
	if err = e.SongFollow(r, 201, 115022); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(20164, 101)) != 0 || Get(r, Key(72164, 115022)) != 201 {
		t.Fatal("reassignment duplicated pet")
	}
	with, err = e.SongCarAttributes(r)
	if err != nil || with.Speed != base.Speed || with.Durability != base.Durability+80 {
		t.Fatal("native effect move", with, err)
	}
	if err = e.SongFollow(r, 201, 115018); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(72164, 115022)) != 0 {
		t.Fatal("replaced reverse index stale")
	}
	if err = e.SongFollow(r, 201, 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(72164, 115018)) != 0 {
		t.Fatal("cancel reverse index stale")
	}
	if err = e.SongFollow(r, 101, 115022); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SongTravel(r, "moveToCity", []int64{21}, 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 4164) >= 25200 {
		t.Fatal("pet speed did not reduce actual travel duration")
	}
	if err = e.SongFollow(r, 101, 0); !IsRefusal(err) {
		t.Fatal("midtrip switch accepted", err)
	}
	exp := state(r)["song:trip:petexp"]
	if exp <= 0 {
		t.Fatal("investment did not yield real pet exp")
	}
	now += Get(r, 4164) * 10
	out, err := e.SongTravel(r, "arriveCity", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	arrival := out.(*SongArrival)
	if len(arrival.PetExpList) != 1 || Get(r, Key(41071, 115022)) != exp {
		t.Fatal("arrival experience not persisted", arrival)
	}
	if _, err = e.SongTravel(r, "arriveCity", nil, 0); !IsRefusal(err) {
		t.Fatal("repeat arrival experience", err)
	}
	if err = e.SongFollow(r, 101, 0); err != nil {
		t.Fatal(err)
	}
	afterStats, err := e.SongCarAttributes(r)
	if err != nil || afterStats.Speed != base.Speed {
		t.Fatal("cancel effect persisted", err)
	}
}

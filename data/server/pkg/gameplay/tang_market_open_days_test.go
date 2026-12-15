package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTangMarketOpenDaysCondition278(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	day := (now + 28800) / 86400
	for _, tc := range []struct {
		name                 string
		unlock, opened, want int64
	}{{"locked", 0, day - 20, 0}, {"missing", 1, 0, 0}, {"negative", 1, -1, 0}, {"future", 1, day + 1, 0}, {"same-day", 1, day, 0}, {"one-day", 1, day - 1, 1}, {"eight-days", 1, day - 8, 8}} {
		t.Run(tc.name, func(t *testing.T) {
			r := &storage.Role{Attributes: map[string]any{}}
			r.Set(Key(2004, 3150), tc.unlock)
			r.Set(30135, tc.opened)
			v, err := e.Value(r, []any{int64(278), []any{int64(8)}})
			if err != nil || v != tc.want {
				t.Fatalf("days=%d want=%d err=%v", v, tc.want, err)
			}
			ok, err := e.Check(r, []any{int64(278), []any{int64(8)}}, 0)
			if err != nil || ok != (tc.want >= 8) {
				t.Fatal("condition mismatch", ok, err)
			}
		})
	}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 3150), 1)
	r.Set(30135, day)
	now = (day+1)*86400 - 28800 - 1
	if v, _ := e.Value(r, []any{int64(278), []any{int64(1)}}); v != 0 {
		t.Fatal("early midnight")
	}
	now++
	if v, _ := e.Value(r, []any{int64(278), []any{int64(1)}}); v != 1 {
		t.Fatal("China midnight did not advance")
	}
}

func TestTangMarketOpenDaysPersistentIndexReopen(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Unix(1900000000, 0) }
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
	s := open()
	defer s.Close()
	account := fmt.Sprintf("tang-open-days-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		return &storage.Role{ID: time.Now().UnixNano()%1000000000 + 1000, Account: account, Attributes: map[string]any{}, State: map[string]int64{}}
	}
	if _, err := s.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(Key(2004, 3150), 1)
		r.Set(30135, (e.Sec()+28800)/86400-8)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reopened := open()
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := e.Value(r, []any{int64(278), []any{int64(8)}}); err != nil || v != 8 {
		t.Fatal("persisted day condition", v, err)
	}
}

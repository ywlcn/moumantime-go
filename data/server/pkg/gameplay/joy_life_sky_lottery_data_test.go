package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestJoyLifeSkyLotteryDataReadOnly(t *testing.T) {
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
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
	account := fmt.Sprintf("lottery-data-core-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 30121, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 17)
		r.Set(Key(2004, 5150), true)
		r.Set(Key(13005, 101000), 7)
		return r
	}
	r, err := a.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			v, er := st.LoadOrCreate(account, maker)
			if er != nil {
				t.Error(er)
				return
			}
			out, er := e.JoyLifeSkyLotteryData(v)
			if er != nil {
				t.Error(er)
				return
			}
			if out.(map[string]any)["userData"].(map[string]any)["type"] != int64(8) {
				t.Error(out)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	afterRole, err := c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(afterRole)
	if string(before) != string(after) {
		t.Fatal("query mutated persisted role")
	}
	// Old draw receipts are neither reset nor granted by this observation.
	start, end, _ := e.activityPeriod()
	if err = writePrivate(r, "joy-sky:treasure", &joySkyTreasure{Period: start - 7*86400, Draws: 9}); err != nil {
		t.Fatal(err)
	}
	old, _ := json.Marshal(r)
	for _, at := range []int64{start, end, start + 7*86400} {
		now = time.Unix(at, 0)
		if _, err = e.JoyLifeSkyLotteryData(r); err != nil {
			t.Fatal(err)
		}
	}
	unchanged, _ := json.Marshal(r)
	if string(old) != string(unchanged) {
		t.Fatal("period observation reset receipt")
	}
	for _, key := range []int64{1061, Key(2004, 5150)} {
		test := maker()
		test.Set(key, 0)
		if _, err = e.JoyLifeSkyLotteryData(test); !IsRefusal(err) {
			t.Fatal("locked query", err)
		}
	}
	if _, err = e.JoyLifeSkyLotteryData(nil); !IsRefusal(err) {
		t.Fatal("nil role", err)
	}
	t.Logf("dualStore=%t; 12 concurrent reads and third reopen preserve full role; pre-entry/display/next-period reads do not grant/reset state", a != b)
}

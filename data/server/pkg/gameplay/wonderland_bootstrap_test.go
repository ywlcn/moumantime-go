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

func TestWonderlandBootstrapDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	account := fmt.Sprintf("wonder-bootstrap-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 7)
		r.Set(Key(2004, 6160), 1)
		r.Set(Key(13005, 170120), 28)
		return r
	}
	tx := func(s *storage.Store, abort bool) error {
		_, err := s.Transaction(account, maker, func(r *storage.Role) error {
			before, _ := json.Marshal(r)
			out, err := e.WonderlandDetail(r)
			if err != nil {
				return err
			}
			after, _ := json.Marshal(r)
			if string(before) != string(after) {
				return fmt.Errorf("query mutated role")
			}
			v := out.(map[string]any)
			d := v["detailConfig"].(map[string]any)
			common := d["commonConfig"].(map[string]any)
			if len(common["paramConfig"].([]any)) != 61 {
				return errors.New("missing parameters")
			}
			var custom map[string]any
			if er := json.Unmarshal([]byte(d["uniqueConfig"].(string)), &custom); er != nil {
				return er
			}
			if len(custom) != 3 || len(custom["pveConfigs"].([]any)) != 9 {
				return errors.New("custom config coverage")
			}
			main := common["mainConfig"].(map[string]any)
			if main["serverId"] != int64(7) {
				return errors.New("server identity")
			}
			for _, published := range e.ActivityMain(r) {
				if published.(map[string]any)["activityId"] == 819 {
					return errors.New("incomplete main published")
				}
			}

			if abort {
				r.Set(Key(13005, 170120), 999)
				return errors.New("rollback")
			}
			return nil
		})
		return err
	}
	if err := tx(a, false); err != nil {
		t.Fatal(err)
	}
	if tx(a, true) == nil {
		t.Fatal("rollback")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- tx(s, false)
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, maker)
	if err != nil || Get(r, Key(13005, 170120)) != 28 {
		t.Fatal("reopen/rollback", err)
	}
	r.Set(Key(2004, 6160), 0)
	if _, err = e.WonderlandDetail(r); !IsRefusal(err) {
		t.Fatal("locked")
	}
}

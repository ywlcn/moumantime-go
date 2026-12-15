package gameplay

import (
	"encoding/json"
	"fmt"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLocalEvergrandeAuctionConcurrentProduction(t *testing.T) {
	cfg, loadErr := gameconfig.Load("../gameconfig/data")
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	e := &Engine{Config: cfg}
	now := time.Unix(1792980300, 0)
	e.Now = func() time.Time { return now }
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	makers := map[string]func() *storage.Role{}
	for _, name := range []string{"world", "unions", "actor"} {
		name := name
		makers[name] = func() *storage.Role {
			return &storage.Role{Account: name, ID: 8, Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
		}
	}
	makers["actor"] = func() *storage.Role {
		r := &storage.Role{Account: "actor", ID: 123, Attributes: map[string]any{}}
		r.Set(Key(2004, 6000), 1)
		return r
	}
	makers["unions"] = func() *storage.Role {
		r := &storage.Role{Account: "unions", ID: 9, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", UnionRegistry{Guilds: map[int64]*UnionData{55: {ID: 55, Members: map[int64]UnionMember{123: {ID: 123, Account: "actor", Job: 1}}}}})
		return r
	}
	var uid int64
	_, err = st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.LocalEvergrandeAuction(rs["world"], rs["unions"], rs["actor"], rs, "getCurBidRoundInfo", nil)
		if er == nil {
			uid = v.(map[string]any)["bidRoundInfo"].(map[string]any)["bidLandInfoList"].([]any)[0].(map[string]any)["landUid"].(int64)
		}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int64
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, er := e.LocalEvergrandeAuction(rs["world"], rs["unions"], rs["actor"], rs, "playerBid", map[string]any{"activityId": int64(865), "landUid": uid})
				return er
			})
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				errs <- er
			}
		}()
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		t.Fatal(er)
	}
	if wins.Load() != 1 {
		t.Fatalf("accepted %d duplicate bids", wins.Load())
	}
	r, _ := st.LoadOrCreate("actor", makers["actor"])
	if Get(r, 4181) != 4 {
		t.Fatal("duplicate charge")
	}
	before, _ := r.Snapshot()
	_, err = st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.LocalEvergrandeAuction(rs["world"], rs["unions"], rs["actor"], rs, "playerBid", map[string]any{"activityId": int64(865), "landUid": uid + 1})
		if er != nil {
			return er
		}
		return fmt.Errorf("injected commit failure")
	})
	if err == nil {
		t.Fatal("expected rollback")
	}
	r, _ = st.LoadOrCreate("actor", makers["actor"])
	after, _ := r.Snapshot()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("failed transaction leaked debit")
	}
}

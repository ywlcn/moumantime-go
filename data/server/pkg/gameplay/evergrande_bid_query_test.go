package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func evergrandeBidQueryFixture(t *testing.T, prefix string) (*Engine, map[string]func() *storage.Role) {
	e, rules, initial := evergrandeHostingFixture(t, prefix)
	wi := initial[prefix+"/world"]
	initial[prefix+"/world"] = func() *storage.Role {
		r := wi()
		_ = writePrivate(r, "evergrande:bid-query-rules:865", EvergrandeBidQueryRules{Begin: rules.Begin, End: rules.End, DailyCount: 3, FundAdd: 2, FundKeys: []int64{123}})
		return r
	}
	for id := int64(1); id <= 3; id++ {
		id := id
		key := fmt.Sprintf("%s/member-%d", prefix, id)
		old := initial[key]
		initial[key] = func() *storage.Role {
			r := old()
			r.Attributes["7001"] = fmt.Sprintf("成员%d", id)
			r.Set(1181, 865)
			r.Set(8181, 99999999)
			r.Set(Key(13005, 156107), 88888888)
			r.Set(4181, 2)
			r.Set(5181, e.Sec())
			coin, cost, round := int64(9), int64(7), int64(2)
			if id > 1 {
				coin, cost = 80, 1
				r.Set(5181, e.Sec()-86400)
			}
			if id == 2 {
				r.Set(Key(21063, 123), 1)
			}
			if id == 3 {
				round = 1
				r.Set(4181, 10)
			}
			r.Set(Key(13005, 156103), coin)
			_ = writePrivate(r, "evergrande:bid-progress:865", EvergrandeBidMemberProgress{Begin: rules.Begin, Round: round})
			_ = writePrivate(r, "evergrande:holdings:865", EvergrandeHoldings{Begin: rules.Begin, Estates: []EvergrandeHolding{{PurchaseCost: cost}}})
			return r
		}
	}
	return e, initial
}
func TestEvergrandeUnionBidInfoNativeAndBoundaries(t *testing.T) {
	const prefix = "bid-info"
	e, initial := evergrandeBidQueryFixture(t, prefix)
	roles := map[string]*storage.Role{}
	for key, make := range initial {
		roles[key] = make()
	}
	run := func() (any, error) {
		return e.EvergrandeUnionBidInfo(roles[prefix+"/world"], roles[prefix+"/unions"], roles[prefix+"/member-1"], roles)
	}
	before, _ := json.Marshal(roles)
	data, err := run()
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(roles)
	if string(before) != string(after) {
		t.Fatal("query changed role state")
	}
	raw, _ := json.Marshal(data)
	fixture, err := os.ReadFile("../../testdata/evergrande-bid-info.json")
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	json.Unmarshal(raw, &a)
	json.Unmarshal(fixture, &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("native query mismatch", string(raw))
	}
	actor := roles[prefix+"/member-1"]
	actor.Set(5181, e.Sec()+1)
	if _, err = run(); !IsRefusal(err) {
		t.Fatal("future restore timestamp accepted", err)
	}
	actor.Set(5181, e.Sec())
	delete(roles[prefix+"/member-2"].Data, "evergrande:bid-progress:865")
	if _, err = run(); !IsRefusal(err) {
		t.Fatal("unknown round guessed", err)
	}
	roles[prefix+"/member-2"] = initial[prefix+"/member-2"]()
	_ = writePrivate(actor, "evergrande:holdings:865", EvergrandeHoldings{Begin: 1})
	if _, err = run(); !IsRefusal(err) {
		t.Fatal("old assets accepted", err)
	}
	roles[prefix+"/member-1"] = initial[prefix+"/member-1"]()
	delete(roles[prefix+"/world"].Data, "evergrande:bid-query-rules:865")
	if _, err = run(); !IsRefusal(err) {
		t.Fatal("missing allowance guessed", err)
	}
}
func TestEvergrandeUnionBidInfoMySQL(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL config required")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("cannot read isolated config")
	}
	var safe struct {
		Database string `json:"mysql_database"`
		Address  string `json:"mysql_address"`
	}
	if json.Unmarshal(b, &safe) != nil || safe.Database != "multiplayer_verify" || safe.Address != "127.0.0.1:33307" {
		t.Fatal("refusing nonisolated database")
	}
	prefix := fmt.Sprintf("stage2-b-bid-info-%d", time.Now().UnixNano())
	e, initial := evergrandeBidQueryFixture(t, prefix)
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.TransactionMany(initial, func(map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var raw []byte
	roles, err := reopened.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		data, er := e.EvergrandeUnionBidInfo(rs[prefix+"/world"], rs[prefix+"/unions"], rs[prefix+"/member-1"], rs)
		if er != nil {
			return er
		}
		raw, er = json.Marshal(data)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("../../testdata/evergrande-bid-info.json")
	if err != nil {
		t.Fatal(err)
	}
	var a, b1 any
	json.Unmarshal(raw, &a)
	json.Unmarshal(fixture, &b1)
	if !reflect.DeepEqual(a, b1) {
		t.Fatal("persisted query mismatch")
	}
	for id := int64(1); id <= 3; id++ {
		key := fmt.Sprintf("%s/member-%d", prefix, id)
		actual, _ := json.Marshal(roles[key])
		expected, _ := json.Marshal(initial[key]())
		if string(actual) != string(expected) {
			t.Fatal("query mutated persistent assets", id)
		}
	}
	t.Log("isolated MySQL persisted cutoff/member assets/entitlements; reopened native query matches and all three members remain byte-equivalent")
}

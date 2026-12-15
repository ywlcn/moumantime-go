package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strings"
	"testing"
	"time"
)

func TestInventFoundationSecondaryPasswordWarehouseAndSnapshot(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 10000000001, Account: "invent-foundation-fixture", Attributes: map[string]any{}}
	if e.InventPassword(r, "setPassword", strings.Repeat("7", 6), "", false) == nil {
		t.Fatal("locked invention password accepted")
	}
	r.Set(Key(2004, 6400), true)
	if err = e.InventPrepare(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 6333) != 50 || Get(r, 1333) != 1 {
		t.Fatal("initial invention state")
	}
	pw, next := strings.Repeat("7", 6), strings.Repeat("8", 6)
	if e.InventPassword(r, "setPassword", "invalid", "", false) == nil {
		t.Fatal("invalid secondary format accepted")
	}
	if err = e.InventPassword(r, "setPassword", pw, "", false); err != nil {
		t.Fatal(err)
	}
	progress, err := e.inventProgress(r)
	if err != nil || progress.PasswordHash == pw || !strings.HasPrefix(progress.PasswordHash, "$2") {
		t.Fatal("secondary password not hashed")
	}
	if err = e.InventLogin(r); err != nil || Get(r, 22333) != 1 {
		t.Fatal("nonremembered login did not relock", err)
	}
	if e.InventAuthorize(r, "") == nil || e.InventPassword(r, "verifyPassword", next, "", false) == nil {
		t.Fatal("wrong secondary accepted")
	}
	if err = e.InventPassword(r, "verifyPassword", pw, "", true); err != nil {
		t.Fatal(err)
	}
	if err = e.InventLogin(r); err != nil || Get(r, 22333) != 0 {
		t.Fatal("remembered verification lost")
	}
	if err = e.InventPassword(r, "changePassword", pw, next, false); err != nil {
		t.Fatal(err)
	}
	if e.InventPassword(r, "verifyPassword", pw, "", false) == nil {
		t.Fatal("old secondary still valid")
	}
	if err = e.InventPassword(r, "startForceReset", "", "", false); err != nil {
		t.Fatal(err)
	}
	reset := Get(r, 23333)
	if reset != (now.Unix()+259200)*1000 {
		t.Fatal("secondary reset units", reset)
	}
	if err = e.InventPassword(r, "startForceReset", "", "", false); err != nil || Get(r, 23333) != reset {
		t.Fatal("repeated reset extended delay")
	}
	if err = e.InventPassword(r, "cancelForceReset", "", "", false); err != nil || Get(r, 23333) != 0 {
		t.Fatal("reset cancel", err)
	}
	if err = e.InventPassword(r, "startForceReset", "", "", false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(72*time.Hour + time.Second)
	if err = e.InventPrepare(r); err != nil || Get(r, 21333) != 0 || Get(r, 22333) != 0 || Get(r, 23333) != 0 {
		t.Fatal("secondary reset expiry", err)
	}
	if len(cfg.Tables["InventWarehouseExpand"]) == 0 {
		t.Fatal("invention expansion table not loaded")
	}
	r.Set(Key(13005, 101000), 100)
	if err = e.InventExpand(r); err != nil || Get(r, 6333) != 55 || Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("warehouse actual configured debit", err)
	}
	if err = writePrivate(r, InventRecordsKey, map[int64]InventPublic{123: {ID: 123, Tid: 1, State: 1, PropList: []InventProp{}}}); err != nil {
		t.Fatal(err)
	}
	if err = e.InventSetLock(r, 123, true); err != nil {
		t.Fatal(err)
	}
	if e.InventSetLock(r, 999, false) == nil {
		t.Fatal("foreign invention accepted")
	}
	snap, err := e.InventSnapshot(r)
	if err != nil || len(snap.InventList) != 1 || !snap.InventList[0].Locked {
		t.Fatal("invention complete snapshot", err)
	}
	raw, _ := json.Marshal(snap)
	if strings.Contains(string(raw), "password") || strings.Contains(string(raw), pw) || strings.Contains(string(raw), next) {
		t.Fatal("secondary credential leaked into public snapshot")
	}
}

func TestInventProjectRefreshAndNativeBlueprintGrants(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 10000000001, Account: "invent-project-fixture", Attributes: map[string]any{}}
	r.Set(Key(2004, 6400), true)
	if err = e.InventPrepare(r); err != nil {
		t.Fatal(err)
	}
	for day := 0; day < 10; day++ {
		now = now.Add(24 * time.Hour)
		if err = e.InventPrepare(r); err != nil {
			t.Fatal(err)
		}
	}
	snap, err := e.InventSnapshot(r)
	if err != nil || len(snap.ProjectList) != 30 {
		t.Fatal("daily refresh must retain and cap actual projects", err)
	}
	if err = e.InventPrepare(r); err != nil {
		t.Fatal("same-day refresh failed", err)
	}
	for _, p := range snap.ProjectList {
		if p.EndTime != 0 || p.UID <= 0 || p.UID >= 100000 {
			t.Fatal("invalid real project", p)
		}
	}
	a := NewAward()
	pack := cfg.Get("InventProject", snap.ProjectList[0].Tid).N("blueprint_item")
	if err = e.Grant(r, a, pack, 3); err != nil {
		t.Fatal("native type74 source", err)
	}
	var total, first int64
	for _, bp := range cfg.Tables["InventBlueprint"] {
		n := Get(r, Key(14333, bp.N("tid")))
		total += n
		if n > 0 {
			first = bp.N("tid")
		}
	}
	if total != 3 || first == 0 {
		t.Fatal("blueprint pack did not reach authoritative counters", total)
	}
	if Get(r, Key(13005, pack)) != 0 || Get(r, Key(13005, first)) != 0 {
		t.Fatal("blueprint leaked into generic bag counters")
	}
	if err = e.Grant(r, a, first, 2); err != nil {
		t.Fatal("native type75 blueprint source", err)
	}
	if Get(r, Key(14333, first)) < 3 || Get(r, Key(15333, first)) != 0 {
		t.Fatal("ordinary grant fabricated tradeable ownership")
	}
}

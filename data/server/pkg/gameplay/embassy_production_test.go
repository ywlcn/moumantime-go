package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestEmbassyAppointProductionLimitAndRemoval(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 5032), 1)
	r.Set(Key(3020, 401), 1)
	r.Set(Key(2020, 401), 1)
	r.Set(Key(11020, 101), 1)
	var giant int64
	for _, g := range cfg.Tables["Giant"] {
		if g.N("build") == 401 {
			giant = g.N("tid")
			break
		}
	}
	if giant == 0 {
		t.Fatal("no farming envoy")
	}
	owner := &storage.Role{Attributes: map[string]any{}}
	owner.Set(Key(1022, giant), 1)
	owner.Set(Key(2022, giant), 1)
	owner.Set(Key(8022, giant), 101)
	g, err := e.embassyGiant(owner, giant)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := ReadEmbassy(r)
	s.Relations[201] = EmbassyRelation{Peer: 201, Seat: 1, Giant: g}
	s.Unlocked[1] = true
	if err = e.saveEmbassy(r, s); err != nil {
		t.Fatal(err)
	}
	id := 1000000 + giant
	if !IsRefusal(e.Appoint(r, id, 401)) {
		t.Fatal("one relation bypassed envoy limit")
	}
	s.Relations[202] = EmbassyRelation{Peer: 202, Seat: 2, Giant: g}
	s.Unlocked[2] = true
	if err = e.saveEmbassy(r, s); err != nil {
		t.Fatal(err)
	}
	before, err := e.productionProps(r, 401)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Appoint(r, id, 401); err != nil {
		t.Fatal(err)
	}
	after, err := e.productionProps(r, 401)
	if err != nil {
		t.Fatal(err)
	}
	prop := int64(213) // Final production rate, including the envoy's flat/rate tree.
	if after[prop] <= before[prop] {
		t.Fatal("envoy worker bonus", after[prop]-before[prop], g.Work)
	}
	if !IsRefusal(e.Appoint(r, 2000000+giant, 401)) {
		t.Fatal("envoy count limit bypassed")
	}
	if err = e.Appoint(r, id, 0); err != nil {
		t.Fatal(err)
	}
	if err = e.Appoint(r, id, 401); err != nil {
		t.Fatal(err)
	}
	delete(s.Relations, 202)
	if err = e.saveEmbassy(r, s); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(14022, id)) != 0 {
		t.Fatal("reduced relation limit kept envoy assigned")
	}
	after, err = e.productionProps(r, 401)
	if err != nil || after[prop] != before[prop] {
		t.Fatal("removed bonus persisted", err)
	}
}

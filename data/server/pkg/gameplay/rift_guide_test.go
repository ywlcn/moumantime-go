package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestRiftGuideDerivesClientEligibilityWithoutGrantingProgress(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.FixedZone("server", 8*3600))
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	if err = e.Guide(r, 5156); err == nil {
		t.Fatal("locked rift accepted")
	}
	r.Set(Key(2004, 5030), 1)
	now = now.AddDate(0, 0, 3) // Sunday is display-only.
	if err = e.Guide(r, 5156); err == nil {
		t.Fatal("closed day accepted")
	}
	now = now.AddDate(0, 0, -3)
	if err = e.Guide(r, 5156); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(11010, 5156)) != 1 || Get(r, 28073) != 0 || Get(r, 10073) != 0 {
		t.Fatal("guide changed battle state")
	}
	now = now.AddDate(0, 0, 3)
	if err = e.Guide(r, 5156); err != nil {
		t.Fatal("completed guide rejected after day change", err)
	}
}

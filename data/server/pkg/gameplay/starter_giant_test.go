package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestStarterGiantAppointmentReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Transaction("starter-test", func() *storage.Role { return &storage.Role{Account: "starter-test", Attributes: map[string]any{}} }, func(r *storage.Role) error {
		r.Set(5001, 1)
		r.Set(1007, 1)
		r.Set(Key(6011, 1), true)
		if err := e.reconcileStarterGiant(r); err != nil {
			return err
		}
		if Get(r, Key(1022, 102001)) != 0 {
			t.Fatal("granted before warming completion")
		}
		r.Set(Key(6010, 99), 4)
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, Key(1022, 102001)) != 1 || Get(r, Key(2022, 102001)) != 1 {
			t.Fatal("starter missing")
		}
		r.Set(Key(3020, 402), 1)
		r.Set(Key(2020, 402), 1)
		r.Set(Key(11020, 201), 1)
		if err := e.Appoint(r, 102001, 402); err != nil {
			return err
		}
		value, err := e.Value(r, []any{int64(9), []any{int64(1), int64(402)}})
		if err != nil || value != 1 {
			t.Fatalf("appointment not counted: %d %v", value, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_, err = st.Transaction("starter-test", nil, func(r *storage.Role) error {
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, Key(14022, 102001)) != 402 || Get(r, Key(13005, 112001)) != 0 {
			t.Fatal("lost appointment or duplicated fragments")
		}
		delete(r.State, "starter-giant:v1")
		r.Set(Key(2022, 102001), 8)
		if err := e.reconcileStarterGiant(r); err != nil {
			return err
		}
		if Get(r, Key(2022, 102001)) != 8 || Get(r, Key(13005, 112001)) != 0 {
			t.Fatal("existing giant changed")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStarterGiantFollowsReleasedFireStory(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_, err = st.Transaction("fire-flag", func() *storage.Role { return &storage.Role{Account: "fire-flag", Attributes: map[string]any{}} }, func(r *storage.Role) error {
		r.Set(5001, 1)
		r.Set(1014, true)
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, Key(1022, 102001)) != 0 {
			t.Fatal("granted before warming completion")
		}
		r.Set(Key(6010, 99), 4)
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, Key(1022, 102001)) != 1 || Get(r, Key(2022, 102001)) != 1 || Get(r, Key(6011, 1)) != 0 {
			t.Fatal("starter missing or time task claimed")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

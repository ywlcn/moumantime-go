package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestInitialNamePersistence(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for _, old := range []string{"", "本地族长", "自取名字"} {
		for _, sex := range []int64{1, 2} {
			dir := t.TempDir()
			s, err := storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			init := func() *storage.Role {
				return &storage.Role{Account: "name-test", Attributes: map[string]any{"7001": old, "9003": sex, "28001": "zh_cn"}}
			}
			r, err := s.Transaction("name-test", init, e.reconcileInitialName)
			if err != nil {
				t.Fatal(err)
			}
			name := r.Attributes["7001"].(string)
			if old == "自取名字" {
				if name != old {
					t.Fatal("custom name replaced")
				}
			} else {
				row := cfg.Get("NameLib", 1)
				key := "male"
				if sex == 2 {
					key = "female"
				}
				valid := false
				for _, first := range row.A("first_name") {
					for _, last := range row.A(key) {
						if first.(string)+last.(string) == name {
							valid = true
						}
					}
				}
				if !valid {
					t.Fatal("name not from client configuration", name)
				}
			}
			s.Close()
			s, err = storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			r, err = s.Transaction("name-test", init, e.reconcileInitialName)
			if err != nil || r.Attributes["7001"] != name {
				t.Fatal("relogin changed name", err)
			}
			s.Close()
		}
	}
}

package gameconfig

import (
	"reflect"
	"sync"
	"testing"
)

func TestBuildLevelIndexPreservesLookup(t *testing.T) {
	c, err := Load("data")
	if err != nil {
		t.Fatal(err)
	}
	// Compare every distinct key with the original linear first-match behavior.
	expected := map[[2]int64]Row{}
	for _, row := range c.Tables["BuildLv"] {
		key := [2]int64{row.N("$build"), row.N("lv")}
		if _, ok := expected[key]; !ok {
			expected[key] = row
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for key, row := range expected {
				if !reflect.DeepEqual(c.BuildLevel(key[0], key[1]), row) {
					t.Error("lookup changed", key)
					return
				}
			}
			if c.BuildLevel(-1, -1) != nil {
				t.Error("unknown key matched")
			}
		}()
	}
	wg.Wait()
}

func TestBuildLevelFirstMatchAndRowIdentity(t *testing.T) {
	first := Row{"$build": int64(4), "lv": int64(2), "value": int64(3)}
	c := &Catalog{Tables: map[string][]Row{"BuildLv": {first, {"$build": int64(4), "lv": int64(2), "value": int64(9)}}}}
	if c.BuildLevel(4, 2).N("value") != 3 {
		t.Fatal("fallback changed")
	}
	c.indexBuildLevels()
	first["value"] = int64(7)
	if c.BuildLevel(4, 2).N("value") != 7 {
		t.Fatal("index copied or selected later row")
	}
}

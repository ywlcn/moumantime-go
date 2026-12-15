package gameconfig

import (
	"reflect"
	"testing"
)

func TestCarLevelIndexMatchesFirstRowAndMissing(t *testing.T) {
	c, err := Load("data")
	if err != nil {
		t.Fatal(err)
	}
	first := map[[2]int64]Row{}
	for _, row := range c.Tables["CarStarLevel"] {
		key := [2]int64{row.N("star"), row.N("level")}
		if _, ok := first[key]; !ok {
			first[key] = row
		}
		if !reflect.DeepEqual(c.CarLevel(key[0], key[1]), first[key]) {
			t.Fatal("lookup changed", key)
		}
	}
	if c.CarLevel(-1, -1) != nil {
		t.Fatal("missing row synthesized")
	}
	a := Row{"star": int64(1), "level": int64(2), "tid": int64(10)}
	b := Row{"star": int64(1), "level": int64(2), "tid": int64(20)}
	fixture := &Catalog{Tables: map[string][]Row{"CarStarLevel": {a, b}}}
	if fixture.CarLevel(1, 2).N("tid") != 10 {
		t.Fatal("fallback changed")
	}
	fixture.indexCarLevels()
	if fixture.CarLevel(1, 2).N("tid") != 10 {
		t.Fatal("first match changed")
	}
}

var carLevelSink Row

func BenchmarkCarLevelLookup(b *testing.B) {
	c, err := Load("data")
	if err != nil {
		b.Fatal(err)
	}
	for _, name := range []string{"linear", "indexed"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if name == "indexed" {
					carLevelSink = c.CarLevel(0, 0)
					continue
				}
				carLevelSink = nil
				for _, row := range c.Tables["CarStarLevel"] {
					if row.N("star") == 0 && row.N("level") == 0 {
						carLevelSink = row
						break
					}
				}
			}
		})
	}
}

package gameconfig

import "testing"

func TestRecoveredIndexes(t *testing.T) {
	c, err := Load("data")
	if err != nil {
		t.Fatal(err)
	}
	if c.Get("BuildLv", 1).N("$build") != 301 {
		t.Fatal("missing original building index")
	}
	if c.Get("Leader", 1).N("collect_rate") != 1 {
		t.Fatal("wrong starter collection value")
	}
}

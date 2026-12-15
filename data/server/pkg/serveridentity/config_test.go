package serveridentity

import (
	"reflect"
	"testing"
)

func TestDefaultsAndOwnedServerList(t *testing.T) {
	zero := Config{}
	if zero.ServerID() != 1 || zero.GroupID() != 1 || !reflect.DeepEqual(zero.ServerList(), []int64{1}) {
		t.Fatal("default changed")
	}
	list := []int64{7, 8}
	c, err := New(7, 9, list)
	if err != nil {
		t.Fatal(err)
	}
	list[0] = 999
	got := c.ServerList()
	got[0] = 999
	if c.ServerID() != 7 || c.GroupID() != 9 || !reflect.DeepEqual(c.ServerList(), []int64{7, 8}) {
		t.Fatal("identity mutated")
	}
	c, err = Parse(7, 9, "")
	if err != nil || !reflect.DeepEqual(c.ServerList(), []int64{7}) {
		t.Fatal(c, err)
	}
}

func TestRejectInvalidDeploymentIdentity(t *testing.T) {
	for _, tc := range []struct {
		s, g int64
		l    string
	}{{0, 1, ""}, {1, -1, ""}, {2147483648, 1, ""}, {7, 9, "8"}, {7, 9, "7,7"}, {7, 9, "7,0"}, {7, 9, "7,"}, {7, 9, "7,x"}} {
		if _, err := Parse(tc.s, tc.g, tc.l); err == nil {
			t.Fatalf("accepted invalid %+v", tc)
		}
	}
}

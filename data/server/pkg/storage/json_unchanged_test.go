package storage

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestEqualJSONStatePrecisionAndShape(t *testing.T) {
	for _, tc := range []struct {
		a, b  string
		equal bool
	}{
		{`{"nested":{"long":9223372036854775807,"a":[1,2]}}`, `{"nested":{"a":[1,2],"long":9223372036854775807}}`, true},
		{`{"n":9007199254740992}`, `{"n":9007199254740993}`, false},
		{`{"a":[1,2]}`, `{"a":[2,1]}`, false},
		{`{"a":null}`, `{}`, false},
		{`{"a":1}`, `{"a":1.0}`, false},
		{`{"a":1}`, `{"a":"1"}`, false},
		{`{"Score":1,"score":2}`, `{"score":2,"Score":1}`, false},
		{`{"nested":{"Σ":1,"ς":2}}`, `{"nested":{"ς":2,"Σ":1}}`, false},
	} {
		got, err := equalJSONState([]byte(tc.a), []byte(tc.b))
		if err != nil || got != tc.equal {
			t.Fatalf("%s vs %s got %v err %v", tc.a, tc.b, got, err)
		}
	}
	if _, err := equalJSONState([]byte(`{}`), []byte(`{} {}`)); err == nil {
		t.Fatal("accepted trailing JSON")
	}
}

func TestTransactionIfChangedRawObjectOrder(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := func() *Role {
		return &Role{ID: 1, Account: "raw-order", Attributes: map[string]any{}, Data: map[string]json.RawMessage{"private": json.RawMessage(`{"longfield":9223372036854775807,"a":1}`)}}
	}
	if _, err = s.TransactionIfChanged("raw-order", init, func(*Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(1234567890, 0)
	if err = os.Chtimes(s.file("raw-order"), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if _, err = s.TransactionIfChanged("raw-order", init, func(r *Role) error {
		r.Data["private"] = json.RawMessage(`{"a":1,"longfield":9223372036854775807}`)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.file("raw-order"))
	if err != nil || !info.ModTime().Equal(stamp) {
		t.Fatalf("equivalent raw object rewrote file %v %v", info, err)
	}
	if _, err = s.TransactionIfChanged("raw-order", init, func(r *Role) error {
		r.Data["private"] = json.RawMessage(`{"a":1,"longfield":9223372036854775806}`)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(s.file("raw-order"))
	if err != nil || info.ModTime().Equal(stamp) {
		t.Fatal("large integer change swallowed", err)
	}
}

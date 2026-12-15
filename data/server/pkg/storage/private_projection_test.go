package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPrivateProjectionCommittedReadOnly(t *testing.T) {
	dir := t.TempDir()
	open := func() *Store {
		var s *Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = OpenConfig(cfg)
		} else {
			s, err = New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	account := fmt.Sprintf("private-projection-%d", time.Now().UnixNano())
	key := "mailbox.\"quoted\\key[0]\n中文"
	if r, err := b.LoadPrivateData(account, key); err != nil || r != nil {
		t.Fatal("missing role was created", r, err)
	}
	if a.db != nil {
		var count int
		if err := a.db.QueryRow("SELECT COUNT(*) FROM roles WHERE account_key=?", accountKey(account)).Scan(&count); err != nil || count != 0 {
			t.Fatal("read inserted a database row", count, err)
		}
	} else if _, err := os.Stat(a.file(account)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("read created a file", err)
	}
	init := func() *Role {
		return &Role{ID: time.Now().UnixMilli()*100 + 73, Account: account, Attributes: map[string]any{"unrelated": strings.Repeat("x", 32768)}, State: map[string]int64{"unrelated": 9}, Data: map[string]json.RawMessage{key: json.RawMessage(`{"sequence":1}`), "unrelated": json.RawMessage(`{"secret":"not projected"}`)}}
	}
	saved, err := a.Transaction(account, init, func(*Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	var version int64
	var before []byte
	stamp := time.Unix(1234567890, 0)
	if a.db != nil {
		if err = a.db.QueryRow("SELECT version FROM roles WHERE account_key=?", accountKey(account)).Scan(&version); err != nil {
			t.Fatal(err)
		}
	} else {
		before, err = os.ReadFile(a.file(account))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Chtimes(a.file(account), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		r, er := b.LoadPrivateData(account, key)
		if er != nil || r == nil || r.Account != account || r.ID != saved.ID || len(r.Data) != 1 || r.Attributes != nil || r.State != nil {
			t.Fatal("projection leaked fields or lost identity", r, er)
		}
		var value map[string]int64
		if er = json.Unmarshal(r.Data[key], &value); er != nil || value["sequence"] != 1 {
			t.Fatal("escaped key did not read exact value", string(r.Data[key]), er)
		}
		r.Data[key][0] = '!'
	}
	missing, err := b.LoadPrivateData(account, "absent")
	if err != nil || missing == nil || len(missing.Data) != 0 {
		t.Fatal("missing key changed role existence", missing, err)
	}
	if a.db != nil {
		var after int64
		if err = a.db.QueryRow("SELECT version FROM roles WHERE account_key=?", accountKey(account)).Scan(&after); err != nil || after != version {
			t.Fatal("projection changed SQL version", version, after, err)
		}
	} else {
		after, er := os.ReadFile(a.file(account))
		info, statErr := os.Stat(a.file(account))
		if er != nil || statErr != nil || string(after) != string(before) || !info.ModTime().Equal(stamp) {
			t.Fatal("projection rewrote JSON role", er, statErr)
		}
	}
	rollback := errors.New("projection rollback")
	_, err = a.Transaction(account, init, func(r *Role) error { r.Data[key] = json.RawMessage(`{"sequence":99}`); return rollback })
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	r, err := b.LoadPrivateData(account, key)
	if err != nil || !strings.Contains(string(r.Data[key]), "1") {
		t.Fatal("rollback became visible", r, err)
	}
	_, err = a.Transaction(account, init, func(r *Role) error { r.Data[key] = json.RawMessage(`{"sequence":2}`); return nil })
	if err != nil {
		t.Fatal(err)
	}
	r, err = b.LoadPrivateData(account, key)
	var current map[string]int64
	if err != nil || json.Unmarshal(r.Data[key], &current) != nil || current["sequence"] != 2 {
		t.Fatal("cross-store committed update hidden", r, err)
	}
	a.Close()
	b.Close()
	reopened := open()
	defer reopened.Close()
	r, err = reopened.LoadPrivateData(account, key)
	if err != nil || json.Unmarshal(r.Data[key], &current) != nil || current["sequence"] != 2 {
		t.Fatal("reopen lost private data", r, err)
	}
}

type privateProjectionSQL struct {
	poolTestConn
	query   string
	args    []driver.NamedValue
	owner   string
	value   driver.Value
	missing bool
}

func (c *privateProjectionSQL) Connect(context.Context) (driver.Conn, error) { return c, nil }
func (c *privateProjectionSQL) Driver() driver.Driver                        { return poolTestDriver{} }
func (c *privateProjectionSQL) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.query, c.args = query, append([]driver.NamedValue(nil), args...)
	return &privateProjectionRows{owner: c.owner, value: c.value, done: c.missing}, nil
}

type privateProjectionRows struct {
	owner string
	value driver.Value
	done  bool
}

func (*privateProjectionRows) Columns() []string { return []string{"role_id", "account", "data"} }
func (*privateProjectionRows) Close() error      { return nil }
func (r *privateProjectionRows) Next(values []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	copy(values, []driver.Value{int64(7), r.owner, r.value})
	return nil
}

func TestPrivateProjectionSQLNarrowAndOwnership(t *testing.T) {
	c := &privateProjectionSQL{owner: "owner", value: []byte(`{"value":1}`)}
	db := sql.OpenDB(c)
	defer db.Close()
	s := &Store{db: db}
	key := "key.\"\\[0]\n"
	r, err := s.LoadPrivateData("owner", key)
	if err != nil || r == nil || r.ID != 7 || len(r.Data) != 1 {
		t.Fatal(r, err)
	}
	quoted, _ := json.Marshal(key)
	if c.query != "SELECT role_id, JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')), JSON_EXTRACT(payload, ?) FROM roles WHERE account_key=?" || len(c.args) != 2 || c.args[0].Value != "$.data."+string(quoted) || c.args[1].Value != accountKey("owner") {
		t.Fatal("query was not bounded/parameterized", c.query, c.args)
	}
	c.value = nil
	r, err = s.LoadPrivateData("owner", key)
	if err != nil || r == nil || len(r.Data) != 0 {
		t.Fatal("missing value", r, err)
	}
	c.value = []byte("null")
	r, err = s.LoadPrivateData("owner", key)
	if err != nil || r == nil || string(r.Data[key]) != "null" {
		t.Fatal("JSON null was lost", r, err)
	}
	c.owner = "other"
	if r, err = s.LoadPrivateData("owner", key); err == nil || r != nil {
		t.Fatal("ownership mismatch exposed data", r, err)
	}
	c.missing = true
	if r, err = s.LoadPrivateData("owner", key); err != nil || r != nil {
		t.Fatal("missing row", r, err)
	}
}

func TestPrivateProjectionJSONOwnership(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = os.WriteFile(s.file("owner"), []byte(`{"id":1,"account":"other","data":{"mailbox":{"value":1}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if r, err := s.LoadPrivateData("owner", "mailbox"); err == nil || r != nil {
		t.Fatal("ownership mismatch exposed data", r, err)
	}
	s.Close()
	if r, err := s.LoadPrivateData("owner", "mailbox"); err == nil || r != nil {
		t.Fatal("closed storage read", r, err)
	}
}

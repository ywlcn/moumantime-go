package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type displayProjectionSQL struct {
	poolTestConn
	calls int
	query string
	args  []driver.NamedValue
}

func (c *displayProjectionSQL) Connect(context.Context) (driver.Conn, error) { return c, nil }
func (c *displayProjectionSQL) Driver() driver.Driver                        { return poolTestDriver{} }
func (c *displayProjectionSQL) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	c.calls++
	c.query = q
	c.args = append([]driver.NamedValue{}, args...)
	return &displayProjectionSQLRows{}, nil
}

type displayProjectionSQLRows struct{ done bool }

func (*displayProjectionSQLRows) Columns() []string {
	return []string{"id", "account", "attributes", "state", "data"}
}
func (*displayProjectionSQLRows) Close() error { return nil }
func (r *displayProjectionSQLRows) Next(values []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	copy(values, []driver.Value{int64(1), "player", []byte(`{"score":3}`), []byte(`{}`), []byte(`{}`)})
	return nil
}

func TestDisplayProjectionUsesNarrowSQL(t *testing.T) {
	c := &displayProjectionSQL{}
	db := sql.OpenDB(c)
	defer db.Close()
	s := &Store{db: db}
	for i := 0; i < 2; i++ {
		rows, err := s.DisplayRankingProjection(RankingProjection{Attributes: []string{"score", "score"}})
		if err != nil || rows[0].Attributes["score"] != float64(3) {
			t.Fatal(err)
		}
	}
	if c.calls != 1 || !strings.Contains(c.query, "JSON_OBJECT(?, JSON_EXTRACT(payload, ?))") || strings.Contains(c.query, "SELECT payload") || len(c.args) != 2 {
		t.Fatalf("not a single narrow fill: calls=%d query=%s args=%d", c.calls, c.query, len(c.args))
	}
}

func TestDisplayProjectionNormalizedSingleFill(t *testing.T) {
	s := displayRankFixture(t, 2)
	var calls atomic.Int64
	load := func(p RankingProjection) ([]*Role, error) {
		calls.Add(1)
		if !reflect.DeepEqual(p.Attributes, []string{"nested", "score"}) {
			return nil, fmt.Errorf("not normalized: %+v", p)
		}
		return s.FreshRankingProjection(p)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			keys := []string{"score", "nested", "score"}
			if i%2 == 0 {
				keys = []string{"nested", "score"}
			}
			r, err := s.displayRankingProjection(RankingProjection{Attributes: keys, State: []string{"period"}, Data: []string{"activity"}}, load)
			if err != nil {
				t.Error(err)
				return
			}
			r[0].Attributes["nested"].(map[string]any)["rows"].([]any)[0] = 99
			r[0].State["period"] = 99
			r[0].Data["activity"][0] = '!'
		}(i)
	}
	close(start)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal("fills", calls.Load())
	}
	r, err := s.displayRankingProjection(RankingProjection{Attributes: []string{"nested", "score"}, State: []string{"period"}, Data: []string{"activity"}}, load)
	if err != nil || r[0].Attributes["nested"].(map[string]any)["rows"].([]any)[0] != float64(1) || r[0].State["period"] != 1 || r[0].Data["activity"][0] != '{' {
		t.Fatal("cached projection mutated", err)
	}
	p := RankingProjection{Attributes: []string{"b", "a", "b"}}
	n, key := normalizedDisplayProjection(p)
	if !reflect.DeepEqual(p.Attributes, []string{"b", "a", "b"}) || !reflect.DeepEqual(n.Attributes, []string{"a", "b"}) {
		t.Fatal("normalization mutates input")
	}
	_, different := normalizedDisplayProjection(RankingProjection{State: []string{"a", "b"}})
	if key == different {
		t.Fatal("projection sections collided")
	}
}

func TestDisplayProjectionExpiryErrorAndSeparateAPI(t *testing.T) {
	s := displayRankFixture(t, 1)
	if _, err := s.DisplayRankingRoles(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Transaction("rank-0", nil, func(r *Role) error { r.Attributes["score"] = 7; return nil }); err != nil {
		t.Fatal(err)
	}
	p := RankingProjection{Attributes: []string{"score"}}
	r, err := s.DisplayRankingProjection(p)
	if err != nil || r[0].Attributes["score"] != float64(7) {
		t.Fatal("projection reused full-role stale cache", err)
	}
	if _, err := s.Transaction("rank-0", nil, func(r *Role) error { r.Attributes["score"] = 8; return nil }); err != nil {
		t.Fatal(err)
	}
	r, _ = s.DisplayRankingProjection(p)
	fresh, err := s.FreshRankingProjection(p)
	if err != nil || r[0].Attributes["score"] != float64(7) || fresh[0].Attributes["score"] != float64(8) {
		t.Fatal("fresh query became TTL cached", err)
	}
	_, key := normalizedDisplayProjection(p)
	s.displayRankMu.Lock()
	s.displayProjections[key].snapshot.expires = time.Now().Add(-time.Second)
	s.displayRankMu.Unlock()
	failure := errors.New("load failed")
	if r, err = s.displayRankingProjection(p, func(RankingProjection) ([]*Role, error) { return nil, failure }); !errors.Is(err, failure) || r != nil {
		t.Fatal("failed refresh hidden", err)
	}
	if len(s.displayProjections) != 0 {
		t.Fatal("failed fill retained cache or flight")
	}
	r, err = s.DisplayRankingProjection(p)
	if err != nil || r[0].Attributes["score"] != float64(8) {
		t.Fatal("refresh after error failed", err)
	}
}

func TestDisplayProjectionBoundedCacheAndFlights(t *testing.T) {
	s := &Store{}
	load := func(RankingProjection) ([]*Role, error) { return []*Role{}, nil }
	for i := 0; i < displayProjectionLimit+20; i++ {
		if _, err := s.displayRankingProjection(RankingProjection{Attributes: []string{fmt.Sprint(i)}}, load); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			// Windows clock resolution can give quick fills identical timestamps.
			_, key := normalizedDisplayProjection(RankingProjection{Attributes: []string{"0"}})
			s.displayProjections[key].snapshot.expires = time.Now().Add(time.Second)
		}
	}
	if len(s.displayProjections) != displayProjectionLimit {
		t.Fatal("cache not bounded")
	}
	_, first := normalizedDisplayProjection(RankingProjection{Attributes: []string{"0"}})
	if s.displayProjections[first] != nil {
		t.Fatal("oldest entry not evicted")
	}
	_, expired := normalizedDisplayProjection(RankingProjection{Attributes: []string{fmt.Sprint(displayProjectionLimit + 19)}})
	s.displayProjections[expired].snapshot.expires = time.Now().Add(-time.Hour)
	s.displayRankingProjection(RankingProjection{Attributes: []string{"new"}}, load)
	if s.displayProjections[expired] != nil {
		t.Fatal("expired entry not evicted first")
	}

	s = &Store{}
	started := make(chan struct{}, displayProjectionLimit+1)
	release := make(chan struct{})
	blocking := func(RankingProjection) ([]*Role, error) { started <- struct{}{}; <-release; return []*Role{}, nil }
	var wg sync.WaitGroup
	for i := 0; i < displayProjectionLimit; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s.displayRankingProjection(RankingProjection{Attributes: []string{fmt.Sprint(i)}}, blocking)
		}(i)
	}
	for i := 0; i < displayProjectionLimit; i++ {
		<-started
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.displayRankingProjection(RankingProjection{Attributes: []string{"overflow"}}, blocking)
	}()
	select {
	case <-started:
		close(release)
		wg.Wait()
		t.Fatal("active fills exceeded limit")
	case <-time.After(20 * time.Millisecond):
	}
	s.displayRankMu.Lock()
	n := len(s.displayProjections)
	s.displayRankMu.Unlock()
	close(release)
	wg.Wait()
	if n != displayProjectionLimit || len(s.displayProjections) != displayProjectionLimit {
		t.Fatal("active cache exceeds bound")
	}
}

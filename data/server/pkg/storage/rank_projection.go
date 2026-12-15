package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// RankingProjection reads fresh committed fields only. SQL evaluates JSON paths
// in the database; large unrelated bags, histories and battle ledgers never
// cross the connection. This is not a cache or an indexed rank query.
type RankingProjection struct {
	Attributes []string
	State      []string
	Data       []string
}

func (s *Store) FreshRankingProjection(p RankingProjection) ([]*Role, error) {
	return s.freshRankingProjection(p, nil, "", nil)
}

func (s *Store) freshRankingProjection(p RankingProjection, filter func(*Role) bool, where string, whereArgs []any) ([]*Role, error) {
	if s.db == nil {
		rows, err := s.RankingRoles()
		if err != nil {
			return nil, err
		}
		selected := make([]*Role, 0, len(rows))
		for _, r := range rows {
			if filter != nil && !filter(r) {
				continue
			}
			a := map[string]any{}
			for _, k := range p.Attributes {
				if v, ok := r.Attributes[k]; ok {
					a[k] = v
				}
			}
			st := map[string]int64{}
			for _, k := range p.State {
				if v, ok := r.State[k]; ok {
					st[k] = v
				}
			}
			d := map[string]json.RawMessage{}
			for _, k := range p.Data {
				if v, ok := r.Data[k]; ok {
					d[k] = v
				}
			}
			r.Attributes, r.State, r.Data = a, st, d
			selected = append(selected, r)
		}
		return selected, nil
	}
	args := []any{}
	object := func(section string, keys []string) string {
		parts := []string{}
		for _, k := range keys {
			encoded, _ := json.Marshal(k)
			parts = append(parts, "?, JSON_EXTRACT(payload, ?)")
			args = append(args, k, "$."+section+"."+string(encoded))
		}
		return "JSON_OBJECT(" + strings.Join(parts, ",") + ")"
	}
	attrs, states, data := object("attributes", p.Attributes), object("state", p.State), object("data", p.Data)
	query := "SELECT role_id, JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')), " + attrs + ", " + states + ", " + data + " FROM roles WHERE role_id > 0"
	query += where
	args = append(args, whereArgs...)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Role{}
	for rows.Next() {
		r := &Role{}
		var a, st, d []byte
		if err = rows.Scan(&r.ID, &r.Account, &a, &st, &d); err != nil {
			return nil, err
		}
		if r.Account == "" || strings.HasPrefix(r.Account, "\x00") {
			continue
		}
		if err = json.Unmarshal(a, &r.Attributes); err != nil {
			return nil, err
		}
		// Absent JSON members appear as SQL JSON null; omit them to retain the
		// same missing-member semantics as the file backend.
		for k, v := range r.Attributes {
			if v == nil {
				delete(r.Attributes, k)
			}
		}
		var rawState map[string]*int64
		if err = json.Unmarshal(st, &rawState); err != nil {
			return nil, fmt.Errorf("rank state: %w", err)
		}
		r.State = map[string]int64{}
		for k, v := range rawState {
			if v != nil {
				r.State[k] = *v
			}
		}
		if err = json.Unmarshal(d, &r.Data); err != nil {
			return nil, err
		}
		for k, v := range r.Data {
			if string(v) == "null" {
				delete(r.Data, k)
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

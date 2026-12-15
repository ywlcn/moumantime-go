package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type rankFact struct {
	Kind                                            string
	RoleID, Server, Period, Union, Score, SortScore int64
	Eligible                                        bool
	Payload                                         string
}

func rankFactNumber(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case bool:
		if n {
			return 1
		}
	case int32:
		return int64(n)
	case uint64:
		if n <= math.MaxInt64 {
			return int64(n)
		}
	case uint32:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

func extractRankingFacts(r *Role, config *RankingFactConfig) (map[string]rankFact, error) {
	out := map[string]rankFact{}
	if r == nil || r.ID <= 0 || r.Account == "" || strings.HasPrefix(r.Account, "\x00") {
		return out, nil
	}
	server := rankFactNumber(r.Attributes["1061"])
	partial := func() *Role {
		return &Role{ID: r.ID, Account: r.Account, Attributes: map[string]any{"1061": server, "7001": r.Attributes["7001"]}}
	}
	add := func(kind string, period, union, score int64, eligible, ascending bool, p *Role) error {
		sortScore := score
		if !ascending {
			if score == math.MinInt64 {
				return fmt.Errorf("invalid ranking score")
			}
			sortScore = -score
		}
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		out[kind] = rankFact{kind, r.ID, server, period, union, score, sortScore, eligible, string(b)}
		return nil
	}
	for key, raw := range r.Data {
		activity := strings.HasPrefix(key, "activity:")
		if activity {
			if id, err := strconv.ParseInt(strings.TrimPrefix(key, "activity:"), 10, 64); err != nil || id <= 0 {
				continue
			}
		}
		if !activity && key != "joy-life:practice:v1" && key != "son-of-gods:v1" && key != "rocket-qualification:v1" && key != "rocket-explore-rank:v1" {
			continue
		}
		var fields struct {
			Period, Union, Score, Current int64
			Joined                        bool
			Scores                        map[int64]int64
		}
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, fmt.Errorf("rank fact %s: %w", key, err)
		}
		p := partial()
		// Native MySQL JSON can reorder object keys and whitespace. Canonical
		// source JSON prevents an unchanged logical record from becoming an
		// upsert on every role transaction after reading it back.
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var source any
		if err := decoder.Decode(&source); err != nil {
			return nil, err
		}
		canonical, err := json.Marshal(source)
		if err != nil {
			return nil, err
		}
		p.Data = map[string]json.RawMessage{key: canonical}
		eligible := fields.Period > 0
		if activity {
			eligible = fields.Joined
		} else {
			for _, attr := range []string{"515002004", "803402004"} {
				if v, ok := r.Attributes[attr]; ok {
					p.Attributes[attr] = v
				}
			}
			if key == "joy-life:practice:v1" {
				eligible = eligible && rankFactNumber(r.Attributes["515002004"]) > 0
			}
			if strings.HasPrefix(key, "rocket-") {
				eligible = eligible && rankFactNumber(r.Attributes["803402004"]) > 0
			}
			if key == "son-of-gods:v1" {
				fields.Score = fields.Scores[fields.Current]
			}
		}
		if err := add(key, fields.Period, fields.Union, fields.Score, eligible, false, p); err != nil {
			return nil, err
		}
	}
	for key, value := range r.Attributes {
		n, err := strconv.ParseInt(key, 10, 64)
		if err != nil || n%100000 != 6007 || n/100000 <= 0 {
			continue
		}
		age := n / 100000
		arrived := rankFactNumber(value)
		unlock := strconv.FormatInt(age*100000+2007, 10)
		if arrived <= 0 || rankFactNumber(r.Attributes[unlock]) == 0 {
			continue
		}
		p := partial()
		p.Attributes[key] = value
		p.Attributes[unlock] = r.Attributes[unlock]
		if err := add(fmt.Sprintf("age:%d", age), 0, 0, arrived, true, true, p); err != nil {
			return nil, err
		}
	}
	if rankFactNumber(r.Attributes["500702004"]) > 0 {
		p := partial()
		p.Attributes["500702004"] = r.Attributes["500702004"]
		if err := add("res-rush:eligible", 0, 0, 0, true, true, p); err != nil {
			return nil, err
		}
	}
	if config == nil {
		return out, nil
	}
	for _, spec := range config.Ranks {
		if spec.ID == 107 || spec.ID == 109 {
			continue
		}
		p := partial()
		score := rankFactNumber(r.Attributes[strconv.FormatInt(spec.Attribute, 10)])
		for _, id := range []int64{spec.Attribute, spec.InitialAttribute} {
			if id != 0 {
				key := strconv.FormatInt(id, 10)
				p.Attributes[key] = r.Attributes[key]
			}
		}
		if spec.InitialAttribute != 0 {
			score = max(0, score-rankFactNumber(r.Attributes[strconv.FormatInt(spec.InitialAttribute, 10)]))
		}
		period := int64(0)
		if spec.ID == 115 {
			period = r.State["union-boss:day"]
			p.State = map[string]int64{"union-boss:day": period}
		}
		if spec.ID == 1701 {
			period = r.State["horse:activity-week"]
			score = r.State["horse:activity-score"]
			p.State = map[string]int64{"horse:activity-week": period, "horse:activity-score": score}
		}
		if score <= 0 || score < spec.Minimum {
			continue
		}
		if err := add(fmt.Sprintf("rank:%d", spec.ID), period, 0, score, true, spec.Ascending, p); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func rankingFactsDelta(before, after map[string]rankFact) ([]string, []rankFact) {
	removed := []string{}
	changed := []rankFact{}
	for kind := range before {
		if _, ok := after[kind]; !ok {
			removed = append(removed, kind)
		}
	}
	for kind, fact := range after {
		if old, ok := before[kind]; !ok || old != fact {
			changed = append(changed, fact)
		}
	}
	return removed, changed
}

package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"shiguang/game/message"
	"shiguang/proto"
)

const maxMonitorRoutes = 4096

// TrafficMonitor contains only minute counters. Connection state is owned by
// the WebSocket reader; the ticker never reads mutable Session fields.
type TrafficMonitor struct {
	mu                                                      sync.Mutex
	logger                                                  *log.Logger
	now                                                     func() time.Time
	nextID, online, requests, heartbeats, heartbeatFailures uint64
	routes, failures                                        map[string]uint64
	failureReasons                                          map[string]string
	warned                                                  map[string]struct{}
	since                                                   time.Time
}
type routeCount struct {
	Protocol string `json:"protocol"`
	Count    uint64 `json:"count"`
	Reason   string `json:"last_reason,omitempty"`
}
type connectionTraffic struct {
	monitor                   *TrafficMonitor
	session                   *message.Session
	id                        uint64
	ip, username, roleAccount string
	second                    int64
	count, heartbeats         uint64
	routes, streaks           map[string]uint64
	lastRateWarning           time.Time
}

func NewTrafficMonitor(logger *log.Logger) *TrafficMonitor {
	if logger == nil {
		logger = log.Default()
	}
	return &TrafficMonitor{logger: logger, now: time.Now, routes: map[string]uint64{}, failures: map[string]uint64{}, failureReasons: map[string]string{}, warned: map[string]struct{}{}, since: time.Now()}
}
func (m *TrafficMonitor) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case now := <-ticker.C:
			m.flush(now)
		case <-ctx.Done():
			return
		}
	}
}
func (m *TrafficMonitor) connect(s *message.Session, ip, username, account string) *connectionTraffic {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	m.nextID++
	id := m.nextID
	m.online++
	m.mu.Unlock()
	return &connectionTraffic{monitor: m, session: s, id: id, ip: ip, username: username, roleAccount: account, routes: map[string]uint64{}, streaks: map[string]uint64{}}
}
func (c *connectionTraffic) close() {
	if c != nil {
		c.monitor.mu.Lock()
		c.monitor.online--
		c.monitor.mu.Unlock()
	}
}
func bounded(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	r := []rune(s)
	if len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}
func countKey(counts map[string]uint64, key string) string {
	if _, ok := counts[key]; !ok && len(counts) >= maxMonitorRoutes {
		return "<other>"
	}
	return key
}
func top(counts map[string]uint64, n int) []routeCount {
	out := make([]routeCount, 0, len(counts))
	for k, v := range counts {
		out = append(out, routeCount{Protocol: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Protocol < out[j].Protocol
		}
		return out[i].Count > out[j].Count
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}
func (m *TrafficMonitor) emit(fields map[string]any) {
	b, _ := json.Marshal(fields)
	m.logger.Printf("gateway_monitor %s", b)
}
func (c *connectionTraffic) warning(now time.Time, event string) map[string]any {
	account := c.session.Account
	if c.roleAccount != "" && c.roleAccount == account && c.username != "" {
		account = c.username
	}
	c.monitor.mu.Lock()
	if c.session.Account != "" {
		c.monitor.warned[c.session.Account] = struct{}{}
	}
	c.monitor.mu.Unlock()
	return map[string]any{"level": "WARN", "event": event, "time": now.Format(time.RFC3339Nano), "connection_id": c.id, "account": bounded(account, 128), "role_id": c.session.RoleID, "ip": c.ip}
}

// One wall-clock second bucket, excluding heartbeats. Warn at request 21 with
// counts observed so far; a connection can emit only one rate warning per 60s.
func (c *connectionTraffic) request(route string, heartbeat bool) {
	if c == nil {
		return
	}
	m := c.monitor
	now := m.now()
	if c.second != now.Unix() {
		c.second = now.Unix()
		c.count = 0
		c.heartbeats = 0
		clear(c.routes)
	}
	m.mu.Lock()
	if heartbeat {
		m.heartbeats++
		c.heartbeats++
	} else {
		m.requests++
		m.routes[countKey(m.routes, route)]++
		c.count++
		c.routes[countKey(c.routes, route)]++
	}
	m.mu.Unlock()
	if !heartbeat && c.count > 20 && (c.lastRateWarning.IsZero() || now.Sub(c.lastRateWarning) >= time.Minute) {
		c.lastRateWarning = now
		fields := c.warning(now, "request_rate")
		fields["second"] = c.second
		fields["requests"] = c.count
		fields["heartbeats"] = c.heartbeats
		fields["top_protocols"] = top(c.routes, 3)
		m.emit(fields)
	}
}

// Other protocols and heartbeats do not reset a route's consecutive failures.
// One warning at 11; a successful response re-arms this route's warning.
func (c *connectionTraffic) outcome(route, reason string, heartbeat bool) {
	if c == nil {
		return
	}
	m := c.monitor
	if reason == "" {
		delete(c.streaks, route)
		return
	}
	m.mu.Lock()
	if heartbeat {
		m.heartbeatFailures++
	} else {
		key := countKey(m.failures, route)
		m.failures[key]++
		m.failureReasons[key] = bounded(reason, 300)
	}
	m.mu.Unlock()
	if heartbeat {
		return
	}
	key := countKey(c.streaks, route)
	if key == "<other>" {
		return
	}
	c.streaks[key]++
	if c.streaks[key] == 11 {
		fields := c.warning(m.now(), "repeated_failure")
		fields["protocol"] = route
		fields["reason"] = bounded(reason, 300)
		fields["count"] = c.streaks[key]
		m.emit(fields)
	}
}
func (m *TrafficMonitor) flush(now time.Time) {
	m.mu.Lock()
	fields := map[string]any{"level": "INFO", "event": "minute_summary", "time": now.Format(time.RFC3339Nano), "from": m.since.Format(time.RFC3339Nano), "online_connections": m.online, "requests": m.requests, "heartbeats": m.heartbeats, "total_requests": m.requests + m.heartbeats, "heartbeat_failures": m.heartbeatFailures, "warned_accounts": len(m.warned)}
	routes, failures := m.routes, m.failures
	reasons := m.failureReasons
	m.failureReasons = map[string]string{}
	m.routes = map[string]uint64{}
	m.failures = map[string]uint64{}
	m.warned = map[string]struct{}{}
	m.requests = 0
	m.heartbeats = 0
	m.heartbeatFailures = 0
	m.since = now
	m.mu.Unlock()
	fields["top_protocols"] = top(routes, 10)
	failed := top(failures, 10)
	var count uint64
	for _, n := range failures {
		count += n
	}
	for i := range failed {
		failed[i].Reason = reasons[failed[i].Protocol]
	}
	fields["failed_requests"] = count
	fields["top_failed_protocols"] = failed
	m.emit(fields)
}
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	// The production reverse proxy connects over loopback and overwrites this
	// header. Never trust a public peer's claimed X-Real-IP/X-Forwarded-For.
	if peer != nil && peer.IsLoopback() {
		if ip := net.ParseIP(r.Header.Get("X-Real-IP")); ip != nil {
			return ip.String()
		}
	}
	if peer != nil {
		return peer.String()
	}
	return "unknown"
}
func responseFailure(response proto.Response, err error) string {
	if err != nil {
		return "handler_error: " + bounded(err.Error(), 280)
	}
	if response.Code != nil {
		return "refusal: " + bounded(fmt.Sprint(response.Code), 280)
	}
	// No JSON marshaling or role decoding on the request hot path.
	v := reflect.ValueOf(response.Data)
	for v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		return ""
	}
	var success reflect.Value
	if v.Kind() == reflect.Map && v.Type().Key().Kind() == reflect.String {
		success = v.MapIndex(reflect.ValueOf("success").Convert(v.Type().Key()))
	}
	if v.Kind() == reflect.Struct {
		success = v.FieldByName("Success")
	}
	for success.IsValid() && success.Kind() == reflect.Interface {
		if success.IsNil() {
			return ""
		}
		success = success.Elem()
	}
	if success.IsValid() && success.Kind() == reflect.Bool && !success.Bool() {
		reason := "success=false"
		if data, ok := response.Data.(map[string]any); ok {
			for _, key := range []string{"reason", "message", "error"} {
				if text, ok := data[key].(string); ok && text != "" {
					reason += ": " + bounded(text, 250)
					break
				}
			}
		}
		return reason
	}
	return ""
}

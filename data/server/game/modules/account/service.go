package account

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"shiguang/game/modules/user"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ticket struct {
	Account string
	Session string
	ID      int64
	Expires time.Time
}
type Service struct {
	mu       sync.Mutex
	tickets  map[string]ticket
	Store    *storage.Store
	BaseURL  string
	Identity serveridentity.Config
	attempts map[string]attempt
}

func New(store *storage.Store, base string) *Service {
	return NewWithIdentity(store, base, serveridentity.Config{})
}
func NewWithIdentity(store *storage.Store, base string, identity serveridentity.Config) *Service {
	return &Service{Store: store, BaseURL: base, Identity: identity, tickets: map[string]ticket{}, attempts: map[string]attempt{}}
}
func (s *Service) Validate(token string, id int64) (string, bool) {
	s.mu.Lock()
	t, ok := s.tickets[token]
	s.mu.Unlock()
	if !ok || t.ID != id || time.Now().After(t.Expires) {
		return "", false
	}
	a, err := s.Store.AuthSession(t.Session)
	return t.Account, err == nil && a.RoleAccount == t.Account
}
func jsonResponse(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
func (s *Service) Register(mux *http.ServeMux) {
	s.registerAuth(mux)
	mux.HandleFunc("/server/getHotfixVersion", func(w http.ResponseWriter, r *http.Request) { jsonResponse(w, map[string]any{"v1": "2026101201.556"}) })
	mux.HandleFunc("/server/getAllServerName", func(w http.ResponseWriter, r *http.Request) {
		names := map[string]string{}
		for _, id := range s.Identity.ServerList() {
			names[strconv.FormatInt(id, 10)] = serveridentity.Name(id)
		}
		jsonResponse(w, map[string]any{"allServerName": names})
	})
	mux.HandleFunc("/server/list", func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, map[string]any{"ret": 0, "timeZone": 8,
			"notice": map[string]any{"title": "测试公告", "content": "测试期间如遇到问题，请及时反馈。#反馈时请提供角色名、问题描述和截图，方便排查处理。#感谢大家的参与和支持！", "tabNotice": []any{}},
			"white":  false, "audit": false, "newUser": false, "quickGame": false,
			"recommendServerId": s.Identity.ServerID(), "serverTime": time.Now().UnixMilli(), "extTime": 0,
			"playerServerList": []int64{s.Identity.ServerID()}, "serverList": []any{
				map[string]any{"serverId": s.Identity.ServerID(), "labelName": s.Identity.ServerName(), "serverName": s.Identity.ServerName(), "address": s.BaseURL, "lv": 1, "serverState": 1, "serverType": 0, "openTime": time.Now().Add(-24 * time.Hour).UnixMilli(), "seasonNo": 0, "new": false},
			}})
	})
	mux.HandleFunc("/player/testLogin", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", 405)
			return
		}
		if !sameOrigin(r) {
			http.Error(w, "origin rejected", 403)
			return
		}
		a, session, e := s.authenticated(r)
		if e != nil {
			http.Error(w, "login required", 401)
			return
		}
		// Legacy SDK uId is intentionally ignored: identity comes only from the authenticated session.
		var body struct {
			ShareData string `json:"shareData"`
		}
		if r.Body != nil && r.ContentLength != 0 {
			if e = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&body); e != nil {
				http.Error(w, "invalid login data", 400)
				return
			}
		}
		if e = s.Store.AcceptInvitation(a.RoleAccount, body.ShareData); e != nil {
			http.Error(w, "invitation save failed", 500)
			return
		}
		role, e := s.Store.LoadOrCreate(a.RoleAccount, func() *storage.Role { return user.InitialWithIdentity(a.RoleAccount, s.Identity) })
		if e != nil {
			http.Error(w, "save failed", 500)
			return
		}
		b := make([]byte, 32)
		if _, e = rand.Read(b); e != nil {
			http.Error(w, "ticket failed", 500)
			return
		}
		token := hex.EncodeToString(b)
		s.mu.Lock()
		for k, t := range s.tickets {
			if time.Now().After(t.Expires) {
				delete(s.tickets, k)
			}
		}
		s.tickets[token] = ticket{Account: a.RoleAccount, Session: session, ID: role.ID, Expires: time.Now().Add(24 * time.Hour)}
		s.mu.Unlock()
		jsonResponse(w, map[string]any{"ret": 0, "playerId": role.ID, "openId": a.RoleAccount, "token": token, "wsAddress": strings.Replace(s.BaseURL, "http", "ws", 1) + "/ws", "createPlayer": false})
	})
}

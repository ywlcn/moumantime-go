package account

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"shiguang/pkg/storage"
	"strings"
	"time"
	"unicode/utf8"
)

const cookieName = "sg_session"

var usernameRE = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("non-account-placeholder"), bcrypt.DefaultCost)

type attempt struct {
	Count int
	Until time.Time
}

func sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, e := url.Parse(origin)
	return e == nil && u.Host == r.Host && (u.Scheme == "http" || u.Scheme == "https")
}
func secret() (string, error) {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return hex.EncodeToString(b), nil
}
func (s *Service) authenticated(r *http.Request) (storage.Account, string, error) {
	c, e := r.Cookie(cookieName)
	if e != nil {
		return storage.Account{}, "", e
	}
	a, e := s.Store.AuthSession(c.Value)
	return a, c.Value, e
}
func (s *Service) allowAttempt(r *http.Request) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	// Only the local reverse proxy may supply the real peer IP.
	if net.ParseIP(ip).IsLoopback() && net.ParseIP(r.Header.Get("X-Real-IP")) != nil {
		ip = r.Header.Get("X-Real-IP")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, a := range s.attempts {
		if now.After(a.Until) {
			delete(s.attempts, k)
		}
	}
	a, ok := s.attempts[ip]
	if !ok {
		if len(s.attempts) >= 10000 {
			return false
		}
		a.Until = now.Add(time.Minute)
	}
	a.Count++
	s.attempts[ip] = a
	return a.Count <= 15
}
func authError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"error": message})
}
func (s *Service) registerAuth(mux *http.ServeMux) {
	mux.HandleFunc("/player/auth/me", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != "GET" {
			authError(w, 405, "GET required")
			return
		}
		a, _, e := s.authenticated(r)
		if e != nil {
			authError(w, 401, "请先登录")
			return
		}
		jsonResponse(w, map[string]any{"username": a.Username})
	})
	for _, route := range []string{"register", "login", "logout"} {
		route := route
		mux.HandleFunc("/player/auth/"+route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if r.Method != "POST" {
				authError(w, 405, "POST required")
				return
			}
			if !sameOrigin(r) {
				authError(w, 403, "请求来源不匹配")
				return
			}
			if route == "logout" {
				if c, e := r.Cookie(cookieName); e == nil {
					if e = s.Store.RevokeAuthSession(c.Value); e != nil {
						authError(w, 503, "退出暂时失败，请重试")
						return
					}
				}
				http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: strings.HasPrefix(s.BaseURL, "https://")})
				jsonResponse(w, map[string]any{"ok": true})
				return
			}
			if !s.allowAttempt(r) {
				authError(w, 429, "操作过于频繁，请一分钟后重试")
				return
			}
			contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if contentType != "application/json" {
				authError(w, 415, "JSON required")
				return
			}
			var in struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			d.DisallowUnknownFields()
			if d.Decode(&in) != nil {
				authError(w, 400, "请求格式错误")
				return
			}
			in.Username = strings.ToLower(strings.TrimSpace(in.Username))
			if !usernameRE.MatchString(in.Username) || (route == "register" && len(in.Username) < 6) || utf8.RuneCountInString(in.Password) < 6 || len(in.Password) > 72 {
				authError(w, 400, "注册账号需6–32位英文、数字或下划线；密码至少6位，最多72字节")
				return
			}
			if route == "register" {
				hash, e := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
				if e != nil {
					authError(w, 500, "注册失败")
					return
				}
				id, e := secret()
				if e != nil {
					authError(w, 500, "注册失败")
					return
				}
				e = s.Store.CreateAccount(storage.Account{Username: in.Username, PasswordHash: string(hash), RoleAccount: "acc:" + id})
				if errors.Is(e, storage.ErrAccountExists) {
					authError(w, 409, "该账号已注册")
					return
				}
				if e != nil {
					authError(w, 503, "注册暂不可用")
					return
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusCreated)
				jsonResponse(w, map[string]any{"ok": true})
				return
			}
			a, e := s.Store.Account(in.Username)
			hash := dummyHash
			if e == nil {
				hash = []byte(a.PasswordHash)
			}
			passwordErr := bcrypt.CompareHashAndPassword(hash, []byte(in.Password))
			if e != nil && !errors.Is(e, storage.ErrNoAccount) {
				authError(w, 503, "登录暂不可用")
				return
			}
			if e != nil || passwordErr != nil {
				authError(w, 401, "账号或密码错误")
				return
			}
			token, e := secret()
			if e != nil {
				authError(w, 500, "登录失败")
				return
			}
			if e = s.Store.CreateAuthSession(token, a.Username, time.Now().Add(7*24*time.Hour).Unix()); e != nil {
				authError(w, 503, "登录暂不可用")
				return
			}
			if c, e := r.Cookie(cookieName); e == nil {
				_ = s.Store.RevokeAuthSession(c.Value)
			}
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: 7 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: strings.HasPrefix(s.BaseURL, "https://")})
			jsonResponse(w, map[string]any{"username": a.Username})
		})
	}
}

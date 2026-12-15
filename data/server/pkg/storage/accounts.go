package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/go-sql-driver/mysql"
	"os"
	"path/filepath"
	"time"
)

var ErrAccountExists = errors.New("account already exists")
var ErrNoAccount = errors.New("account not found")

type Account struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
	RoleAccount  string `json:"role_account"`
}
type authSession struct {
	Username string `json:"username"`
	Expires  int64  `json:"expires"`
	Revoked  bool   `json:"revoked"`
}
type authFile struct {
	Accounts map[string]Account     `json:"accounts"`
	Sessions map[string]authSession `json:"sessions"`
}

func (s *Store) authJSON(change func(*authFile) error, write bool) error {
	s.json.auth.Lock()
	defer s.json.auth.Unlock()
	if s.closed.Load() {
		return errors.New("store closed")
	}
	dir := filepath.Join(s.dir, "auth")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file := filepath.Join(dir, "accounts.json")
	state := authFile{Accounts: map[string]Account{}, Sessions: map[string]authSession{}}
	b, err := os.ReadFile(file)
	if err == nil {
		if err = json.Unmarshal(b, &state); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err = change(&state); err != nil || !write {
		return err
	}
	b, err = json.Marshal(state)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "auth-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return renameCommittedFile(f.Name(), file)
}
func (s *Store) CreateAccount(a Account) error {
	if s.db == nil {
		return s.authJSON(func(f *authFile) error {
			if _, ok := f.Accounts[a.Username]; ok {
				return ErrAccountExists
			}
			f.Accounts[a.Username] = a
			return nil
		}, true)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, "INSERT INTO accounts(username,password_hash,role_account) VALUES(?,?,?)", a.Username, a.PasswordHash, a.RoleAccount)
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return ErrAccountExists
	}
	return err
}
func (s *Store) Account(name string) (Account, error) {
	var a Account
	if s.db == nil {
		err := s.authJSON(func(f *authFile) error {
			var ok bool
			a, ok = f.Accounts[name]
			if !ok {
				return ErrNoAccount
			}
			return nil
		}, false)
		return a, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := s.db.QueryRowContext(ctx, "SELECT username,password_hash,role_account FROM accounts WHERE username=?", name).Scan(&a.Username, &a.PasswordHash, &a.RoleAccount)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoAccount
	}
	return a, err
}
func (s *Store) CreateAuthSession(token, name string, expires int64) error {
	key := accountKey(token)
	if s.db == nil {
		return s.authJSON(func(f *authFile) error { f.Sessions[key] = authSession{Username: name, Expires: expires}; return nil }, true)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, "INSERT INTO auth_sessions(token_hash,username,expires) VALUES(?,?,?)", key, name, expires)
	return err
}
func (s *Store) AuthSession(token string) (Account, error) {
	if len(token) != 64 {
		return Account{}, ErrNoAccount
	}
	key := accountKey(token)
	var name string
	if s.db == nil {
		var a Account
		err := s.authJSON(func(f *authFile) error {
			x, ok := f.Sessions[key]
			if !ok || x.Revoked || x.Expires <= time.Now().Unix() {
				return ErrNoAccount
			}
			var exists bool
			a, exists = f.Accounts[x.Username]
			if !exists {
				return ErrNoAccount
			}
			return nil
		}, false)
		if err != nil {
			return Account{}, err
		}
		return a, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Revocation and expiry are always checked in MySQL; Redis cannot resurrect a session.
	err := s.db.QueryRowContext(ctx, "SELECT username FROM auth_sessions WHERE token_hash=? AND revoked=0 AND expires>?", key, time.Now().Unix()).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNoAccount
	}
	if err != nil {
		return Account{}, err
	}
	cacheCtx, cacheCancel := context.WithTimeout(ctx, cacheBudget)
	defer cacheCancel()
	var a Account
	b, e := s.cache.Get(cacheCtx, s.authCacheKey(key)).Bytes()
	if e == nil && json.Unmarshal(b, &a) == nil && a.Username == name && a.RoleAccount != "" {
		return a, nil
	}
	a, err = s.Account(name)
	if err != nil {
		return Account{}, err
	}
	a.PasswordHash = ""
	b, _ = json.Marshal(a)
	_ = s.cache.Set(cacheCtx, s.authCacheKey(key), b, 5*time.Minute).Err()
	return a, nil
}
func (s *Store) RevokeAuthSession(token string) error {
	key := accountKey(token)
	if s.db == nil {
		return s.authJSON(func(f *authFile) error {
			v, ok := f.Sessions[key]
			if ok {
				v.Revoked = true
				f.Sessions[key] = v
			}
			return nil
		}, true)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, "UPDATE auth_sessions SET revoked=1 WHERE token_hash=?", key)
	if err == nil {
		cacheCtx, cancel := context.WithTimeout(ctx, cacheBudget)
		defer cancel()
		_ = s.cache.Del(cacheCtx, s.authCacheKey(key)).Err()
	}
	return err
}

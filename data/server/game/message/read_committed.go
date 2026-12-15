package message

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

// ReadCommitted is only for handlers audited to render existing state without
// deriving, settling or granting anything. Registry.Dispatch owns CheckAuth,
// just as it does for Mutate; do not perform a second session-store lookup here.
// The query receives a freshly decoded private copy, never a shared cache role.
func (c *Context) ReadCommitted(s *Session, q proto.Request, query func(*storage.Role) (any, error)) (Result, error) {
	refuse := func(reason string) (Result, error) { return Result{Response: proto.Refuse(q.Sequence, reason)}, nil }
	if s == nil || !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return refuse("login required")
	}
	roles, err := c.Store.RolesByAccount([]string{s.Account})
	if err != nil {
		return Result{}, err
	}
	role := roles[s.Account]
	if role == nil || role.Account != s.Account || role.ID != s.RoleID {
		return refuse("role ownership unavailable")
	}
	data, err := query(role)
	if err != nil {
		if gameplay.IsRefusal(err) {
			return refuse(err.Error())
		}
		return Result{}, err
	}
	return Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
}

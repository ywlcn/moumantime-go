package message

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Session struct {
	MailKnown                                        map[int64]string
	TerritoryTreasureNonce                           string
	TerritoryTreasureFloor, TerritoryTreasureMax     int64
	LimitedRequestNonce                              string
	LimitedSequenceFloor                             int64
	LimitedSequenceMax                               int64
	WarBoxNonce                                      string
	WarBoxSequenceFloor, WarBoxSequenceMax           int64
	SongRankRequestNonce                             string
	SongRankSequenceFloor                            int64
	SongRankSequenceMax                              int64
	SeaTreasureRequestNonce                          string
	SeaTreasureSequenceFloor, SeaTreasureSequenceMax int64
	MobeiView                                        *MobeiView
	MajorView                                        *MajorView
	ChaosExploreActivity                             int64
	ChaosCityPageRole                                int64
	ChaosCityPageAccount                             string
	SixCampPageActivity                              int64
	SixCampViewActivity                              int64
	SixCampProjectedKeys                             map[string]any
	SixCampViewReset                                 bool
	Account                                          string
	RoleID                                           int64
	Authenticated                                    bool
	CheckAuth                                        func() bool
	ChatRooms                                        map[string]ChatCursor
	PrivateChatReady                                 bool
	PrivateChatAfter                                 int64
	PrivateChatSeen                                  map[string]int64
	StateRevision                                    uint64
	PushAfter                                        uint64
	ActivityConditionRole                            int64
	ActivityConditionStamp                           string
	ActivityConditionKey                             string
	MailPollAt                                       time.Time
	LastPollChangeAt                                 time.Time
}
type ChatCursor struct {
	Scope string
	After int64
}
type Context struct {
	Engine               *gameplay.Engine
	Store                *storage.Store
	Initialize           func(string) *storage.Role
	ValidateTicket       func(string, int64) (string, bool)
	pushMu               sync.Mutex
	pending              map[string][]queuedPush
	pendingAt            map[string]time.Time
	dirty                map[string]uint64
	notificationSequence uint64
}

type queuedPush struct {
	sequence uint64
	push     proto.Push
	skip     *Session
}

// Capture before login loads its snapshot. Events committed while login is in
// flight still reach that window; pre-login transient events are not replayed.
func (c *Context) NotificationCursor() uint64 {
	c.pushMu.Lock()
	defer c.pushMu.Unlock()
	return c.notificationSequence
}

// Cross-role writes are refreshed on the next heartbeat from committed storage,
// not from queued snapshots that could overwrite a later request's changes.
func (c *Context) MarkChanged(account string) {
	c.pushMu.Lock()
	defer c.pushMu.Unlock()
	if c.dirty == nil {
		c.dirty = map[string]uint64{}
	}
	c.notificationSequence++
	c.dirty[account] = c.notificationSequence
}

// Called only after the administrative transaction has committed. Mail content
// is independently reconciled by PollRealtime from committed storage.
func (c *Context) AdminCommitted(account, operation string) {
	c.MarkChanged(account)
}

func (c *Context) PollChanges(s *Session) ([]any, error) {
	if !s.Authenticated || (s.CheckAuth != nil && !s.CheckAuth()) {
		return nil, nil
	}
	c.pushMu.Lock()
	revision := c.dirty[s.Account]
	c.pushMu.Unlock()
	if revision == s.StateRevision {
		return nil, nil
	}
	// Heartbeat must stay cheap. Full-bag Snapshot on every MarkChanged blocked
	// the socket under load and made advisor/mission UIs look frozen.
	if !s.LastPollChangeAt.IsZero() && time.Since(s.LastPollChangeAt) < 3*time.Second {
		return nil, nil
	}
	// Prefer the live in-memory role so PollChanges never waits on MySQL while
	// the player is actively mutating (settleResInc / gifts / skin ups).
	r, ok := c.Store.LoadLive(s.Account)
	if !ok {
		var err error
		r, err = c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
		if err != nil {
			return nil, nil
		}
	}
	dt, err := r.Snapshot()
	if err != nil {
		return nil, nil
	}
	s.StateRevision = revision
	s.LastPollChangeAt = time.Now()
	return dt, nil
}

// Room notifications are disposable: enter/getAllGameInfo reconstruct the
// authoritative state. Bound queues while a peer is offline or slow.
func (c *Context) Enqueue(account string, p proto.Push) {
	c.enqueueExcept(account, p, nil)
}

func (c *Context) BroadcastResult(s *Session, pushes []proto.Push) {
	for _, push := range pushes {
		c.enqueueExcept(s.Account, push, s)
	}
}

func (c *Context) enqueueExcept(account string, p proto.Push, skip *Session) {
	c.pushMu.Lock()
	defer c.pushMu.Unlock()
	if c.pending == nil {
		c.pending = map[string][]queuedPush{}
		c.pendingAt = map[string]time.Time{}
	}
	now := time.Now()
	for key, at := range c.pendingAt {
		if now.Sub(at) > 5*time.Minute {
			delete(c.pending, key)
			delete(c.pendingAt, key)
		}
	}
	queue := c.pending[account]
	if len(queue) >= 128 {
		queue = queue[len(queue)-127:]
	}
	c.notificationSequence++
	c.pending[account] = append(queue, queuedPush{c.notificationSequence, p, skip})
	c.pendingAt[account] = now
}
func (c *Context) Drain(s *Session) []proto.Push {
	if !s.Authenticated {
		return nil
	}
	c.pushMu.Lock()
	out := []proto.Push{}
	if time.Since(c.pendingAt[s.Account]) > 5*time.Minute {
		c.pushMu.Unlock()
		return out
	}
	after := s.PushAfter
	for _, entry := range c.pending[s.Account] {
		if entry.sequence <= s.PushAfter {
			continue
		}
		after = entry.sequence
		if entry.skip != s {
			out = append(out, entry.push)
		}
	}
	c.pushMu.Unlock()
	// No private state is read and no frame is sent for an empty queue (or
	// broadcasts already sent to this window). Avoid a second SQL auth lookup
	// on every request; Dispatch still validates each incoming command.
	if len(out) == 0 {
		s.PushAfter = after
		return out
	}
	if s.CheckAuth != nil && !s.CheckAuth() {
		return nil
	}
	// A peer can commit another action before draining. Rebuild private
	// snapshots from storage so an older queued snapshot cannot undo it.
	if c.Engine != nil && c.Store != nil {
		indices := map[int]int{}
		fresh := []proto.Push{}
		var role *storage.Role
		for _, push := range out {
			if notice, ok := push.Data.(*gameplay.SeaUnionPush); ok {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID {
					continue
				}
				shared, err := c.Store.LoadOrCreate("\x00system/sea-union", func() *storage.Role {
					return &storage.Role{ID: 9000000000309, Account: "\x00system/sea-union", Attributes: map[string]any{}}
				})
				if err != nil {
					return nil
				}
				unions, err := c.Store.LoadOrCreate("\x00system/unions", func() *storage.Role {
					return &storage.Role{ID: 9000000000003, Account: "\x00system/unions", Attributes: map[string]any{}}
				})
				if err != nil {
					return nil
				}
				push.OpCode, push.Data, err = notice.Refresh(shared, unions, current)
				if err != nil {
					return nil
				}
				if push.OpCode == 0 || push.Data == nil {
					continue
				}
			}
			if notice, ok := push.Data.(interface {
				SharedAccount() string
				RefreshForRole(*gameplay.Engine, *storage.Role, *storage.Role) (int, any, error)
			}); ok {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID {
					continue
				}
				world := notice.SharedAccount()
				shared, err := c.Store.LoadOrCreate(world, func() *storage.Role { return &storage.Role{Account: world, Attributes: map[string]any{}} })
				if err != nil {
					return nil
				}
				push.OpCode, push.Data, err = notice.RefreshForRole(c.Engine, shared, current)
				if err != nil {
					return nil
				}
				if push.OpCode == 0 || push.Data == nil {
					continue
				}
			}
			if notice, ok := push.Data.(*gameplay.TeamPveStatePush); ok {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID {
					continue
				}
				shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role { return &storage.Role{Account: notice.World, Attributes: map[string]any{}} })
				if err != nil {
					return nil
				}
				push.Data, err = c.Engine.RefreshTeamPveStateNotice(current, shared, notice)
				if err != nil {
					return nil
				}
				if push.Data == nil {
					continue
				}
			}
			if notice, ok := push.Data.(*gameplay.ChaosJourneyPVPPush); ok {
				if s.ChaosExploreActivity != 818 {
					continue
				}
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID {
					continue
				}
				shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role { return &storage.Role{Account: notice.World, Attributes: map[string]any{}} })
				if err != nil {
					return nil
				}
				push.OpCode, push.Data, err = notice.Refresh(shared, current)
				if err != nil {
					return nil
				}
				if push.OpCode == 0 {
					continue
				}
			}
			if notice, ok := push.Data.(*gameplay.LaurelNoticePush); ok {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID || notice.Audience != current.ID || notice.Account != s.Account || gameplay.Get(current, 1061) != notice.Notice.Server || gameplay.Get(current, gameplay.Key(2004, 6151)) == 0 {
					continue
				}
			}
			if notice, ok := push.Data.(*gameplay.TeamPveNoticePush); ok {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID {
					continue
				}
				shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role { return &storage.Role{Account: notice.World, Attributes: map[string]any{}} })
				if err != nil {
					return nil
				}
				push.Data, err = c.Engine.RefreshTeamPveNotice(current, shared, notice)
				if err != nil {
					return nil
				}
				if push.Data == nil {
					continue
				}
			}
			if push.OpCode == 218000 {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil || current.ID != s.RoleID {
					return nil
				}
				snapshot, err := gameplay.RelativesSnapshot(current)
				if err != nil {
					return nil
				}
				push.Data = snapshot
			}
			if notice, ok := push.Data.(*gameplay.ChaosHelpPush); ok {
				current, er := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if er != nil {
					return nil
				}
				shared, er := c.Store.LoadOrCreate(notice.World, func() *storage.Role { return &storage.Role{Account: notice.World, Attributes: map[string]any{}} })
				if er != nil {
					return nil
				}
				push.Data, er = notice.ForRole(shared, current)
				if er != nil {
					return nil
				}
				if push.Data == nil {
					continue
				}
			}
			if notice, ok := push.Data.(*gameplay.ChaosStrategyPush); ok {
				if s.ChaosCityPageRole != s.RoleID || s.ChaosCityPageAccount != s.Account {
					continue
				}
				current, er := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if er != nil {
					return nil
				}
				shared, er := c.Store.LoadOrCreate(notice.World, func() *storage.Role { return &storage.Role{Account: notice.World, Attributes: map[string]any{}} })
				if er != nil {
					return nil
				}
				push.Data, er = notice.ForRole(shared, current)
				if er != nil {
					return nil
				}
				if push.Data == nil {
					continue
				}
			}
			if notice, civil := push.Data.(*gameplay.JoyLifeSkyPVPPlacePush); civil {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID || notice.Audience != current.ID || notice.Server != gameplay.Get(current, 1061) {
					continue
				}
				if gameplay.Get(current, 16180) != 817 {
					continue
				}
			}
			if notice, civil := push.Data.(*gameplay.JoyLifeCivilPVPPlacePush); civil {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID || notice.Audience != current.ID || notice.Server != gameplay.Get(current, 1061) {
					continue
				}
				if gameplay.Get(current, 16180) != 816 {
					continue
				}
			}
			if notice, ordinary := push.Data.(*gameplay.JoyLifePVPPlacePush); ordinary {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if current.ID != s.RoleID || notice.Audience != current.ID || notice.Server != gameplay.Get(current, 1061) {
					continue
				}
				if gameplay.Get(current, 16180) == 816 || gameplay.Get(current, 16180) == 817 {
					continue
				}
			}
			if _, civil := push.Data.(*gameplay.JoyLifeSkyGovernancePush); civil {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if gameplay.Get(current, 16180) != 817 {
					continue
				}
			}
			if _, civil := push.Data.(*gameplay.JoyLifeCivilGovernancePush); civil {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if gameplay.Get(current, 16180) != 816 {
					continue
				}
			}
			if _, ordinary := push.Data.(*gameplay.JoyLifeGovernancePush); ordinary {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if gameplay.Get(current, 16180) == 816 || gameplay.Get(current, 16180) == 817 {
					continue
				}
			}
			if notice, civil := push.Data.(*gameplay.JoyLifeCivilMountPush); civil {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				wantActivity := int64(816)
				if notice.ActivityID == 817 {
					wantActivity = 817
				}
				if gameplay.Get(current, 16180) != wantActivity {
					continue
				}
			}
			if _, ordinary := push.Data.(*gameplay.JoyLifeMountPush); ordinary {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				if gameplay.Get(current, 16180) == 816 || gameplay.Get(current, 16180) == 817 {
					continue
				}
			}
			if notice, ok := push.Data.(*gameplay.WarPublicCollectTeamPush); ok {
				current, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
				if err != nil {
					return nil
				}
				shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role {
					return &storage.Role{Account: notice.World, ID: 9000000000611, Attributes: map[string]any{}}
				})
				if err != nil {
					return nil
				}
				teams := gameplay.WarPublicCollectTeams(shared, current)
				if len(teams) == 0 {
					continue
				}
				push.Data = teams
			}
			if push.OpCode == 10230005 {
				activity := push.SixCampActivityID
				if activity == 0 {
					activity = 812
				}
				if s.SixCampViewActivity != activity {
					continue
				}
			}
			if push.OpCode == 2501004 || push.OpCode == 80090112 || push.OpCode == 217000 || push.OpCode == 80090101 || push.OpCode == 80090106 || push.OpCode == 2700076 || push.OpCode == 214179 || push.OpCode == 214185 || push.OpCode == 214186 || push.OpCode == 214189 || push.OpCode == 214182 || push.OpCode == 214188 || push.OpCode == 214183 || push.OpCode == 214184 || push.OpCode == 214190 || push.OpCode == 214181 || push.OpCode == 214193 || push.OpCode == 2760125 || push.OpCode == 2760121 || push.OpCode == 2760126 || push.OpCode == 2760124 || push.OpCode == 2760120 || push.OpCode == 800900550 || push.OpCode == 800900551 || push.OpCode == 80090108 || push.OpCode == 800900552 || push.OpCode == 80090253 || push.OpCode == 80090254 || push.OpCode == 2292001 || push.OpCode == 2292003 || push.OpCode == 2292005 || push.OpCode == 2292007 || push.OpCode == 10230001 || push.OpCode == 10230002 || push.OpCode == 10230003 || push.OpCode == 10230005 {
				if notice, ok := push.Data.(interface {
					SharedAccount() string
					Refresh(*storage.Role) (int, any, error)
				}); ok {
					world := notice.SharedAccount()
					shared, err := c.Store.LoadOrCreate(world, func() *storage.Role {
						return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
					})
					if err != nil {
						return nil
					}
					push.OpCode, push.Data, err = notice.Refresh(shared)
					if err != nil {
						return nil
					}
					if push.OpCode == 0 {
						continue
					}
				}
			}
			if push.OpCode == 611251 || push.OpCode == 611252 {
				if notice, ok := push.Data.(*gameplay.UnionHonorPush); ok {
					if role == nil {
						var err error
						role, err = c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
						if err != nil {
							return nil
						}
					}
					shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role {
						return &storage.Role{ID: 9000000000003, Account: notice.World, Attributes: map[string]any{}}
					})
					if err != nil {
						return nil
					}
					push.Data, err = c.Engine.RefreshUnionHonorPush(shared, role, notice)
					if err != nil {
						return nil
					}
					if push.Data == nil {
						continue
					}
				}
			}
			if push.OpCode == 611951 || push.OpCode == 611952 {
				if notice, ok := push.Data.(*gameplay.UnionSharePush); ok {
					if role == nil {
						var err error
						role, err = c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
						if err != nil {
							return nil
						}
					}
					shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role {
						return &storage.Role{ID: 9000000000611, Account: notice.World, Attributes: map[string]any{}}
					})
					if err != nil {
						return nil
					}
					push.Data, err = gameplay.RefreshUnionShareGiftPush(shared, role, notice)
					if err != nil {
						return nil
					}
				}
			}
			if push.OpCode == 1350035 || push.OpCode == 1350036 {
				if notice, ok := push.Data.(*gameplay.FourSeaTeamPush); ok {
					if role == nil {
						var err error
						role, err = c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
						if err != nil {
							return nil
						}
					}
					if role.ID != s.RoleID {
						return nil
					}
					shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role {
						return &storage.Role{ID: 9000000001866, Account: notice.World, Attributes: map[string]any{}}
					})
					if err != nil {
						return nil
					}
					push.Data, err = c.Engine.RefreshFourSeaTeamPush(role, shared, notice)
					if err != nil {
						return nil
					}
					if push.Data == nil {
						continue
					}
				}
			}
			if push.OpCode == 50370104 {
				if notice, ok := push.Data.(*gameplay.FiveHillHelpPush); ok {
					if role == nil {
						var err error
						role, err = c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
						if err != nil {
							return nil
						}
					}
					if role.ID != s.RoleID {
						return nil
					}
					shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role {
						return &storage.Role{ID: 9000000000863, Account: notice.World, Attributes: map[string]any{}}
					})
					if err != nil {
						return nil
					}
					push.Data, err = c.Engine.RefreshFiveHillHelpPush(role, shared, notice)
					if err != nil {
						return nil
					}
					if push.Data == nil {
						continue
					}
				}
			}
			if push.OpCode == 2770013 {
				if notice, ok := push.Data.(*gameplay.TeamWestLandTeamPush); ok {
					if role == nil {
						var err error
						role, err = c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
						if err != nil {
							return nil
						}
					}
					if role.ID != s.RoleID {
						return nil
					}
					shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role {
						return &storage.Role{ID: 9000000000867, Account: notice.World, Attributes: map[string]any{}}
					})
					if err != nil {
						return nil
					}
					push.Data, err = c.Engine.RefreshTeamWestLandTeamPush(role, shared, notice)
					if err != nil {
						return nil
					}
					if push.Data == nil {
						continue
					}
				}
			}
			if push.OpCode == 2770034 {
				if notice, ok := push.Data.(*gameplay.TeamWestLandExplorePush); ok {
					if role == nil {
						var err error
						role, err = c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
						if err != nil {
							return nil
						}
					}
					if role.ID != s.RoleID {
						return nil
					}
					shared, err := c.Store.LoadOrCreate(notice.World, func() *storage.Role {
						return &storage.Role{ID: 9000000000867, Account: notice.World, Attributes: map[string]any{}}
					})
					if err != nil {
						return nil
					}
					push.Data, err = c.Engine.RefreshTeamWestLandExplorePush(role, shared, notice)
					if err != nil {
						return nil
					}
					if push.Data == nil {
						continue
					}
				}
			}
			snapshot := push.OpCode == 551 || push.OpCode == 20470001 || push.OpCode == 50050001 || push.OpCode == 50050002 || push.OpCode == 5013002 || push.OpCode == 2090001 || push.OpCode == 612054 || push.OpCode == 601551
			if snapshot {
				if role == nil {
					var err error
					role, err = c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
					if err != nil {
						return nil // Keep the cursor so the next poll retries.
					}
				}
				var err error
				switch push.OpCode {
				case 551:
					var mails []*gameplay.Mail
					mails, err = c.Engine.MailList(role)
					push.Data = map[string]any{"mailList": mails}
				case 20470001:
					push.Data, err = c.Engine.RuneSnapshot(role)
				case 50050001:
					push.Data, err = c.Engine.PloySnapshot(role)
				case 50050002:
					// A queued gain may have been consumed before a peer polls.
					// Never overwrite the current full snapshot with stale counts.
					var wanted gameplay.PloyInfo
					encoded, ok := push.Data.(string)
					if !ok || json.Unmarshal([]byte(encoded), &wanted) != nil {
						continue
					}
					var items []gameplay.PloyInfo
					items, err = c.Engine.PloySnapshot(role)
					found := false
					for _, item := range items {
						if item.Tid == wanted.Tid {
							data, _ := json.Marshal(item)
							push.Data, found = string(data), true
							break
						}
					}
					if err == nil && !found {
						continue
					}
				case 5013002:
					push.Data, err = c.Engine.TreasureSnapshot(role)
				case 2090001:
					push.Data, err = c.Engine.FormationData(role)
				case 612054:
					push.Data, err = c.Engine.InventSnapshot(role)
				case 601551:
					notice, ok := push.Data.(*gameplay.TeamPveLobbyPush)
					if !ok || notice == nil {
						return nil
					}
					shared, loadErr := c.Store.LoadOrCreate(notice.World, func() *storage.Role {
						return &storage.Role{ID: 9000000000301, Account: notice.World, Attributes: map[string]any{}}
					})
					if loadErr != nil {
						return nil
					}
					push.Data, err = c.Engine.RefreshTeamPveLobbyPush(role, shared, notice)
				}
				if err != nil {
					return nil
				}
				if i, exists := indices[push.OpCode]; exists {
					fresh[i] = push
					continue
				}
				indices[push.OpCode] = len(fresh)
			}
			fresh = append(fresh, push)
		}
		out = fresh
	}
	s.PushAfter = after
	rememberMailFrames(s, out)
	return out
}

// Mutate commits state and rewards together; expected refusals never close the connection.
func (c *Context) Mutate(s *Session, q proto.Request, change func(*storage.Role) (any, error)) (Result, error) {
	var data any
	var activityData []any
	var formationBefore string
	var treasureBefore string
	var ployBefore, runeBefore string
	var inventBefore string
	baoZhuBefore := int64(0)
	astroBefore := map[int64]int64{}
	// giveGift is the hottest write at ~100 online; avoid full attr snapshots.
	hotGift := q.Module == "mate" && q.Operation == "giveGift"
	var giftMateID, giftCharmBefore int64
	transaction := c.Store.Transaction
	if q.Module == "build" && q.Operation == "settleResInc" || q.Module == "activity" && (q.Operation == "detail" || q.Operation == "detailList" || q.Operation == "getAllActivityByType") {
		transaction = c.Store.TransactionIfChanged
	}
	role, err := transaction(s.Account, func() *storage.Role { return c.Initialize(s.Account) }, func(r *storage.Role) error {
		r.DirtyAttrs = make(map[int64]struct{}, 64)
		if !hotGift {
			baoZhuBefore = gameplay.Get(r, gameplay.Key(13005, 128001))
			for key := range r.Attributes {
				if key != "1320" && !strings.HasSuffix(key, "01320") {
					continue
				}
				id, convErr := strconv.ParseInt(key, 10, 64)
				if convErr != nil || id%100000 != 1320 {
					continue
				}
				if v := gameplay.Get(r, id); v != 0 {
					astroBefore[id] = v
				}
			}
		} else if v, err := Object(q.Data); err == nil {
			if id, ok := Integer(v["tid"]); ok {
				giftMateID = id
				giftCharmBefore = gameplay.Get(r, gameplay.Key(2023, id))
			}
		}
		var e error
		formationBefore = string(r.Data[gameplay.FormationKey])
		treasureBefore = string(r.Data[gameplay.TreasureKey])
		ployBefore = string(r.Data[gameplay.PloyKey])
		runeBefore = string(r.Data[gameplay.RuneStateKey])
		inventBefore = string(r.Data[gameplay.InventRecordsKey]) + "\n" + string(r.Data[gameplay.InventProjectsKey])
		if e = c.Engine.Sync(r); e != nil {
			return e
		}
		var observed map[string]any
		if !hotGift {
			observed = c.Engine.ActivityProgressSnapshot(r)
		}
		data, e = change(r)
		if e != nil {
			return e
		}
		// Wallet-only handlers leave combat caches warm. Mark synced instead of
		// paying another full MateTask/ComTask unlock pass on Sync #2. Combat
		// mutations only need SyncDerived — a second full Sync doubled CPU on
		// skinLevelUp/starUp without unlocking anything new.
		if gameplay.RoleDerivedFresh(r) {
			c.Engine.MarkWalletSynced(r)
		} else if e = c.Engine.SyncDerived(r); e != nil {
			return e
		}
		if hotGift {
			if e = c.Engine.ObserveMateCharm(r, giftMateID, giftCharmBefore); e != nil {
				return e
			}
		} else if e = c.Engine.ObserveActivities(r, observed); e != nil {
			return e
		}
		// detailList already returns each activity's progress. Building the
		// duplicate condition push here only delays the login batch. Resource
		// settles change Revision every tick and would rebuild the full push
		// list; the next real action refreshes it. Gift spam would rebuild it
		// several times per second for no visible gain.
		skipActivity := q.Module == "activity" && q.Operation == "detailList" ||
			q.Module == "build" && q.Operation == "settleResInc" ||
			hotGift ||
			q.Module == "assist" ||
			q.Module == "mission" && (q.Operation == "fightNormal" || q.Operation == "startOneKey" || q.Operation == "clearOneKeyData") ||
			q.Module == "giant" && (q.Operation == "levelUp" || q.Operation == "skinLevelUp" || q.Operation == "starUp")
		if !skipActivity {
			key := c.Engine.ActivityConditionKey(r)
			if s.ActivityConditionRole != r.ID || s.ActivityConditionKey != key {
				activityData = c.Engine.ActivityConditions(r)
				s.ActivityConditionRole = r.ID
				s.ActivityConditionKey = key
			}
		}
		return nil
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return Result{}, err
	}
	changed := dirtyChanged(role)
	role.DirtyAttrs = nil
	result := Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}
	// 6701 belongs to MAstrology, not the general inventory popup.
	for i := 0; i < len(changed); i += 2 {
		key, ok := Integer(changed[i])
		if !ok || key%100000 != 1320 {
			continue
		}
		if astroBefore[key] == 0 && gameplay.Get(role, key) > 0 {
			result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 6701, Data: []any{}})
			break
		}
	}
	if gameplay.Get(role, gameplay.Key(2004, 5201)) > 0 {
		now := gameplay.Get(role, gameplay.Key(13005, 128001))
		if baoZhuBefore != now {
			result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 501601, Data: map[string]any{"baoZhuNum": now}})
		}
	}
	if formationBefore != string(role.Data[gameplay.FormationKey]) || q.Module == "formation" {
		formation, e := c.Engine.FormationData(role)
		if e != nil {
			return Result{}, e
		}
		result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 2090001, Data: formation})
	}
	if len(activityData) > 0 {
		if s.ActivityConditionRole != role.ID {
			s.ActivityConditionRole = role.ID
			s.ActivityConditionStamp = ""
		}
		raw, stampErr := json.Marshal(activityData)
		stamp := string(raw)
		if stampErr != nil || stamp != s.ActivityConditionStamp {
			if stampErr == nil {
				s.ActivityConditionStamp = stamp
			}
			result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": activityData}})
		}
	}
	if treasureBefore != string(role.Data[gameplay.TreasureKey]) {
		treasures, e := c.Engine.TreasureSnapshot(role)
		if e != nil {
			return Result{}, e
		}
		result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 5013002, Data: treasures})
	}
	if ployBefore != string(role.Data[gameplay.PloyKey]) {
		ploys, e := c.Engine.PloySnapshot(role)
		if e != nil {
			return Result{}, e
		}
		push := proto.Push{Sequence: -3, OpCode: 50050001, Data: ploys}
		if q.Module == "ploy" && (q.Operation == "combinePloy" || q.Operation == "batchCombinePloy" || q.Operation == "ployDraw" || q.Operation == "ployDeduce") {
			result.PeerPushes = append(result.PeerPushes, push)
			result.PeerPushes = append(result.PeerPushes, ployGainNotices(ployBefore, ploys)...)
		} else {
			result.Pushes = append(result.Pushes, push)
			result.Pushes = append(result.Pushes, ployGainNotices(ployBefore, ploys)...)
		}
	}
	if runeBefore != string(role.Data[gameplay.RuneStateKey]) {
		runes, e := c.Engine.RuneSnapshot(role)
		if e != nil {
			return Result{}, e
		}
		push := proto.Push{Sequence: -3, OpCode: 20470001, Data: runes}
		if q.Module == "rune" {
			result.PeerPushes = append(result.PeerPushes, push)
			result.PeerPushes = append(result.PeerPushes, runeGainNotice(runeBefore, runes)...)
		} else {
			result.Pushes = append(result.Pushes, push)
			result.Pushes = append(result.Pushes, runeGainNotice(runeBefore, runes)...)
		}
	}
	inventChanged := inventBefore != string(role.Data[gameplay.InventRecordsKey])+"\n"+string(role.Data[gameplay.InventProjectsKey])
	if inventChanged && q.Module != "invent" {
		inventions, e := c.Engine.InventSnapshot(role)
		if e != nil {
			return Result{}, e
		}
		result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 612054, Data: inventions})
	}
	// Own Mutate responses already carry Changed. Marking dirty forces the next
	// heartbeat to Snapshot the whole bag; under spam that stalled sockets and
	// froze advisor/mission UI. Cross-window sync catches up within a few seconds.
	skipDirty := hotGift ||
		q.Module == "giant" && (q.Operation == "levelUp" || q.Operation == "skinLevelUp" || q.Operation == "starUp" || q.Operation == "breakThrough" || q.Operation == "nodeActive") ||
		q.Module == "mods" && (q.Operation == "unlock" || q.Operation == "gainPreviewReward") ||
		q.Module == "build" && (q.Operation == "summonSoldier" || q.Operation == "soliderLevelUp" || q.Operation == "addWorker" || q.Operation == "childLvUp" || q.Operation == "buildLvUp" || q.Operation == "buildOneKeyMultiple" || q.Operation == "collect" || q.Operation == "healSoldier") ||
		q.Module == "school" && (q.Operation == "normalSummon" || q.Operation == "autoSummon" || q.Operation == "giantLvUp") ||
		q.Module == "mission" && (q.Operation == "fightNormal" || q.Operation == "startOneKey" || q.Operation == "clearOneKeyData") ||
		q.Module == "assist" ||
		q.Module == "helper" && q.Operation == "collect" ||
		q.Module == "mate" && q.Operation == "giveGift" ||
		q.Module == "item" && (q.Operation == "recoverItem" || q.Operation == "useItem") ||
		q.Module == "trade" && q.Operation == "mission" ||
		q.Module == "role" && (q.Operation == "updatePower" || q.Operation == "startShowAd") ||
		q.Module == "activity" && q.Operation == "onAdView"
	if !skipDirty && (len(changed) > 0 || formationBefore != string(role.Data[gameplay.FormationKey]) || treasureBefore != string(role.Data[gameplay.TreasureKey]) || ployBefore != string(role.Data[gameplay.PloyKey]) || runeBefore != string(role.Data[gameplay.RuneStateKey]) || inventChanged) {
		c.MarkChanged(s.Account)
	}
	return result, nil
}

func dirtyChanged(role *storage.Role) []any {
	if role == nil || len(role.DirtyAttrs) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(role.DirtyAttrs))
	for id := range role.DirtyAttrs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	changed := make([]any, 0, len(ids)*2)
	for _, id := range ids {
		var wire any = id
		if id >= 1000000000000000 {
			wire = strconv.FormatInt(id, 10)
		}
		changed = append(changed, wire, role.Attributes[strconv.FormatInt(id, 10)])
	}
	return changed
}

// SettleResInc is the hot production clock. It must stay cheap at ~100 online:
// no full attribute snapshot, no double Sync, no activity-condition rebuild.
// Heavy Sync is throttled so idle settlers do not pay MateTask/unlock every second.
const settleHeavySyncSec int64 = 30

func (c *Context) SettleResInc(s *Session, q proto.Request) (Result, error) {
	var changed []any
	role, err := c.Store.TransactionIfChanged(s.Account, func() *storage.Role { return c.Initialize(s.Account) }, func(r *storage.Role) error {
		r.DirtyAttrs = make(map[int64]struct{}, 16)
		defer func() { r.DirtyAttrs = nil }()
		sec := c.Engine.Sec()
		needHeavy := !gameplay.RoleDerivedFresh(r) || r.UnlockSyncedSec == 0 || sec-r.UnlockSyncedSec >= settleHeavySyncSec
		if needHeavy {
			if e := c.Engine.Sync(r); e != nil {
				return e
			}
		}
		old5020 := gameplay.Get(r, 5020)
		if e := c.Engine.SettleProduction(r); e != nil {
			return e
		}
		if e := c.Engine.ObserveProductionSettle(r, old5020); e != nil {
			return e
		}
		c.Engine.MarkWalletSynced(r)
		changed = dirtyChanged(r)
		return nil
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return Result{}, err
	}
	// settleResInc returns Changed directly; skip heartbeat full-bag Snapshot.
	_ = role
	return Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}, Changed: changed}}, nil
}

type Result struct {
	Response       proto.Response
	BeforeResponse []proto.Push
	Pushes         []proto.Push
	PeerPushes     []proto.Push
}
type Handler func(*Session, proto.Request) (Result, error)
type Registry struct {
	ActivityClosed  func(int64) bool
	PollRealtime    func(*Session) ([]proto.Push, error)
	ProjectFrame    func(*Session, any) (any, error)
	routes          map[string]Handler
	DrainPushes     func(*Session) []proto.Push
	PollChanges     func(*Session) ([]any, error)
	PollPushes      func(*Session) ([]proto.Push, error)
	BroadcastResult func(*Session, []proto.Push)
}

func NewRegistry() *Registry { return &Registry{routes: make(map[string]Handler)} }
func (r *Registry) Register(module, operation string, h Handler) {
	k := module + "." + operation
	if _, ok := r.routes[k]; ok {
		panic("duplicate route " + k)
	}
	r.routes[k] = h
}
func (r *Registry) Dispatch(s *Session, q proto.Request) (Result, error) {
	if s.Authenticated && s.CheckAuth != nil && !s.CheckAuth() {
		s.Authenticated = false
		return Result{Response: proto.Refuse(q.Sequence, "session expired; log in again")}, nil
	}
	if !s.Authenticated && !(q.Module == "user" && q.Operation == "login") {
		return Result{Response: proto.Refuse(q.Sequence, "login required")}, nil
	}
	if r.ActivityClosed != nil {
		if data, ok := q.Data.(map[string]any); ok {
			if id, valid := Integer(data["activityId"]); valid && r.ActivityClosed(id) {
				return Result{Response: proto.Refuse(q.Sequence, "activity closed")}, nil
			}
		}
	}
	if reason := sixCampViewRequestRefusal(s, q); reason != "" {
		return Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	h, ok := r.routes[q.Module+"."+q.Operation]
	if !ok {
		return Result{Response: proto.Refuse(q.Sequence, "unsupported local command: "+q.Module+"."+q.Operation)}, nil
	}
	result, err := h(s, q)
	if err == nil && result.Response.Code == nil {
		if q.Module == "user" && (q.Operation == "login" || q.Operation == "logout") {
			s.MailKnown = nil
		}
		rememberMailFrames(s, result.BeforeResponse)
		rememberMailFrames(s, result.Pushes)
	}
	if err == nil && result.Response.Code == nil {
		if q.Module == "user" && (q.Operation == "login" || q.Operation == "logout") {
			s.MobeiView = nil
			s.MajorView = nil
		}
		sixCampViewRequestCompleted(s, q)
		chaosCityPageCompleted(s, q)
	}
	if err == nil && result.Response.Code == nil && !(q.Module == "user" && (q.Operation == "login" || q.Operation == "logout")) && r.BroadcastResult != nil {
		r.BroadcastResult(s, result.Pushes)
		r.BroadcastResult(s, result.PeerPushes)
	}
	return result, err
}
func Object(v any) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected object")
	}
	return m, nil
}
func Integer(v any) (int64, bool) {
	switch x := v.(type) {
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case uint8:
		return int64(x), true
	case uint16:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint64:
		if x <= 9007199254740991 {
			return int64(x), true
		}
	case float64:
		if x >= 0 && x <= 9007199254740991 && x == float64(int64(x)) {
			return int64(x), true
		}
	}
	return 0, false
}

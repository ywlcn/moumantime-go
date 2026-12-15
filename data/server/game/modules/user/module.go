package user

import (
	"crypto/sha256"
	"encoding/binary"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"time"
)

type Module struct{ Context *message.Context }

func (*Module) Name() string { return "user" }

// IDs are recovered client ATTR constants. Values describe a local starter role.
func Initial(account string) *storage.Role {
	return InitialWithIdentity(account, serveridentity.Config{})
}

func InitialWithIdentity(account string, identity serveridentity.Config) *storage.Role {
	hash := sha256.Sum256([]byte(account))
	id := int64(binary.BigEndian.Uint32(hash[:4])) + 10000000000
	now := time.Now().UnixMilli()
	r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
	for k, v := range map[int64]any{
		1001: id, 3001: 31, 4001: account, 5001: 1, 7001: "", 9001: 1, 11001: 1,
		16001: now, 17001: now, 25001: 1, 26001: now, 27001: 1, 28001: "zh_cn", 64001: 1,
		3003: 1, 4003: 1, 9003: 1,
		1007: 1, 102007: 1,
		1061: identity.ServerID(), 2061: identity.ServerName(), 3061: gameplay.LocalServerOpenTime(now / 1000), 16061: 7,
		114020: 1, 10103020: 1, 10203020: 1, 10102020: 1, 10202020: 1,
		11006313005: 1, 10000213005: 70, 10000113005: 7,
	} {
		r.Set(k, v)
	}
	return r
}
func (m *Module) RegisterHandlers(r *message.Registry) {
	r.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		v, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid login")}, nil
		}
		id, ok := message.Integer(v["playerId"])
		token, _ := v["token"].(string)
		account, valid := m.Context.ValidateTicket(token, id)
		if !ok || !valid {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid local ticket")}, nil
		}
		pushCursor := m.Context.NotificationCursor()
		var rankRoles []*storage.Role
		if m.Context.Engine != nil {
			rankRoles, err = m.Context.Store.DisplayRankingProjection(m.Context.Engine.AgeRankingProjection())
			if err != nil {
				return message.Result{}, err
			}
		}
		role, err := m.Context.Store.Transaction(account, func() *storage.Role {
			if m.Context.Initialize != nil {
				return m.Context.Initialize(account)
			}
			return Initial(account)
		}, func(r *storage.Role) error {
			// Older local bootstrap saves omitted AGE_NOW and the initial age unlock.
			// Fill absent fields only; never reset a player's existing progression.
			if _, exists := r.Attributes["1007"]; !exists {
				r.Set(1007, 1)
			}
			if _, exists := r.Attributes["102007"]; !exists {
				r.Set(102007, 1)
			}
			r.Set(17001, time.Now().UnixMilli())
			if m.Context.Engine != nil {
				if err := m.Context.Engine.InventLogin(r); err != nil {
					return err
				}
				if err := m.Context.Engine.PrepareOffline(r); err != nil {
					return err
				}
				if _, exists := r.Attributes["20300"]; !exists {
					if gameplay.Get(r, 106010) == 0 {
						r.Set(20300, 2)
					} else {
						r.Set(20300, 0)
					}
				}
				if err := m.Context.Engine.Sync(r); err != nil {
					return err
				}
				m.Context.Engine.ProjectAgeRankSnapshot(r, rankRoles)
				return nil
			}
			return nil
		})
		if err != nil {
			return message.Result{}, err
		}
		role, withYouData, err := m.withYouLogin(role)
		if err != nil {
			return message.Result{}, err
		}
		role, luckCardData, err := m.luckCardLogin(role)
		if err != nil {
			return message.Result{}, err
		}
		dt, err := role.Snapshot()
		if err != nil {
			return message.Result{}, err
		}
		s.Account = account
		s.RoleID = role.ID
		s.Authenticated = true
		s.StateRevision = 0
		s.PushAfter = pushCursor
		s.CheckAuth = func() bool { _, valid := m.Context.ValidateTicket(token, id); return valid }
		data := map[string]any{"codeVersion": 2026101201, "configVersion": 556, "serverMS": time.Now().UnixMilli(), "dt": dt, "data": map[string]any{}}
		honorPushes := []proto.Push{}
		configs := []any{}
		activities := []any{}
		mails := []*gameplay.Mail{}
		formation := gameplay.FormationInfo{Formations: []gameplay.Formation{}}
		treasures := []gameplay.TreasureInfo{}
		ploys := []gameplay.PloyInfo{}
		runes := gameplay.RuneData{Boxes: []gameplay.RuneBoxInfo{}, Stones: []gameplay.RuneStoneInfo{}}
		inventions := gameplay.InventSnapshot{ProjectList: []gameplay.InventProject{}, InventList: []gameplay.InventPublic{}}
		if m.Context.Engine != nil {
			celebration, loadErr := m.unionHonorLoginSnapshot(role)
			if loadErr != nil {
				return message.Result{}, loadErr
			}
			honorPushes = append(honorPushes, proto.Push{Sequence: -3, OpCode: 611251, Data: celebration})
			congratulations, loadErr := m.unionCongratulateLogin(role)
			if loadErr != nil {
				return message.Result{}, loadErr
			}
			honorPushes = append(honorPushes, congratulations...)
			pending, loadErr := m.Context.Engine.SystemRedPacketPending(role)
			if loadErr != nil {
				return message.Result{}, loadErr
			}
			honorPushes = append(honorPushes, proto.Push{Sequence: -3, OpCode: 12350, Data: map[string]any{"pendingList": pending}})
			mails, err = m.Context.Engine.MailList(role)
			if err != nil {
				return message.Result{}, err
			}
			configs = append(configs, map[string]any{"key": "CL_START_GUIDE_CHANNEL", "value": "3"})
			configs = append(configs, m.Context.Engine.LocalBackendConfigs()...)
			activities = m.Context.Engine.ActivityMain(role)
			formation, err = m.Context.Engine.FormationData(role)
			if err != nil {
				return message.Result{}, err
			}
			treasures, err = m.Context.Engine.TreasureSnapshot(role)
			if err != nil {
				return message.Result{}, err
			}
			ploys, err = m.Context.Engine.PloySnapshot(role)
			if err != nil {
				return message.Result{}, err
			}
			runes, err = m.Context.Engine.RuneSnapshot(role)
			if err != nil {
				return message.Result{}, err
			}
			inventions, err = m.Context.Engine.InventSnapshot(role)
			if err != nil {
				return message.Result{}, err
			}
		}
		relatives, err := gameplay.RelativesSnapshot(role)
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}, BeforeResponse: []proto.Push{
			{Sequence: -3, OpCode: 218000, Data: relatives},
			// MGiant.onLogin synchronously dereferences equipped treasure instances.
			// MTreasure registers this listener in onInit, before login resolves.
			{Sequence: -3, OpCode: 5013001, Data: treasures},
			// MRune.onLogin reads data synchronously as soon as the login promise
			// resolves. Its listener is registered during the earlier onInit.
			{Sequence: -3, OpCode: 20470001, Data: runes},
			// MPloy registers 50050001 in onInit. BestPloy's ensureModuleUnlock(8005)
			// red-dot init reads ployDataList during login dt; the inventory must
			// arrive before the login response unlocks those modules.
			{Sequence: -3, OpCode: 50050001, Data: ploys},
			// TimeReward.onAfterLogin immediately looks up the weekly activity.
			// MActivity registers 1001 during onInit, before login resolves.
			{Sequence: -3, OpCode: 2050001, Data: withYouData},
			{Sequence: -3, OpCode: 501607, Data: luckCardData},
			{Sequence: -3, OpCode: 1001, Data: map[string]any{"mainConfig": activities}},
		}, Pushes: append([]proto.Push{
			{Sequence: -3, OpCode: 16, Data: map[string]any{"backendConfigList": configs}},
			{Sequence: -3, OpCode: 551, Data: map[string]any{"mailList": mails}},
			{Sequence: -3, OpCode: 2090001, Data: formation},
			{Sequence: -3, OpCode: 612054, Data: inventions},
		}, honorPushes...)}, nil
	})
	r.Register("user", "logout", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Authenticated = false
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
	})
}

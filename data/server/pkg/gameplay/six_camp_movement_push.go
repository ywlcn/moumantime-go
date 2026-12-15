package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampMarchPush struct {
	World                            string
	Period, ViewerID, PlayerID, Kind int64
}

func (p *SixCampMarchPush) SharedAccount() string { return p.World }
func (p *SixCampMarchPush) Refresh(shared *storage.Role) (int, any, error) {
	v, err := readPrivate[*SixCampWorld](shared, "six-camp:world")
	if err != nil {
		return 0, nil, err
	}
	if v == nil || v.Period != p.Period {
		return 0, nil, nil
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return 0, nil, err
	}
	viewer, owner := u.ForRole(p.ViewerID), u.ForRole(p.PlayerID)
	if viewer == nil || owner == nil || v.Unions[viewer.ID] == nil || v.Unions[owner.ID] == nil || v.Unions[viewer.ID].Group != v.Unions[owner.ID].Group || v.EnteredUnion[p.ViewerID] != viewer.ID {
		return 0, nil, nil
	}
	m, err := readPrivate[*SixCampMarches](shared, fmt.Sprintf("six-camp:marches:%d", p.Period))
	if err != nil {
		return 0, nil, err
	}
	if m == nil {
		return 0, nil, nil
	}
	row := m.Rows[sixCampMarchKey(p.PlayerID, p.Kind)]
	if row == nil || row.UnionID != owner.ID {
		return 0, nil, nil
	}
	return 10230002, map[string]any{"changeSoldierList": []any{row.Info}}, nil
}

type SixCampMarchNotice struct {
	Account string
	Data    *SixCampMarchPush
}

func (e *Engine) SixCampMarchNotifications(shared *storage.Role, actorID int64, world string) ([]SixCampMarchNotice, error) {
	m, err := e.sixCampMarches(shared)
	if err != nil {
		return nil, err
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actorID)
	out := []SixCampMarchNotice{}
	if g == nil {
		return out, nil
	}
	group := v.Unions[g.ID].Group
	for _, row := range m.Rows {
		if row.Info.PlayerID != actorID || row.UnionID != g.ID {
			continue
		}
		for id, reg := range v.Unions {
			guild := u.Guilds[id]
			if reg.Group != group || guild == nil {
				continue
			}
			for pid, member := range guild.Members {
				if v.EnteredUnion[pid] != id || v.Entered[pid] != group {
					continue
				}
				out = append(out, SixCampMarchNotice{Account: member.Account, Data: &SixCampMarchPush{World: world, Period: v.Period, ViewerID: pid, PlayerID: actorID, Kind: row.Info.SoldierType}})
			}
		}
	}
	return out, nil
}

// Native map consumer receives a change list, not a bare tile state. Rebuild
// from the current group ledger so delayed notices cannot restore old owners.
type SixCampTilePush struct {
	Engine                  *Engine
	World                   string
	Period, ViewerID, Group int64
	TileGroups              map[int64][]int64
}

func (p *SixCampTilePush) SharedAccount() string { return p.World }
func (p *SixCampTilePush) Refresh(shared *storage.Role) (int, any, error) {
	v, err := readPrivate[*SixCampWorld](shared, "six-camp:world")
	if err != nil {
		return 0, nil, err
	}
	if v == nil || v.Period != p.Period {
		return 0, nil, nil
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return 0, nil, err
	}
	guild := u.ForRole(p.ViewerID)
	if guild == nil || v.Unions[guild.ID] == nil || v.Unions[guild.ID].Group != p.Group || v.EnteredUnion[p.ViewerID] != guild.ID {
		return 0, nil, nil
	}
	state, err := readPrivate[*SixCampTilesState](shared, fmt.Sprintf("six-camp:tiles:%d:%d", p.Period, p.Group))
	if err != nil {
		return 0, nil, err
	}
	if state == nil || len(state.Rows) == 0 {
		return 0, nil, nil
	}
	ids := []int64{}
	for id := range state.Rows {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	list := []any{}
	for _, id := range ids {
		tiles := p.TileGroups[id]
		if len(tiles) == 0 {
			tiles = []int64{id}
		}
		for _, tile := range tiles {
			list = append(list, map[string]any{"tileTid": tile, "newCamp": state.Rows[id].Camp})
		}
	}
	unified := false
	if p.Engine != nil {
		unified, err = p.Engine.SixCampHasUnifiedMap(shared, &storage.Role{ID: p.ViewerID})
		if err != nil {
			return 0, nil, err
		}
	}
	return 10230001, map[string]any{"changeTileList": list, "backHome": unified}, nil
}
func (e *Engine) SixCampTileNotification(shared, actor *storage.Role, world string) (*SixCampTilePush, error) {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID {
		return nil, nil
	}
	groups := map[int64][]int64{}
	for _, tile := range e.Config.Tables["SixCampTile"] {
		if tile.N("mapType") != 1 {
			continue
		}
		id := tile.N("tid")
		canonical, er := e.sixCampCanonicalTile(id)
		if er != nil {
			return nil, er
		}
		groups[canonical] = append(groups[canonical], id)
	}
	for _, tiles := range groups {
		sort.Slice(tiles, func(i, j int) bool { return tiles[i] < tiles[j] })
	}
	return &SixCampTilePush{Engine: e, World: world, Period: v.Period, ViewerID: actor.ID, Group: v.Unions[g.ID].Group, TileGroups: groups}, nil
}

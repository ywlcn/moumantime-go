package gameplay

// cnFitBoard repairs coordinates from the former 9x10 server board without
// deleting pieces or changing game progress. Valid positions take priority;
// each out-of-bounds piece takes the nearest unused point (x/y break ties).
// This is a compatibility policy, not an inferred original game mechanic.
func cnFitBoard(g *cnGame) error {
	if g == nil || g.Status == 2 {
		return nil
	}
	valid := func(p cnPiece) bool { return p.X >= 0 && p.X < cnBoardWidth && p.Y >= 0 && p.Y < cnBoardHeight }
	pieces := []*cnPiece{&g.Self}
	for i := range g.Chess {
		// The killer occupies the dead player's position; keep that relationship.
		if g.Status == 1 && g.Killer != nil && g.Chess[i].No == g.Killer.No {
			continue
		}
		pieces = append(pieces, &g.Chess[i])
	}
	for i := range g.Next {
		pieces = append(pieces, &g.Next[i])
	}
	used := map[[2]int64]bool{}
	for _, p := range pieces {
		if valid(*p) {
			used[[2]int64{p.X, p.Y}] = true
		}
	}
	for _, p := range pieces {
		if valid(*p) {
			continue
		}
		best, distance := [2]int64{}, int64(-1)
		for x := int64(0); x < cnBoardWidth; x++ {
			for y := int64(0); y < cnBoardHeight; y++ {
				if used[[2]int64{x, y}] {
					continue
				}
				d := cnAbs(p.X-x) + cnAbs(p.Y-y)
				if distance < 0 || d < distance {
					best, distance = [2]int64{x, y}, d
				}
			}
		}
		if distance < 0 {
			return Deny("chess board has no room for legacy piece")
		}
		p.X, p.Y = best[0], best[1]
		used[best] = true
	}
	if g.Status == 1 && g.Killer != nil {
		g.Killer.X, g.Killer.Y = g.Self.X, g.Self.Y
		for i := range g.Chess {
			if g.Chess[i].No == g.Killer.No {
				g.Chess[i].X, g.Chess[i].Y = g.Self.X, g.Self.Y
			}
		}
	}
	return nil
}

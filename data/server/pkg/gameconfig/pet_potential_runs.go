package gameconfig

// PetPotentialRun preserves adjacent source rows, including duplicate levels
// and interleaved pets. Loaded catalogs are immutable; callers must not edit it.
type PetPotentialRun struct {
	Pet  int64
	Rows []Row
}

func groupPetPotential(rows []Row) []PetPotentialRun {
	runs := make([]PetPotentialRun, 0)
	for _, row := range rows {
		id := row.N("pet")
		if len(runs) == 0 || runs[len(runs)-1].Pet != id {
			runs = append(runs, PetPotentialRun{Pet: id})
		}
		last := &runs[len(runs)-1]
		last.Rows = append(last.Rows, row)
	}
	return runs
}

func (c *Catalog) PetPotentialRuns() []PetPotentialRun {
	if c.petPotentialRuns != nil {
		return c.petPotentialRuns
	}
	// Hand-built mutable catalogs retain their existing behavior.
	return groupPetPotential(c.Tables["PetPotential"])
}

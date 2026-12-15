package gameconfig

// The verified catalog is immutable after Load, just like the BuildLv index.
// Keep the first matching row; missing star/level pairs must remain missing.
func (c *Catalog) indexCarLevels() {
	c.carLevels = make(map[[2]int64]Row, len(c.Tables["CarStarLevel"]))
	for _, row := range c.Tables["CarStarLevel"] {
		key := [2]int64{row.N("star"), row.N("level")}
		if _, exists := c.carLevels[key]; !exists {
			c.carLevels[key] = row
		}
	}
}

func (c *Catalog) CarLevel(star, level int64) Row {
	if c.carLevels != nil {
		return c.carLevels[[2]int64{star, level}]
	}
	// Hand-built catalogs keep their existing mutable-test behavior.
	for _, row := range c.Tables["CarStarLevel"] {
		if row.N("star") == star && row.N("level") == level {
			return row
		}
	}
	return nil
}

package tui

// AreaNames returns the English names of the areas in the order of the tab line; the digit that opens an
// area is its position plus one.
func AreaNames() []string {
	names := make([]string, 0, areaCount)
	for a := area(0); a < areaCount; a++ {
		names = append(names, a.key())
	}
	return names
}

package tui

// tickBox is the box of a ticked or unticked entry. The tick is coloured, and the characters alone tell the
// states apart.
func tickBox(ticked bool) string {
	if ticked {
		return styles.ok.Render("[x]")
	}
	return "[ ]"
}

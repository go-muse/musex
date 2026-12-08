package musicxml

// Preservation is assessed per field. A retained carrier never hides a lost sibling.
func (b *notationBuilder) performanceReportField(e *sourceElement, name string) bool {
	if i, ok := b.state.performanceIndex[e.id]; ok {
		f := performanceField(b.state.performanceDeclarations[i], name)
		return f != nil && f.Raw != nil
	}
	return false
}

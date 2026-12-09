package musicxml

// authoredReportField accounts for an actually transported scalar, including unknown raw values.
func (b *notationBuilder) authoredReportField(e *sourceElement, name string) bool {
	d := b.state.authoredDeclaration(e.id)
	if d == nil {
		return false
	}
	f := authoredField(d, name)
	return f != nil && f.Raw != nil
}

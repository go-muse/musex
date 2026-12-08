package musicxml

// Tempo attributes are retained independently of the carrier's other payload.
func tempoReportAttribute(e *sourceElement, a string) bool { return e.name == "sound" && a == "tempo" }
func (b *notationBuilder) tempoReportText(e *sourceElement) bool {
	if e.name != "words" {
		return false
	}
	for _, d := range b.state.tempoDeclarations {
		if d.Node == e.id {
			return true
		}
	}
	return false
}

// Package scalechoice supports a composer's choice of pitch collections and
// modal readings, and compares independent trial changes to a set or phrase.
// AnalyzeSections applies the same set analysis to caller-selected, possibly
// overlapping score sections. It includes sustained notes that attack before a
// section and preserves participation IDs and every original occurrence. A row
// without sounds has an unset Analysis; a nonempty row without matches has a
// valid Analysis with no groups.
//
// Prepare written or sounding pitches before analysis. The analyzer uses the
// score's actual notes without transposition. For MusicXML, the importing
// application checks each part's reported pitch mode, including fallbacks.
//
// For an existing score piece and exact musical positions start and end:
//
//	report, err := scalechoice.AnalyzeSections(piece,
//		[]scalechoice.Section{{Start: start, End: end}},
//		scalechoice.Classical(),
//		scalechoice.Options{Condition: search.Containment, Comparison: scalechoice.BySpelling})
//	if err != nil {
//		return err
//	}
//	for _, row := range report.Rows() {
//		if row.Analysis.IsValid() {
//			_ = row.Analysis.Groups()
//		}
//	}
//
// Analyses retain immutable snapshots, never live settings sources. Returned
// slices and systems belong to the caller. Copies and independent branches
// support concurrent reads; no background work or global cache is used.
package scalechoice

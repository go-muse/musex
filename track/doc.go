// Package track records an instrument-assigned part in a finite measure grid.
//
// A Track is an immutable snapshot with parallel voices, original events,
// barline fermatas and an optional measured clock. Edit and Splice publish
// only valid complete records. Sounds follows ties by note occurrence;
// Entries and At preserve notation, explicit rests and unrecorded silence.
// Sounds uses each occurrence's own end; a tie across a shorter occurrence's
// gap gives ErrTieGap on reading sounds while the written Track stays valid.
// Transformations preserve individual lengths or reject unsupported splitting
// atomically with ErrWouldLoseMark.
//
// Layout and transformation operations return a Proposal containing a new
// snapshot and independent before/after records. ExtractLine and WriteLine
// bridge notation and the independent melodic lines of package voice.
// ExtractSoundLine also returns the occurrences of each sound and accepts
// numeric durations in ties by measuring the complete sustained note.
// Instrument assignment never rebinds notes to a different settings source.
//
// Nil and zero tracks are unset. Concurrent reads and derived edits are safe;
// the assigned instrument and immutable events remain intentionally shared.
package track

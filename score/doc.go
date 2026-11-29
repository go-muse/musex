// Package score composes immutable tracks on one musical timeline and tempo map.
//
// A Score combines ordered tracks with a common musical origin and one
// positional tempo map. Each participation keeps its own finite measure grid
// and voice keys; adding the same track twice creates distinct PartID keys.
// Add, Replace and Remove derive new snapshots; AddWithoutClock and
// ReplaceWithoutClock explicitly discard a local clock. Part returns a
// clockless track, and ExtractWithMap copies the common map to its grid.
//
// At, Sounds and SoundingAt read vertical slices across the selected parts.
// SoundSeconds uses the common map with an explicit precision and rounding.
// ChangeMeter proposes a strict meter change in every part and reports
// conflicts as *Problems; CommonBarlines and BarlinePeriod compare the grids
// of several parts, and BarView displays one bar.
//
// Nil and zero scores are unset. Snapshots support concurrent reads and
// independent derived edits; returned events and tracks are detached from
// internal storage.
package score

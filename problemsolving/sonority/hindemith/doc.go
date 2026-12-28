// Package hindemith analyzes dyads, voiced chords and chord progressions
// with Paul Hindemith's harmonic theory: Series II, interval roots, the
// table of chord groups and harmonic fluctuation.
//
// # Model and sources
//
// The rules follow Paul Hindemith, Unterweisung im Tonsatz, I. Theoretischer
// Teil (1937; in English The Craft of Musical Composition, Book I): Series II
// ranks the intervals by diminishing
// harmonic value, every interval except the tritone has a root (the lower
// tone of unisons, octaves, fifths, thirds and sevenths; the upper tone of
// fourths, sixths and seconds), and the table of chord groups places every
// simultaneity into groups I-VI with subgroups. The chord root is the root
// of the strongest intra-chord interval; groups V and VI (augmented-triad
// and diminished-seventh-like content) have no root in isolation. Harmonic
// fluctuation is the rise and fall of harmonic tension along the group
// order of a progression.
//
// The rules were checked against the book. The first version of the
// package followed secondary sources: the chord-group table reproduced at
// https://digital.library.unt.edu/iiif/ark:/67531/metadc663498/m1/22/full/1200,/0/default.jpg,
// the summary at https://ux1.eiu.edu/~pdhesterman/old/analysis/hindemith.html
// and the formalization in Apostolopoulos et al., "The ontocomc Ontology: A
// Semantic Framework for Hindemith's Harmonic Theory" (CEUR Vol-4091, paper
// 16). Where they differ from the book, the book is followed: a chord of two
// perfect fourths is group V only in close position (see below), not in
// any voicing.
//
// # Tuning assumptions
//
// The theory is stated for twelve-tone equal temperament. Every operation
// takes an explicit system with twelve classes and chromatic unit 1 and
// measures intra-chord intervals by their signed distance in that system,
// reduced modulo 12: enharmonic spellings of one tempered interval (a
// diminished fifth and an augmented fourth, an augmented fifth and a minor
// sixth) are one Series II interval. Compound intervals keep their root
// side (lower or upper tone) but take the Series II position of their
// simple part; a distance of whole octaves is the octave, position 2.
//
// # Rules of this implementation
//
// Series II positions are 1 to 13: perfect unison, octave, perfect fifth,
// perfect fourth, major third, minor sixth, minor third, major sixth, major
// second, minor seventh, minor second, major seventh, tritone.
//
// Doublings never change the classification, except for a chord of two
// fourths (see below). A chord is first reduced to the lowest note of every
// pitch class. The pitch class is the position in
// the system modulo 12, not the spelling, so enharmonic doublings such as
// G♭4 and F♯5, or C4 and B♯4, are one class. Of two notes of one class at
// the same position (a unison, also in different spellings such as C♯4
// and D♭4) the first in input order stays, as for the bass. The group,
// subgroup, tritone count, best interval, root, the comparison of root and
// bass, and the fluctuation value are computed on the reduced chord only;
// higher repetitions of a tone add no interval. A doubling below the
// lowest occurrence of a tone replaces it in the reduced chord and so may
// move the bass and the root: the result is that of the reduced chord. The
// evidence still shows the whole input: Chord.Notes returns every input
// note and Chord.Dyads every input pair.
//
// The reduced chord is classified by its interval content: without a
// tritone, three different tones a major third apart (the augmented triad),
// in any voicing, are group V; otherwise absence of seconds and sevenths
// gives group I and their presence group III. A chord of one doubled tone
// (unisons and octaves only) is group I, subgroup 1, with its lowest note,
// the first of equal positions, as bass and root. With a tritone, content
// of only tritones, minor thirds and major sixths is group VI (diminished
// triad, diminished seventh and the like); otherwise absence of minor
// seconds and major sevenths gives group II and their presence group IV.
// Groups V and VI have no root; in the other groups the root is the root of
// the strongest interval of the reduced chord, and among equal best
// intervals the pair with the lower bottom note decides, so the result does
// not depend on the listing order. Each tritone of the reduced chord is one
// pair of pitch classes, so a doubled tritone member adds no tritone.
//
// A chord of two fourths, three pitch classes a, a+5 and a+10, is
// classified by all its input notes, where notes at one position, in any
// spelling, count as one note: the first in input order. It is group V
// only in close position: the middle tone a+5 at exactly one position m,
// the lowest tone a at m-5 and the highest tone a+10 at m+5, with other
// occurrences of the lowest tone below m-5 and of the highest tone above
// m+5, such as C4 F4 B♭4 or C3 C4 F4 B♭4. Any other voicing or doubling
// makes it group III: its best interval is the lowest perfect fifth among
// all input notes, doublings and compound fifths included (the lowest
// bottom note, then the lowest top note), and the root is the bottom note
// of that fifth; without a fifth the general rule of the reduced chord
// applies. So C3 G3 D4 is III.1 with root C3, and C4 F4 B♭4 C5 is III.2
// with root F4 and best interval F4-C5. The classification does not depend
// on the listing order; only the spelling of the root and of the best
// interval may, when notes at one position are spelled differently, such
// as A♯4 and B♭4.
//
// Subgroups 1 and 2 mean root equal to the bass and root above the bass;
// group II adds subgroup a (one tritone, no major second, root in the bass)
// and subgroups b1, b2, b3 (one tritone with root in the bass, one tritone
// with root above the bass, more than one tritone). Every group-II chord
// contains a major second or a minor seventh; subgroup a is the chord with
// a minor seventh and no major second.
//
// Harmonic fluctuation orders the classes I.1, I.2, II.a, II.b1, II.b2,
// II.b3, III.1, III.2, IV.1, IV.2, V, VI by rising tension; a step to a
// higher value raises tension, a step to a lower value releases it.
//
// AnalyzeTimeline applies AnalyzeChord to the selected score's actual sounding
// verticals in exact written time. Sustained ties retain every source occurrence;
// repeated attacks retain separate segments. Silence and solo passages remain
// visible with ReasonTooFewNotes and an unset Chord. Changes describe unequal
// values of directly adjacent classified segments, never a connection across
// an unclassified span or a fictitious release at the score end. Timeline
// accessors return independent Sounds and Parts, including both sides of each
// change. See examples/problemsolving/simple-operations for a complete exercise.
//
// The result is an analysis under these stated rules, not a claim about
// the composer's intention or the heard center of the music.
package hindemith

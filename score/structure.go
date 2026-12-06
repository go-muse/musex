package score

import "github.com/go-muse/musex/common/fraction"

type StructureID uint64

type StructureKind uint8

const (
	StructurePart StructureKind = iota + 1
	StructureVoice
	StructureStaff
	StructureMeasure
	StructureEvent
	StructureGroup
	StructureInstrument
	StructurePlayer
	StructureAnnotation
	StructurePrint
)

type StructureOrigin uint8

const (
	OriginAbsent StructureOrigin = iota
	OriginExplicit
	OriginDefault
	OriginDerived
	OriginUnavailable
)

type StructureBinding struct {
	Target   StructureID
	Origin   StructureOrigin
	Rule     string // nonempty for Default/Derived; identifies the applied rule
	Evidence []StructureID
}

type StructureNode struct {
	ID          StructureID
	Kind        StructureKind
	Parent      StructureID
	StaffNumber uint64 // StructureStaff only; otherwise 0
}

type StructurePoint struct {
	Measure StructureID
	Offset  fraction.Fraction // signed whole-note units, not seconds
	Order   uint64            // tie breaker at the same musical position
}

type StructureScope struct {
	Part  StructureID
	Voice StructureID
	Staff StructureID
}

type StructureOccurrence struct {
	Node  StructureID
	Part  StructureID
	Voice StructureBinding
	Staff StructureBinding
	Point *StructurePoint
}

type StructureRelationKind uint8

const (
	RelationMembership StructureRelationKind = iota + 1
	RelationChord
	RelationReference
	RelationAnchor
	RelationSpan
)

type StructureResolution uint8

const (
	ResolutionResolved StructureResolution = iota + 1
	ResolutionMissing
	ResolutionAmbiguous
	ResolutionExternal
	ResolutionUnavailable
)

type StructureRelation struct {
	ID         StructureID // ID of a distinct StructureAnnotation node
	Kind       StructureRelationKind
	From       StructureID
	Targets    []StructureID
	Resolution StructureResolution
}

type StructurePresence uint8

const (
	PresenceAbsent StructurePresence = iota
	PresenceEmpty
	PresenceValue
)

type ContextChange struct {
	Node        StructureID
	Key         string
	Scope       StructureScope
	Point       StructurePoint
	Presence    StructurePresence
	Interpreted bool
}

type StructureData struct {
	Nodes       []StructureNode
	Occurrences []StructureOccurrence
	Relations   []StructureRelation
	Context     []ContextChange
}

// Structure is an immutable score graph independent of an executable clock.
type Structure struct{ state *structureState }

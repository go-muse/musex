// Package scalechoice supports a composer's choice of pitch collections and
// modal readings, and compares independent trial changes to a set or phrase.
// Analyses retain immutable snapshots, never live settings sources. Returned
// slices and systems belong to the caller. Copies and independent branches
// support concurrent reads; no background work or global cache is used.
package scalechoice

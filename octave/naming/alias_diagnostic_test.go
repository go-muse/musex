package naming_test

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/go-muse/musex/octave/naming"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	aliasDiagnosticQuotes = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	aliasDiagnosticInts   = regexp.MustCompile(`[+-]?[0-9]+`)
)

// duplicateAliasDiagnostic checks semantic fields without fixing the sentence.
// Quoted names (including escape digits) are excluded before reading numbers.
// A long name contributes one length token, which cannot count as an octave.
func duplicateAliasDiagnostic(err error, alias string, low, high int) bool {
	if !errors.Is(err, naming.ErrDuplicateName) {
		return false
	}

	end := 0
	for end < len(alias) {
		_, size := utf8.DecodeRuneInString(alias[end:])
		if end+size > 32 {
			break
		}
		end += size
	}
	quoted := strconv.Quote(alias[:end])
	message := err.Error()
	found := false
	for _, quote := range aliasDiagnosticQuotes.FindAllString(message, -1) {
		if quote == quoted {
			found = true
		}
	}
	if !found {
		return false
	}

	rest := aliasDiagnosticQuotes.ReplaceAllString(message, " ")
	numbers := make(map[int]int)
	for _, span := range aliasDiagnosticInts.FindAllStringIndex(rest, -1) {
		// Reject numeric substrings of words, fractions, or signed tokens.
		if span[0] > 0 {
			before, _ := utf8.DecodeLastRuneInString(rest[:span[0]])
			if before == '.' || aliasNumberContinuation(before) {
				continue
			}
		}
		if span[1] < len(rest) {
			after, _ := utf8.DecodeRuneInString(rest[span[1]:])
			if aliasNumberContinuation(after) || (after == '.' && span[1]+1 < len(rest) && rest[span[1]+1] >= '0' && rest[span[1]+1] <= '9') {
				continue
			}
		}
		n, parseErr := strconv.Atoi(rest[span[0]:span[1]])
		if parseErr == nil {
			numbers[n]++
		}
	}
	if len(alias) > 32 {
		if numbers[len(alias)] == 0 {
			return false
		}
		numbers[len(alias)]--
	}

	return numbers[low] > 0 && numbers[high] > 0
}

func aliasNumberContinuation(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_+-", r)
}

// The oracle accepts different wording, delimiters, order, and signed values;
// it rejects wrong semantic fields and numeric decoys independently of naming.
func TestDuplicateAliasDiagnosticOracle(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("q", 33)
	cases := []struct {
		name, alias, message string
		low, high            int
		wrongSentinel        bool
		want                 bool
	}{
		{name: "and", alias: "a", message: `alias "a": 1 and 2`, low: 1, high: 2, want: true},
		{name: "different phrase", alias: "a", message: `alias "a": octaves 1 versus 2`, low: 1, high: 2, want: true},
		{name: "punctuation and reversed order", alias: "a", message: `alias "a": (2); [1]`, low: 1, high: 2, want: true},
		{name: "sentence punctuation", alias: "a", message: `alias "a": 1, 2.`, low: 1, high: 2, want: true},
		{name: "signed integers", alias: "a", message: `alias "a": -3 / +2`, low: -3, high: 2, want: true},
		{name: "missing number", alias: "a", message: `alias "a": 1`, low: 1, high: 2},
		{name: "wrong number", alias: "a", message: `alias "a": 1 and 3`, low: 1, high: 2},
		{name: "numeric substring", alias: "a", message: `alias "a": 11 and 2`, low: 1, high: 2},
		{name: "opposite sign", alias: "a", message: `alias "a": -1 and 2`, low: 1, high: 2},
		{name: "word digits", alias: "a", message: `alias "a": octave1 and 2`, low: 1, high: 2},
		{name: "fraction", alias: "a", message: `alias "a": 1.5 and 2`, low: 1, high: 2},
		{name: "digits only in quote", alias: "1 and 2", message: `alias "1 and 2"`, low: 1, high: 2},
		{name: "escape digits", alias: "\x01", message: `alias "\x01": 2`, low: 1, high: 2},
		{name: "escaped quote", alias: "a\"1", message: `alias "a\"1": 2`, low: 1, high: 2},
		{name: "wrong alias", alias: "a", message: `alias "b": 1 and 2`, low: 1, high: 2},
		{name: "alias substring", alias: "a", message: `alias "\"a\"": 1 and 2`, low: 1, high: 2},
		{name: "missing quote", alias: "a", message: `alias a: 1 and 2`, low: 1, high: 2},
		{name: "wrong sentinel", alias: "a", message: `alias "a": 1 and 2`, low: 1, high: 2, wrongSentinel: true},
		{name: "long annotation plus numbers", alias: long, message: strconv.Quote(long[:32]) + `... (33 bytes): 1 versus 2`, low: 1, high: 2, want: true},
		{name: "length is not octave", alias: long, message: strconv.Quote(long[:32]) + `... (33 bytes): 2`, low: 2, high: 33},
		{name: "length and octave share value", alias: long, message: strconv.Quote(long[:32]) + `... (33 bytes): 2, 33`, low: 2, high: 33, want: true},
		{name: "length digits are not substring", alias: long, message: strconv.Quote(long[:32]) + `... (33 bytes): 2`, low: 2, high: 3},
		{name: "nil error", alias: "a", low: 1, high: 2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var err error
			if tc.message != "" {
				sentinel := naming.ErrDuplicateName
				if tc.wrongSentinel {
					sentinel = naming.ErrUnnamedOctave
				}
				err = fmt.Errorf("%w: %s", sentinel, tc.message)
			}
			assert.Equal(t, tc.want, duplicateAliasDiagnostic(err, tc.alias, tc.low, tc.high))
		})
	}
}

// More than two conflicting numbers require the two minima, even when digits
// in the chosen alias or its length could disguise a missing octave number.
func TestWithAliasesDuplicateErrorSemanticNumbers(t *testing.T) {
	t.Parallel()

	for _, alias := range []string{"1 and 2", "\x01\"2", strings.Repeat("q", 33)} {
		t.Run(strconv.Quote(alias), func(t *testing.T) {
			t.Parallel()

			base := naming.MustNew(map[int]string{-3: "low", 2: "middle", 33: "high"})
			input := map[int][]string{33: {alias, "z"}, 2: {alias}, -3: {alias, "z"}}
			var first string
			for i := range 20 {
				got, err := base.WithAliases(input)
				require.Nil(t, got)
				require.ErrorIs(t, err, naming.ErrDuplicateName)
				assert.True(t, duplicateAliasDiagnostic(err, alias, -3, 2), "diagnostic: %v", err)
				if i == 0 {
					first = err.Error()
				}
				assert.Equal(t, first, err.Error())
			}
		})
	}
}

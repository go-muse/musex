package musicxml_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/format/musicxml"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRefusalKinds checks the twelve sentinels Е-1…Е-12: they are set,
// carry the contract texts and are pairwise distinct for ==, errors.Is in
// both directions (ТР-3, architecture 4.7).
func TestRefusalKinds(t *testing.T) {
	t.Parallel()

	kinds := refusalKinds()
	require.Len(t, kinds, 12)

	for _, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			t.Parallel()

			require.Error(t, kind.err)
			assert.Equal(t, kind.text, kind.err.Error())
			assert.ErrorIs(t, kind.err, kind.err)

			for _, other := range kinds {
				if other.name == kind.name {
					continue
				}
				assert.False(t, kind.err == other.err, "%s and %s must differ", kind.name, other.name)
				assert.NotErrorIs(t, kind.err, other.err, "%s must not match %s", kind.name, other.name)
				assert.NotErrorIs(t, other.err, kind.err, "%s must not match %s", other.name, kind.name)
				assert.NotEqual(t, kind.text, other.text)
			}
		})
	}
}

// TestErrorOfEachKind checks a refusal with only a kind: its text is the
// text of the kind, errors.Is finds exactly that kind and Unwrap returns
// just the kind (architecture 4.7).
func TestErrorOfEachKind(t *testing.T) {
	t.Parallel()

	kinds := refusalKinds()
	for _, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			t.Parallel()

			var err error = &musicxml.Error{Kind: kind.err}

			assert.Equal(t, kind.text, err.Error())
			assert.Equal(t, []error{kind.err}, (&musicxml.Error{Kind: kind.err}).Unwrap())
			for _, other := range kinds {
				if other.name == kind.name {
					assert.ErrorIs(t, err, other.err)
					continue
				}
				assert.NotErrorIs(t, err, other.err)
			}

			got, ok := errors.AsType[*musicxml.Error](fmt.Errorf("wrapped: %w", err))
			require.True(t, ok, "errors.AsType finds the refusal through wrapping")
			assert.True(t, got.Kind == kind.err)
		})
	}
}

// TestErrorTextAndUnwrap checks Error and Unwrap of built refusals: absent
// kind, kind outside the twelve, cause, place, setting and nil receiver
// (architecture 4.7).
func TestErrorTextAndUnwrap(t *testing.T) {
	t.Parallel()

	cause := errors.New("rule failed")
	other := errors.New("custom refusal")
	measurePlace := musicxml.Place{
		Level:          musicxml.LevelMeasure,
		PartID:         "P1",
		PartOrdinal:    1,
		MeasureOrdinal: 2,
		MeasureNumber:  "2",
		Bar:            2,
		Offset:         duration.MustNewPosition(1, 4),
		Voice:          "1",
		HasVoice:       true,
		Staff:          1,
	}

	tests := []struct {
		name string
		err  *musicxml.Error
		// text is the exact text; empty when only prefix is checked.
		text   string
		prefix string
		unwrap []error
		is     []error
		isNot  []error
	}{
		{
			name:   "no kind",
			err:    &musicxml.Error{},
			text:   "format/musicxml: import refused",
			unwrap: nil,
			isNot:  []error{musicxml.ErrNotImplemented, musicxml.ErrNoDocument},
		},
		{
			name:   "kind outside the twelve",
			err:    &musicxml.Error{Kind: other},
			text:   "custom refusal",
			unwrap: []error{other},
			is:     []error{other},
			isNot:  []error{musicxml.ErrNotImplemented},
		},
		{
			name:   "cause only",
			err:    &musicxml.Error{Cause: cause},
			prefix: "format/musicxml: import refused",
			unwrap: []error{cause},
			is:     []error{cause},
			isNot:  []error{musicxml.ErrNotImplemented},
		},
		{
			name:   "Е-3 with a cause",
			err:    &musicxml.Error{Kind: musicxml.ErrNotRead, Cause: os.ErrNotExist},
			prefix: "format/musicxml: document not read",
			unwrap: []error{musicxml.ErrNotRead, os.ErrNotExist},
			is:     []error{musicxml.ErrNotRead, os.ErrNotExist},
			isNot:  []error{musicxml.ErrNotImplemented, musicxml.ErrNoDocument},
		},
		{
			name:   "Е-8 with a cause of the rule",
			err:    &musicxml.Error{Kind: musicxml.ErrNoInstrument, Place: musicxml.Place{Level: musicxml.LevelPart, PartID: "P1", PartOrdinal: 1}, Cause: cause},
			prefix: "format/musicxml: instrument not obtained",
			unwrap: []error{musicxml.ErrNoInstrument, cause},
			is:     []error{musicxml.ErrNoInstrument, cause},
			isNot:  []error{musicxml.ErrRejected},
		},
		{
			name:   "Е-8 whose cause is a sentinel of the package",
			err:    &musicxml.Error{Kind: musicxml.ErrNoInstrument, Cause: musicxml.ErrNoDocument},
			prefix: "format/musicxml: instrument not obtained",
			unwrap: []error{musicxml.ErrNoInstrument, musicxml.ErrNoDocument},
			is:     []error{musicxml.ErrNoInstrument, musicxml.ErrNoDocument},
		},
		{
			name:   "Е-7 with a measure place",
			err:    &musicxml.Error{Kind: musicxml.ErrVoiceOverlap, Place: measurePlace},
			prefix: "format/musicxml: events of a voice overlap",
			unwrap: []error{musicxml.ErrVoiceOverlap},
			is:     []error{musicxml.ErrVoiceOverlap},
			isNot:  []error{musicxml.ErrInconsistent},
		},
		{
			name:   "Е-12 with a setting",
			err:    &musicxml.Error{Kind: musicxml.ErrInvalidSetting, Setting: musicxml.SettingInitialTempo},
			prefix: "format/musicxml: invalid setting",
			unwrap: []error{musicxml.ErrInvalidSetting},
			is:     []error{musicxml.ErrInvalidSetting},
			isNot:  []error{musicxml.ErrNotImplemented},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			text := tt.err.Error()
			if tt.text != "" {
				assert.Equal(t, tt.text, text)
			} else {
				assert.True(t, strings.HasPrefix(text, tt.prefix), "%q must start with %q", text, tt.prefix)
				assert.Greater(t, len(text), len(tt.prefix), "the details follow the text of the kind")
			}

			unwrapped := tt.err.Unwrap()
			if tt.unwrap == nil {
				assert.Nil(t, unwrapped)
			} else {
				assert.Equal(t, tt.unwrap, unwrapped)
			}
			for _, u := range unwrapped {
				assert.NotNil(t, u, "Unwrap returns no nil elements")
			}

			for _, target := range tt.is {
				assert.ErrorIs(t, tt.err, target)
			}
			for _, target := range tt.isNot {
				assert.NotErrorIs(t, tt.err, target)
			}
		})
	}
}

// TestErrorNilReceiver checks that a nil *Error has an empty text and no
// wrapped errors (architecture 4.7).
func TestErrorNilReceiver(t *testing.T) {
	t.Parallel()

	var refusal *musicxml.Error

	assert.NotPanics(t, func() {
		assert.Empty(t, refusal.Error())
		assert.Nil(t, refusal.Unwrap())
	})
}

// TestErrorTextBar checks the only contract of the details in Error: at
// the measure level the text contains "bar <N>" when Bar ≥ 0, the pickup 0
// included, and no "bar" when Bar = -1 (architecture 4.7).
func TestErrorTextBar(t *testing.T) {
	t.Parallel()

	at := func(bar int) musicxml.Place {
		p := measurePlace()
		p.Bar = bar
		return p
	}
	tests := []struct {
		name    string
		place   musicxml.Place
		bar     string
		withBar bool
	}{
		{"pickup", at(0), "bar 0", true},
		{"bar 1", at(1), "bar 1", true},
		{"bar 12", at(12), "bar 12", true},
		{"bar not known", at(-1), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			text := (&musicxml.Error{Kind: musicxml.ErrVoiceOverlap, Place: tt.place}).Error()

			assert.True(t, strings.HasPrefix(text, "format/musicxml: events of a voice overlap"), text)
			if tt.withBar {
				assert.Contains(t, text, tt.bar)
			} else {
				assert.NotContains(t, text, "bar")
			}
		})
	}
}

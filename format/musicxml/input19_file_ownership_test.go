//go:build darwin || linux

package musicxml_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-muse/musex/format/musicxml"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInput19FileWrapperClosesItsOwnDescriptor(t *testing.T) {
	// The helper observes only matching descriptors in this test process. A
	// unique fixture path makes this independent of other tests' open files.
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"success.musicxml", `<opus/>`, true},
		{"failure.musicxml", `<opus>`, false},
		{"success.mxl", string(input19Archive(t, input19Container(`<rootfile full-path="main.xml"/>`), input19Entry{"main.xml", `<opus/>`})), true},
		{"failure.mxl", "not ZIP", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.name)
			require.NoError(t, os.WriteFile(path, []byte(tc.body), 0o600))
			path, err := filepath.EvalSymlinks(path)
			require.NoError(t, err)
			// Validate the observer with an independently owned open descriptor,
			// then close it before the import being checked.
			f, err := os.Open(path)
			require.NoError(t, err)
			require.Positive(t, input19MatchingDescriptors(t, path))
			require.NoError(t, f.Close())
			require.Zero(t, input19MatchingDescriptors(t, path))
			r, err := musicxml.ImportFile(path)
			if tc.valid {
				require.NoError(t, err)
				require.NotNil(t, r)
			} else {
				require.ErrorIs(t, err, musicxml.ErrNotRead)
				assert.Nil(t, r)
			}
			assert.Zero(t, input19MatchingDescriptors(t, path), "ImportFile leaked its file on return")
		})
	}
}

// Command harmony-verticals checks two sounding verticals in a MusicXML
// fragment and in its counterpart built with the MuseX Go API.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/go-muse/musex/common/fraction"
	"github.com/go-muse/musex/duration"
	"github.com/go-muse/musex/tempo"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		// Still report failure through the exit code if stderr is unavailable.
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: harmony-verticals <path.musicxml>")
	}

	quarter, err := duration.NewWritten(duration.Quarter, 0)
	if err != nil {
		return fmt.Errorf("create quarter-note duration: %w", err)
	}
	initial, err := tempo.New(quarter, fraction.FromInt(120))
	if err != nil {
		return fmt.Errorf("create initial tempo: %w", err)
	}
	imported, err := importScore(args[0], initial)
	if err != nil {
		return fmt.Errorf("MusicXML %q: %w", args[0], err)
	}
	direct, err := buildScore(quarter, initial)
	if err != nil {
		return fmt.Errorf("build score in Go: %w", err)
	}

	// Each pass has to match the reference, so both can fail even if they agree.
	expected := referenceVerticals()
	var lines []string
	for _, pass := range []struct {
		name string
		data labeledScore
	}{
		{"MusicXML", imported},
		{"Go", direct},
	} {
		for _, want := range expected {
			got, err := analyzeVertical(pass.data, want.position)
			if err == nil {
				err = got.check(want)
			}
			if err != nil {
				return fmt.Errorf("%s @%s: %w", pass.name, want.label, err)
			}
			line, err := got.format()
			if err != nil {
				return fmt.Errorf("%s @%s: format result: %w", pass.name, want.label, err)
			}
			lines = append(lines, fmt.Sprintf("%s @%s | %s", pass.name, want.label, line))
		}
	}
	lines = append(lines, "OK")
	if _, err := fmt.Fprintln(out, strings.Join(lines, "\n")); err != nil {
		return fmt.Errorf("write results: %w", err)
	}
	return nil
}

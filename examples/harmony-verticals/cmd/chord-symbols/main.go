// Command chord-symbols compares MusicXML harmony marks with sounding notes.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/go-muse/musex/format/musicxml"
	"github.com/go-muse/musex/harmony"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: chord-symbols <score.musicxml|score.mxl>")
	}
	imported, err := musicxml.ImportFile(args[0])
	if err != nil {
		return fmt.Errorf("read %q: %w", args[0], err)
	}
	for _, part := range imported.Parts {
		for _, mark := range part.Harmonies {
			id := mark.ID()
			comparison, err := imported.CompareHarmony(id)
			if err != nil {
				return fmt.Errorf("compare harmony %d/%d/%d: %w", id.Part, id.Measure, id.Ordinal, err)
			}
			if _, err := fmt.Fprintf(out, "%d/%d/%d %s %s\n", id.Part, id.Measure, id.Ordinal,
				firstSymbol(comparison.Analysis), comparison.Status); err != nil {
				return fmt.Errorf("write results: %w", err)
			}
		}
	}
	return nil
}

func firstSymbol(analysis *harmony.Analysis) string {
	if analysis != nil {
		for _, reading := range analysis.Readings {
			if reading.Symbol != "" {
				return reading.Symbol
			}
		}
	}
	return "-"
}

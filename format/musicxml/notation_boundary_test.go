package musicxml_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotationPartSymbolUint64Singleton(t *testing.T) {
	const childKey = "MUSEX_T3610_PART_SYMBOL_CHILD"
	if input := os.Getenv(childKey); input != "" {
		text, root, ok := strings.Cut(input, ",")
		require.True(t, ok)
		number, err := strconv.ParseUint(text, 10, 64)
		require.NoError(t, err)
		fixture := onePart(measureN("1", attributes(divisions("1"), timeSig("4", "4"),
			fmt.Sprintf(`<part-symbol top-staff="%d" bottom-staff="%d">brace</part-symbol>`, number, number)), measureRest("4").String()))
		n := notationImport(t, fixture, root == "timewise").Notation
		s := notationStructure(t, n)
		groups, err := n.StaffGroups()
		require.NoError(t, err)
		require.Len(t, groups, 1)
		assert.Equal(t, new(number), groups[0].TopStaff)
		assert.Equal(t, new(number), groups[0].BottomStaff)
		relation := notationRelation(t, s, groups[0].Node, score.RelationMembership)
		assert.Equal(t, score.ResolutionResolved, relation.Resolution)
		require.Len(t, relation.Targets, 1, "an inclusive singleton has exactly one member")
		staff, found, err := s.Node(relation.Targets[0])
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, score.StructureStaff, staff.Kind)
		assert.Equal(t, number, staff.StaffNumber)
		assert.Equal(t, notationID(t, n, "P1"), staff.Parent)
		notationProblem(t, n, groups[0].Node, "staff-outside-declaration")
		return
	}

	t.Parallel()
	executable, err := os.Executable()
	require.NoError(t, err)
	for _, number := range []uint64{2, ^uint64(0)} {
		for _, root := range []string{"partwise", "timewise"} {
			t.Run(fmt.Sprintf("%d/%s", number, root), func(t *testing.T) {
				t.Parallel()
				// This watchdog bounds only test infrastructure for a possibly
				// nonterminating import. It is not a product latency requirement.
				// CommandContext kills the child on cancellation; CombinedOutput
				// waits for its exit and reaps it before the test can finish.
				ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, executable, "-test.run=^TestNotationPartSymbolUint64Singleton$", "-test.count=1")
				cmd.Env = append(os.Environ(), childKey+"="+fmt.Sprintf("%d,%s", number, root), "GOMEMLIMIT=32MiB")
				cmd.WaitDelay = time.Second
				output, err := cmd.CombinedOutput()
				require.NoError(t, ctx.Err(), "import did not finish; child was killed and reaped: %s", output)
				require.NoError(t, err, "%s", output)
			})
		}
	}
}

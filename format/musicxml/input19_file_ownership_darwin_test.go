package musicxml_test

import (
	"bytes"
	"os"
	"strconv"
	"syscall"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"
)

func input19MatchingDescriptors(t *testing.T, path string) int {
	t.Helper()
	entries, err := os.ReadDir("/dev/fd")
	require.NoError(t, err)
	n := 0
	for _, entry := range entries {
		fd, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		var buf [4096]byte
		_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(syscall.F_GETPATH), uintptr(unsafe.Pointer(&buf[0])))
		// Pipes and closed descriptors have no pathname. The positive control
		// in the caller proves that regular fixture descriptors are visible.
		if errno != 0 {
			continue
		}
		end := bytes.IndexByte(buf[:], 0)
		if end < 0 {
			end = len(buf)
		}
		if string(buf[:end]) == path {
			n++
		}
	}
	return n
}

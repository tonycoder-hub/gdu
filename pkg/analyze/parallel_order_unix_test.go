//go:build !windows && !plan9

package analyze

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// "one" sorts before "two" and is given enough files to finish walking last.
// The hard link is still charged to it. The pad files alone already exceed
// the shared file, so the assertion has to include that file exactly.
func TestParallelScanCountsHardLinkOnTheFirstDirectoryRead(t *testing.T) {
	root := t.TempDir()
	slow := filepath.Join(root, "one")
	fast := filepath.Join(root, "two")
	require.NoError(t, os.Mkdir(slow, 0o755))
	require.NoError(t, os.Mkdir(fast, 0o755))
	data := filepath.Join(slow, "data")
	writeSized(t, data, 100_000, zeroTime)
	for i := range 200 {
		require.NoError(t, os.WriteFile(filepath.Join(slow, "f"+strconv.Itoa(i)), []byte("x"), 0o600))
	}
	require.NoError(t, os.Link(data, filepath.Join(fast, "data")))

	var pads int64
	for i := range 200 {
		pads += usageOf(t, filepath.Join(slow, "f"+strconv.Itoa(i)))
	}
	fileUsage := usageOf(t, data)
	scanned := CreateAnalyzer().AnalyzeDir(context.Background(), root, Options{}).(*Dir)
	scanned.UpdateStats(false)

	assert.Equal(t, usageOf(t, slow)+pads+fileUsage, childDir(t, scanned, "one").GetUsage())
	assert.Equal(t, usageOf(t, fast), childDir(t, scanned, "two").GetUsage())
}

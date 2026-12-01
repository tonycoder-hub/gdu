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

// The directory that was read first is given enough entries to finish walking
// last. The hard link is still charged to it, not to the directory whose walk
// finished first.
func TestParallelScanCountsHardLinkOnTheFirstDirectoryRead(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, "one"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(root, "two"), 0o755))

	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	require.Len(t, dirs, 2)
	slow, fast := dirs[0], dirs[1]

	data := filepath.Join(root, slow, "data")
	writeSized(t, data, 100_000, zeroTime)
	for i := range 200 {
		require.NoError(t, os.WriteFile(
			filepath.Join(root, slow, "f"+strconv.Itoa(i)), []byte("x"), 0o600,
		))
	}
	require.NoError(t, os.Link(data, filepath.Join(root, fast, "data")))

	fileUsage := usageOf(t, data)
	scanned := CreateAnalyzer().AnalyzeDir(context.Background(), root, Options{}).(*Dir)
	scanned.UpdateStats(false)

	assert.GreaterOrEqual(t, childDir(t, scanned, slow).GetUsage(), fileUsage)
	assert.Less(t, childDir(t, scanned, fast).GetUsage(), fileUsage)
}

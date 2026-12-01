package analyze

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A parallel scan meets subdirectories in read order, then attaches each one
// when its walk finishes. Totals charge a hard-linked file to the first of
// its links in that list, so the list has to stay in read order: completion
// order changes which directory is charged when the scan is repeated, as it
// is on refresh.
func TestHardLinkUsageFollowsReadOrderNotCompletionOrder(t *testing.T) {
	a := &BaseAnalyzer{}
	a.Init()
	sink := newTreeSink(a)

	root, ok := sink.openDir(nil, "/rsnapshot", true)
	require.True(t, ok)
	// A file is recorded before any subdirectory, as the walk does.
	root.AddFile(&File{Name: "readme", Size: 3, Usage: 3, Parent: root})

	first, ok := sink.openDir(root, "/rsnapshot/daily.0", false)
	require.True(t, ok)
	second, ok := sink.openDir(root, "/rsnapshot/daily.1", false)
	require.True(t, ok)
	third, ok := sink.openDir(root, "/rsnapshot/daily.2", false)
	require.True(t, ok)
	first.Dev, second.Dev, third.Dev = 1, 1, 1

	for _, dir := range []*Dir{first, second, third} {
		dir.AddFile(&File{
			Name: "data", Flag: 'H', Size: 100, Usage: 4096, Mli: 7, Parent: dir,
		})
	}

	// Finishing order is the reverse of the order the directories were read.
	sink.addDir(root, third)
	sink.addDir(root, first)
	sink.addDir(root, second)
	sink.closeDir(root)
	root.UpdateStats(false)

	require.Len(t, root.Files, 4)
	assert.Equal(t, "readme", root.Files[0].GetName())
	assert.Equal(t, "daily.0", root.Files[1].GetName())
	assert.Equal(t, "daily.1", root.Files[2].GetName())
	assert.Equal(t, "daily.2", root.Files[3].GetName())
	assert.Equal(t, int64(4096), first.GetUsage(), "the first directory read keeps the file")
	assert.Equal(t, int64(0), second.GetUsage())
	assert.Equal(t, int64(0), third.GetUsage())
	assert.Equal(t, int64(3+4096), root.GetUsage(), "the file is counted once")
}

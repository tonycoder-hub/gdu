package analyze

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A raw path comparison meets a/child after the sibling a-b, because '-'
// sorts before '/'. The walk finishes a directory before its next sibling.
func TestLinkMeetOrderFinishesADirectoryBeforeTheNextSibling(t *testing.T) {
	root := "/r"
	file := linkMeetOrderOf(root, "/r/a", "z")
	child := linkMeetOrderOf(root, "/r/a/child", "f")
	sibling := linkMeetOrderOf(root, "/r/a-b", "f")

	assert.True(t, file.before(child), "a file comes before a directory inside its parent")
	assert.True(t, child.before(sibling), "a/child is met before the sibling a-b")
	assert.True(t, file.before(sibling))
}

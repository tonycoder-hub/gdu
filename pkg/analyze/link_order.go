package analyze

import (
	"path/filepath"
	"strings"
)

// linkMeetOrder is where a depth-first, name-ordered walk meets a file.
// dirs are the directory names under the scan root, outer first, and name
// is the file. Files of a directory come before files of a directory inside
// it, and sibling directories are met in name order.
type linkMeetOrder struct {
	dirs []string
	name string
}

func linkMeetOrderOf(root, dir, name string) linkMeetOrder {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || rel == "" {
		return linkMeetOrder{name: name}
	}
	return linkMeetOrder{dirs: strings.Split(rel, string(filepath.Separator)), name: name}
}

func (a linkMeetOrder) before(b linkMeetOrder) bool {
	n := min(len(a.dirs), len(b.dirs))
	for i := range n {
		if a.dirs[i] != b.dirs[i] {
			return a.dirs[i] < b.dirs[i]
		}
	}
	if len(a.dirs) != len(b.dirs) {
		return len(a.dirs) < len(b.dirs)
	}
	return a.name < b.name
}

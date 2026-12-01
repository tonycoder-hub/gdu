package analyze

import (
	"context"
	"os"
	"path/filepath"
	"sync"
)

var pathSep = string(os.PathSeparator)

var _ Analyzer = (*TopDirAnalyzer)(nil)

// TopDirAnalyzer implements Analyzer
// It doesn't return the full directory structure, only the top level directory,
// thus is suitable only for non-interactive mode.
// It keeps only the totals of the directories below the top level.
type TopDirAnalyzer struct {
	BaseAnalyzer
}

// CreateTopDirAnalyzer returns Analyzer
func CreateTopDirAnalyzer() *TopDirAnalyzer {
	a := &TopDirAnalyzer{}
	a.Init()
	return a
}

// AnalyzeDir analyzes given path
func (a *TopDirAnalyzer) AnalyzeDir(ctx context.Context, path string, opts Options) Node {
	s := a.begin(ctx, opts)
	sink := &topDirSink{scan: s, root: path}
	dir := walkTree[*topDirNode](&a.BaseAnalyzer, s, sink, path, true).dir
	sink.keepFirstHardLinks(dir)
	return dir
}

// topDirNode is a directory of a top-dir scan: the scanned root, listing its
// entries, or a directory below it, keeping only its totals.
type topDirNode struct {
	// dir is set for the root, and totals for the others
	dir    *SimpleDir
	totals *runningTotals
	name   string
	path   string
	// top is the root entry whose totals include this directory
	top string
}

// topLinkHit is one hard link met while a top-dir scan was walking in parallel.
type topLinkHit struct {
	key      inodeKey
	order    linkMeetOrder
	size     int64
	usage    int64
	top      string
	rootFile bool
	// counted is the copy whose size was added while the walk ran. The walk
	// measures that one only; keepFirstHardLinks moves it if a name-ordered
	// walk would have met another copy first.
	counted bool
}

// topDirSink lists the entries of the scanned root, with the totals of each
// of its subdirectories.
type topDirSink struct {
	scan *scan
	root string
	// mu guards the entries of the root, to which its subdirectories are
	// added by the goroutines walking them, and hits
	mu   sync.Mutex
	hits []topLinkHit
}

func (s *topDirSink) openDir(parent *topDirNode, path string, root bool) (*topDirNode, bool) {
	if root {
		return &topDirNode{path: path, dir: &SimpleDir{
			SimpleFile: SimpleFile{Name: filepath.Base(path), IsDir: true, ItemCount: 1},
			BasePath:   filepath.Dir(path),
		}}, true
	}
	node := &topDirNode{name: filepath.Base(path), path: path}
	if parent != nil && parent.dir == nil {
		node.top = parent.top
	} else {
		node.top = node.name
	}
	return node, true
}

func (s *topDirSink) readDir(node *topDirNode, path string, err error, entries int) {
	mtime, ownUsage, _ := dirStats(path)
	if node.dir == nil {
		node.totals = newRunningTotals(mtime, ownUsage)
		node.totals.setFlag(getDirFlag(err, entries))
		return
	}
	node.dir.Flag = getDirFlag(err, entries)
	node.dir.Mtime, node.dir.OwnUsage = mtime, ownUsage
	node.dir.Files = make([]SimpleFile, 0, entries)
}

func (s *topDirSink) resolveOptions(*topDirNode) resolveOptions {
	// The first goroutine to meet a hard link is the one measured, so a
	// shared extent is not read twice. keepFirstHardLinks moves that
	// measurement if another copy sorts first.
	return resolveOptions{links: &s.scan.links}
}

func (s *topDirSink) addFile(node *topDirNode, entry *fileEntry) int64 {
	size, usage := entry.info.Size(), entry.usage
	if entry.duplicate {
		size, usage = 0, 0
	}
	if entry.link != (inodeKey{}) {
		s.noteLink(node, entry, size, usage)
	}
	if node.dir == nil {
		node.totals.addEntry(1, size, usage, entry.info.ModTime(), entry.flag, false)
		return usage
	}

	file := SimpleFile{
		Name:           entry.name,
		Mtime:          entry.info.ModTime(),
		Flag:           entry.flag,
		Size:           entry.info.Size(),
		Usage:          entry.usage,
		Symlink:        entry.symlink,
		ItemCount:      1,
		alreadyCounted: entry.duplicate,
	}
	s.mu.Lock()
	node.dir.Files = append(node.dir.Files, file)
	s.mu.Unlock()
	if file.alreadyCounted {
		return 0
	}
	return file.Usage
}

func (s *topDirSink) noteLink(node *topDirNode, entry *fileEntry, size, usage int64) {
	hit := topLinkHit{
		key:     entry.link,
		order:   linkMeetOrderOf(s.root, node.path, entry.name),
		size:    size,
		usage:   usage,
		counted: !entry.duplicate,
	}
	if node.dir != nil {
		hit.rootFile = true
		hit.top = entry.name
	} else {
		hit.top = node.top
	}
	s.mu.Lock()
	s.hits = append(s.hits, hit)
	s.mu.Unlock()
}

// keepFirstHardLinks moves each hard link's counted size to the copy a
// name-ordered walk would have met first.
func (s *topDirSink) keepFirstHardLinks(root *SimpleDir) {
	if len(s.hits) == 0 || root == nil {
		return
	}
	best := make(map[inodeKey]int, len(s.hits))
	counted := make(map[inodeKey]int, len(s.hits))
	for i := range s.hits {
		hit := &s.hits[i]
		j, ok := best[hit.key]
		if !ok || hit.order.before(s.hits[j].order) {
			best[hit.key] = i
		}
		if hit.counted {
			counted[hit.key] = i
		}
	}
	index := make(map[string]int, len(root.Files))
	for i := range root.Files {
		index[root.Files[i].Name] = i
	}
	for key, want := range best {
		have, ok := counted[key]
		if !ok || have == want {
			continue
		}
		size, usage := s.hits[have].size, s.hits[have].usage
		s.shiftLink(root, index, &s.hits[have], size, usage, -1)
		s.shiftLink(root, index, &s.hits[want], size, usage, 1)
	}
}

// shiftLink adds sign times size and usage to the root entry that holds hit.
// A root file is included or left out of the totals; a directory's totals
// change by that amount.
func (s *topDirSink) shiftLink(root *SimpleDir, index map[string]int, hit *topLinkHit, size, usage, sign int64) {
	at, ok := index[hit.top]
	if !ok {
		return
	}
	if hit.rootFile {
		root.Files[at].alreadyCounted = sign < 0
		return
	}
	root.Files[at].Size += sign * size
	root.Files[at].Usage += sign * usage
}

func (s *topDirSink) fileError(node *topDirNode) {
	if node.dir == nil {
		node.totals.setFlag('!')
		return
	}
	s.mu.Lock()
	node.dir.Flag = '!'
	s.mu.Unlock()
}

func (s *topDirSink) entriesDone(*topDirNode) {}

func (s *topDirSink) closeDir(*topDirNode) {}

func (s *topDirSink) addDir(parent, child *topDirNode) {
	itemCount, size, usage, mtime, flag := child.totals.result(s.scan.filteringFiles())
	if parent.dir == nil {
		parent.totals.addEntry(itemCount, size, usage, mtime, flag, true)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	parent.dir.Files = append(parent.dir.Files, SimpleFile{
		Name:      child.name,
		Mtime:     mtime,
		Flag:      flag,
		Size:      size,
		Usage:     usage,
		ItemCount: itemCount,
		IsDir:     true,
	})
}

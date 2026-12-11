package fontstore

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// DiskCache is a filesystem-backed Cache. Font files are written as
// <dir>/<family>.ttf, with the family name lower-cased and spaces
// replaced by hyphens.
//
// **invariant:** dir exists and is writable by the time any Put is called;
// New panics early if the directory cannot be created.
type DiskCache struct {
	dir string
	mu  sync.RWMutex
}

// NewDiskCache returns a DiskCache rooted at dir, creating it if needed.
func NewDiskCache(dir string) (*DiskCache, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &DiskCache{dir: dir}, nil
}

func (d *DiskCache) path(family string) string {
	name := strings.ToLower(strings.ReplaceAll(family, " ", "-")) + ".ttf"
	return filepath.Join(d.dir, name)
}

// Get returns the cached bytes for family, or (nil, false) if not cached.
func (d *DiskCache) Get(family string) ([]byte, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	b, err := os.ReadFile(d.path(family))
	if err != nil {
		return nil, false
	}
	return b, true
}

// Put writes the font bytes to disk. Concurrent calls for the same family
// are serialized by the write lock.
func (d *DiskCache) Put(family string, data []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return os.WriteFile(d.path(family), data, 0o644)
}

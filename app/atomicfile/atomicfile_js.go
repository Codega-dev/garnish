//go:build js

package atomicfile

import "os"

// Write is the browser-build fallback. The browser has no durable local
// filesystem for these files, so it delegates to os.WriteFile.
func Write(path string, data []byte, perm os.FileMode) error {
	return os.WriteFile(path, data, perm)
}

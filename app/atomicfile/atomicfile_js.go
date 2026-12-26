//go:build js

package atomicfile

import "os"

// Write is os.WriteFile in the browser build, where that is atomic: the file system
// (app/projectfs) stores files only while no Go code runs.
func Write(path string, data []byte, perm os.FileMode) error {
	return os.WriteFile(path, data, perm)
}

//go:build !js

package projectfs

import (
	"context"
	"errors"
	"io/fs"
)

// Supported reports whether there is a file system of the browser.
func Supported() bool { return false }

// Mount fails with errors.ErrUnsupported on native builds.
func Mount(context.Context, string) error { return errors.ErrUnsupported }

// Unmount does nothing on native builds, where nothing is ever mounted.
func Unmount(context.Context) error { return nil }

// Flush does nothing on native builds, where the system keeps what was written.
func Flush(context.Context) error { return nil }

// Erase fails with errors.ErrUnsupported on native builds.
func Erase(context.Context) error { return errors.ErrUnsupported }

// Pending is false on native builds.
func Pending() bool { return false }

// Persistent is true on native builds: files are on a disk.
func Persistent() bool { return true }

// LastError is nil on native builds.
func LastError() error { return nil }

// SetUnsent does nothing on native builds.
func SetUnsent(bool) {}

// SetUnsaved does nothing on native builds.
func SetUnsaved(bool) {}

// Swap fails with errors.ErrUnsupported on native builds.
func Swap(string, string, fs.FileInfo) (bool, error) { return false, errors.ErrUnsupported }

// OnChange never calls fn on native builds.
func OnChange(fn func()) (stop func()) { return func() {} }

// OnStatus never calls fn on native builds.
func OnStatus(fn func()) (stop func()) { return func() {} }

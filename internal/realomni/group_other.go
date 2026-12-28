//go:build !unix

package realomni

import "syscall"

func ownGroup() *syscall.SysProcAttr { return nil }

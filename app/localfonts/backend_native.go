//go:build !js

package localfonts

import "context"

type nativeBackend struct{}

func newBackend() Backend { return nativeBackend{} }

func newDefaultClient() *Client { return NewClient(newBackend()) }

func (nativeBackend) Supported() bool { return false }

func (nativeBackend) Permission(context.Context) (Permission, error) {
	return PermissionDenied, ErrUnavailable
}

func (nativeBackend) Request(context.Context) (Permission, error) {
	return PermissionDenied, ErrUnavailable
}

func (nativeBackend) Fonts(context.Context) ([]Font, error) { return nil, ErrUnavailable }

func (nativeBackend) File(context.Context, Font) ([]byte, error) { return nil, ErrUnavailable }

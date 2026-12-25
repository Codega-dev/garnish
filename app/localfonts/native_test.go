//go:build !js

package localfonts

import "testing"

func TestNativeUnsupported(t *testing.T) {
	c := NewClient(nativeBackend{})
	if c.Supported() {
		t.Fatal("native backend reports supported")
	}
}

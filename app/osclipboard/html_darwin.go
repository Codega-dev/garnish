//go:build darwin && !ios && cgo

package osclipboard

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>

static char *pasteboard_html(void) {
	@autoreleasepool {
		NSString *s = [[NSPasteboard generalPasteboard] stringForType:NSPasteboardTypeHTML];
		return s == nil ? NULL : strdup(s.UTF8String);
	}
}

static int pasteboard_set(const char *text, const char *html) {
	@autoreleasepool {
		NSPasteboard *board = [NSPasteboard generalPasteboard];
		[board clearContents];
		return [board setString:@(text) forType:NSPasteboardTypeString] && [board setString:@(html) forType:NSPasteboardTypeHTML];
	}
}
*/
import "C"
import (
	"errors"
	"unsafe"

	"github.com/ricochet2200/glimmer/clipboard"
)

var (
	_ clipboard.HTMLReader = osClipboard{}
	_ clipboard.HTMLWriter = osClipboard{}
)

// GetHTML implements clipboard.HTMLReader.
func (osClipboard) GetHTML() (string, bool) {
	s := C.pasteboard_html()
	if s == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(s))
	html := C.GoString(s)
	return html, html != ""
}

// SetHTML implements clipboard.HTMLWriter.
func (osClipboard) SetHTML(text, html string) error {
	t, h := C.CString(text), C.CString(html)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(h))
	if C.pasteboard_set(t, h) == 0 {
		return errors.New("the clipboard did not take the text")
	}
	return nil
}

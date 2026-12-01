package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#include <stdlib.h>

// Shows the item selected in a Finder window of the folder that holds it.
static void revealInFinder(const char *path) {
	NSString *p = [NSString stringWithUTF8String:path];
	if (p == nil) return;
	NSURL *u = [NSURL fileURLWithPath:p];
	dispatch_async(dispatch_get_main_queue(), ^{
		[[NSWorkspace sharedWorkspace] activateFileViewerSelectingURLs:@[ u ]];
	});
}
*/
import "C"

import "unsafe"

// revealInFileManager shows dir selected in a Finder window of its parent.
func revealInFileManager(dir string) error {
	p := C.CString(dir)
	defer C.free(unsafe.Pointer(p))
	C.revealInFinder(p)
	return nil
}

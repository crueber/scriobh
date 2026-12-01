//go:build darwin && cgo

package opener

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework Foundation
#import <AppKit/AppKit.h>
#include <stdlib.h>

// Opens the address in its default application, in this process: no program is started with it as an argument.
static int openAddress(const char *s) {
	@autoreleasepool {
		NSString *str = [NSString stringWithUTF8String:s];
		if (str == nil) return 0;
		NSURL *u = [NSURL URLWithString:str];
		if (u == nil) return 0;
		return [[NSWorkspace sharedWorkspace] openURL:u] ? 1 : 0;
	}
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func open(address string) error {
	s := C.CString(address)
	defer C.free(unsafe.Pointer(s))
	if C.openAddress(s) != 1 {
		return errors.New("opener: the system did not open the address")
	}
	return nil
}

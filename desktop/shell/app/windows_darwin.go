//go:build darwin && dev

package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework CoreGraphics
#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#include <unistd.h>
#include <stdio.h>

// Windows AppKit knows in this process: all of them, and those on screen. classes gets each one's class name and
// whether it is visible, for the record.
static void appKitWindows(int *all, int *visible, char *classes, int size) {
	*all = 0; *visible = 0;
	NSMutableArray *names = [NSMutableArray array];
	for (NSWindow *w in [NSApp windows]) {
		(*all)++;
		if ([w isVisible]) (*visible)++;
		[names addObject:[NSString stringWithFormat:@"%@%@", NSStringFromClass([w class]), [w isVisible] ? @"" : @"(hidden)"]];
	}
	snprintf(classes, size, "%s", [[names componentsJoinedByString:@","] UTF8String]);
}

// Windows the window server has on screen for this process at the normal level, whoever made them.
static int serverWindows(void) {
	CFArrayRef list = CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly, kCGNullWindowID);
	if (list == NULL) return -1;
	int n = 0;
	pid_t me = getpid();
	for (CFIndex i = 0; i < CFArrayGetCount(list); i++) {
		NSDictionary *info = (NSDictionary *)CFArrayGetValueAtIndex(list, i);
		if ([info[(id)kCGWindowOwnerPID] intValue] == me && [info[(id)kCGWindowLayer] intValue] == 0) n++;
	}
	CFRelease(list);
	return n;
}
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// nativeWindows describes the windows of this process as AppKit and the window server see them, independent of
// what Wails knows about.
func nativeWindows() string {
	return application.InvokeSyncWithResult(func() string {
		var all, visible C.int
		classes := make([]byte, 512)
		C.appKitWindows(&all, &visible, (*C.char)(unsafe.Pointer(&classes[0])), C.int(len(classes)))
		return fmt.Sprintf("appkit-visible=%d server-on-screen=%d appkit=%d [%s]", int(visible), int(C.serverWindows()), int(all), C.GoString((*C.char)(unsafe.Pointer(&classes[0]))))
	})
}

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

@interface SCDelegate : NSObject <NSApplicationDelegate>
@end
@implementation SCDelegate
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app { return YES; }
@end

static void sc_show(const char *url) {
	@autoreleasepool {
		NSApplication *app = [NSApplication sharedApplication];
		[app setActivationPolicy:NSApplicationActivationPolicyRegular];
		SCDelegate *d = [SCDelegate new];
		[app setDelegate:d];

		NSMenu *bar = [NSMenu new];
		NSMenuItem *appItem = [NSMenuItem new];
		[bar addItem:appItem];
		NSMenu *appMenu = [NSMenu new];
		[appMenu addItemWithTitle:@"Hide Sidecar" action:@selector(hide:) keyEquivalent:@"h"];
		[appMenu addItem:[NSMenuItem separatorItem]];
		[appMenu addItemWithTitle:@"Quit Sidecar" action:@selector(terminate:) keyEquivalent:@"q"];
		[appItem setSubmenu:appMenu];
		NSMenuItem *editItem = [NSMenuItem new];
		[bar addItem:editItem];
		NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
		[edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
		[edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
		[edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
		[edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
		[editItem setSubmenu:edit];
		[app setMainMenu:bar];

		NSWindow *win = [[NSWindow alloc]
			initWithContentRect:NSMakeRect(0, 0, 1120, 780)
			styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
			backing:NSBackingStoreBuffered defer:NO];
		[win setTitle:@"Sidecar"];
		[win center];
		[win setReleasedWhenClosed:NO];
		WKWebView *view = [[WKWebView alloc] initWithFrame:[[win contentView] bounds] configuration:[WKWebViewConfiguration new]];
		[view setAutoresizingMask:NSViewWidthSizable | NSViewHeightSizable];
		[win setContentView:view];
		[view loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:[NSString stringWithUTF8String:url]]]];
		[win makeKeyAndOrderFront:nil];
		[app activateIgnoringOtherApps:YES];
		[app run];
	}
}
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"unsafe"
)

func init() { runtime.LockOSThread() }

func show(url string) error {
	cu := C.CString(url)
	defer C.free(unsafe.Pointer(cu))
	C.sc_show(cu)
	return nil
}

func hide(*exec.Cmd) {}

func fail(err error) { fmt.Fprintln(os.Stderr, "Sidecar:", err) }

// Sidecar's window and menu bar icon on macOS.

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "_cgo_export.h"

@interface SCApp : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate>
@property(strong) NSWindow *window;
@property(strong) WKWebView *view;
@property(strong) NSStatusItem *item;
@end

static SCApp *sc_app;
static BOOL sc_quit_pending;

static BOOL sc_is_local(NSURL *u) {
	NSString *s = u.scheme, *h = u.host;
	if ([s isEqualToString:@"about"]) return YES;
	return [s isEqualToString:@"http"] &&
	       ([h isEqualToString:@"127.0.0.1"] || [h isEqualToString:@"localhost"] || [h isEqualToString:@"::1"]);
}

static void sc_open_external(NSURL *u) {
	if (u && ([u.scheme isEqualToString:@"http"] || [u.scheme isEqualToString:@"https"]))
		goOpenExternal((char *)u.absoluteString.UTF8String);
}

@implementation SCApp

- (void)showWindow:(id)sender {
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	[self.window makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];
}

- (void)openInBrowser:(id)sender { goOpenInBrowser(); }
- (void)quitSidecar:(id)sender { goQuit(); }

// Closing the window leaves Sidecar in the menu bar, and out of the Dock.
- (BOOL)windowShouldClose:(NSWindow *)w {
	[w orderOut:nil];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	return NO;
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)a hasVisibleWindows:(BOOL)visible {
	[self showWindow:nil];
	return YES;
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)a { return NO; }

// Quitting from the Dock, or at log out, stops Sidecar too, then quits.
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)a {
	sc_quit_pending = YES;
	goQuit();
	return NSTerminateLater;
}

// Links that leave the app, like the docs, open in the browser.
- (void)webView:(WKWebView *)wv
	decidePolicyForNavigationAction:(WKNavigationAction *)a
	                decisionHandler:(void (^)(WKNavigationActionPolicy))handler {
	NSURL *u = a.request.URL;
	if ((a.targetFrame == nil || a.targetFrame.isMainFrame) && !sc_is_local(u)) {
		sc_open_external(u);
		handler(WKNavigationActionPolicyCancel);
		return;
	}
	handler(WKNavigationActionPolicyAllow);
}

- (WKWebView *)webView:(WKWebView *)wv
	createWebViewWithConfiguration:(WKWebViewConfiguration *)c
	           forNavigationAction:(WKNavigationAction *)a
	                windowFeatures:(WKWindowFeatures *)f {
	sc_open_external(a.request.URL);
	return nil;
}

@end

static NSMenuItem *sc_item(NSString *title, SEL action, NSString *key, id target) {
	NSMenuItem *i = [[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:key];
	i.target = target;
	return i;
}

static void sc_menus(SCApp *app) {
	NSMenu *bar = [NSMenu new];
	NSMenuItem *appItem = [NSMenuItem new];
	NSMenu *appMenu = [NSMenu new];
	[appMenu addItem:sc_item(@"Open in Browser", @selector(openInBrowser:), @"", app)];
	[appMenu addItem:[NSMenuItem separatorItem]];
	[appMenu addItem:sc_item(@"Hide Sidecar", @selector(hide:), @"h", nil)];
	[appMenu addItem:[NSMenuItem separatorItem]];
	[appMenu addItem:sc_item(@"Quit Sidecar", @selector(quitSidecar:), @"q", app)];
	appItem.submenu = appMenu;
	[bar addItem:appItem];

	NSMenuItem *editItem = [NSMenuItem new];
	NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
	[edit addItem:sc_item(@"Undo", @selector(undo:), @"z", nil)];
	[edit addItem:sc_item(@"Redo", @selector(redo:), @"Z", nil)];
	[edit addItem:[NSMenuItem separatorItem]];
	[edit addItem:sc_item(@"Cut", @selector(cut:), @"x", nil)];
	[edit addItem:sc_item(@"Copy", @selector(copy:), @"c", nil)];
	[edit addItem:sc_item(@"Paste", @selector(paste:), @"v", nil)];
	[edit addItem:sc_item(@"Select All", @selector(selectAll:), @"a", nil)];
	editItem.submenu = edit;
	[bar addItem:editItem];

	NSMenuItem *windowItem = [NSMenuItem new];
	NSMenu *win = [[NSMenu alloc] initWithTitle:@"Window"];
	[win addItem:sc_item(@"Close", @selector(performClose:), @"w", nil)];
	[win addItem:sc_item(@"Minimize", @selector(performMiniaturize:), @"m", nil)];
	windowItem.submenu = win;
	[bar addItem:windowItem];
	NSApp.mainMenu = bar;
	NSApp.windowsMenu = win;
}

static void sc_status_item(SCApp *app, const void *icon, int iconLen) {
	app.item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
	NSImage *img = [[NSImage alloc] initWithData:[NSData dataWithBytes:icon length:iconLen]];
	img.size = NSMakeSize(18, 18);
	app.item.button.image = img;
	app.item.button.toolTip = @"Sidecar";
	NSMenu *m = [NSMenu new];
	[m addItem:sc_item(@"Open Sidecar", @selector(showWindow:), @"", app)];
	[m addItem:sc_item(@"Open in Browser", @selector(openInBrowser:), @"", app)];
	[m addItem:[NSMenuItem separatorItem]];
	[m addItem:sc_item(@"Quit Sidecar", @selector(quitSidecar:), @"", app)];
	app.item.menu = m;
}

void sc_run(const char *url, const void *icon, int iconLen) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		sc_app = [SCApp new];
		NSApp.delegate = sc_app;
		sc_menus(sc_app);
		sc_status_item(sc_app, icon, iconLen);

		NSWindow *w = [[NSWindow alloc]
			initWithContentRect:NSMakeRect(0, 0, 1120, 780)
			          styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
			                    NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
			            backing:NSBackingStoreBuffered
			              defer:NO];
		w.title = @"Sidecar";
		w.releasedWhenClosed = NO;
		w.delegate = sc_app;
		w.minSize = NSMakeSize(720, 520);
		[w center];
		[w setFrameAutosaveName:@"SidecarWindow"];

		WKWebView *v = [[WKWebView alloc] initWithFrame:w.contentView.bounds
		                                  configuration:[WKWebViewConfiguration new]];
		v.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
		v.navigationDelegate = sc_app;
		v.UIDelegate = sc_app;
		w.contentView = v;
		sc_app.window = w;
		sc_app.view = v;
		[v loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:[NSString stringWithUTF8String:url]]]];

		[sc_app showWindow:nil];
		[NSApp run];
	}
}

void sc_show_window(void) {
	dispatch_async(dispatch_get_main_queue(), ^{ [sc_app showWindow:nil]; });
}

void sc_quit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (sc_quit_pending) {
			[NSApp replyToApplicationShouldTerminate:YES];
			return;
		}
		NSApp.delegate = nil;
		[NSApp terminate:nil];
	});
}

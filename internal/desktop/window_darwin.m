#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

extern void rbOnQuit(void);

@class RBTab;

@interface RBApp : NSObject <NSApplicationDelegate>
@property(strong) NSURL *home;
@property(strong) NSURL *folder;
@property(strong) NSMutableArray<RBTab *> *tabs;
- (RBTab *)openTab:(NSURLRequest *)request inFront:(BOOL)front;
@end

static RBApp *app;

// RBTab is one page: AppKit shows windows of one group as tabs. As the
// window's delegate it also gets the menu commands meant for that page.
@interface RBTab : NSObject <NSWindowDelegate, WKNavigationDelegate, WKUIDelegate>
@property(strong) NSWindow *window;
@property(strong) WKWebView *web;
@property BOOL closing; // asked already
@end

@implementation RBTab

- (instancetype)init {
  self = [super init];
  self.window = [[NSWindow alloc]
      initWithContentRect:NSMakeRect(0, 0, 1280, 860)
                styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                          NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                  backing:NSBackingStoreBuffered
                    defer:NO];
  self.window.releasedWhenClosed = NO;
  self.window.title = @"runbook";
  self.window.minSize = NSMakeSize(480, 360);
  self.window.tabbingIdentifier = @"runbook";
  self.window.tabbingMode = NSWindowTabbingModePreferred;
  self.window.delegate = self;
  WKWebViewConfiguration *conf = [WKWebViewConfiguration new];
  conf.preferences.tabFocusesLinks = YES; // the Tab key reaches links, too
  self.web = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:conf];
  self.web.navigationDelegate = self;
  self.web.UIDelegate = self;
  self.web.allowsBackForwardNavigationGestures = YES;
  [self.web addObserver:self forKeyPath:@"title" options:0 context:NULL];
  self.window.contentView = self.web;
  self.window.initialFirstResponder = self.web;
  return self;
}

- (void)observeValueForKeyPath:(NSString *)path ofObject:(id)o change:(NSDictionary *)c context:(void *)x {
  self.window.title = self.web.title.length ? self.web.title : @"runbook";
}

- (void)windowWillClose:(NSNotification *)n {
  [self.web removeObserver:self forKeyPath:@"title"];
  [self.web stopLoading];
  // not while AppKit is still closing the window
  dispatch_async(dispatch_get_main_queue(), ^{ [app.tabs removeObject:self]; });
}

// Only our own server is shown here; anything else goes to the browser.
- (BOOL)isOurs:(NSURL *)u {
  return [u.absoluteString isEqualToString:@"about:blank"] ||
         ([u.scheme isEqualToString:app.home.scheme] && [u.host isEqualToString:app.home.host] &&
          [u.port isEqual:app.home.port]);
}
- (void)webView:(WKWebView *)w
    decidePolicyForNavigationAction:(WKNavigationAction *)a
                    decisionHandler:(void (^)(WKNavigationActionPolicy))done {
  NSURL *u = a.request.URL;
  if (![self isOurs:u]) {
    if ([u.scheme isEqualToString:@"https"] || [u.scheme isEqualToString:@"http"]) [[NSWorkspace sharedWorkspace] openURL:u];
    done(WKNavigationActionPolicyCancel);
    return;
  }
  if (a.navigationType == WKNavigationTypeLinkActivated &&
      ((a.modifierFlags & NSEventModifierFlagCommand) || a.buttonNumber == 2)) {
    done(WKNavigationActionPolicyCancel);
    [app openTab:a.request inFront:(a.modifierFlags & NSEventModifierFlagShift) != 0];
    return;
  }
  done(WKNavigationActionPolicyAllow);
}
- (WKWebView *)webView:(WKWebView *)w
    createWebViewWithConfiguration:(WKWebViewConfiguration *)c
               forNavigationAction:(WKNavigationAction *)a
                    windowFeatures:(WKWindowFeatures *)f {
  if ([self isOurs:a.request.URL]) [app openTab:a.request inFront:YES];
  return nil;
}
- (void)webView:(WKWebView *)w runJavaScriptConfirmPanelWithMessage:(NSString *)msg
    initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(BOOL))done {
  NSAlert *a = [NSAlert new];
  a.messageText = msg;
  [a addButtonWithTitle:@"OK"];
  [a addButtonWithTitle:@"Cancel"];
  [a beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { done(r == NSAlertFirstButtonReturn); }];
}
- (void)webView:(WKWebView *)w runJavaScriptAlertPanelWithMessage:(NSString *)msg
    initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(void))done {
  NSAlert *a = [NSAlert new];
  a.messageText = msg;
  [a beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { done(); }];
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)w { [w reload]; }

// ask reports whether the page may be left: at once without unsaved
// changes, else after asking in a sheet.
- (void)ask:(void (^)(BOOL leave))done {
  [self.web evaluateJavaScript:@"!!(window.runbookDirty && window.runbookDirty())" completionHandler:^(id dirty, NSError *e) {
    if (![dirty boolValue]) { done(YES); return; }
    NSAlert *a = [NSAlert new];
    a.messageText = @"Leave without saving?";
    a.informativeText = @"The changes on this page are lost.";
    [a addButtonWithTitle:@"Leave"];
    [a addButtonWithTitle:@"Stay"];
    [self.window makeKeyAndOrderFront:nil];
    [a beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { done(r == NSAlertFirstButtonReturn); }];
  }];
}
- (void)guard:(void (^)(void))then {
  [self ask:^(BOOL leave) {
    // the page would ask again when it handles Back itself
    if (leave) [self.web evaluateJavaScript:@"window.runbookClean && window.runbookClean()" completionHandler:^(id r, NSError *e) { then(); }];
  }];
}
- (BOOL)windowShouldClose:(NSWindow *)w {
  if (self.closing) return YES;
  [self guard:^{ self.closing = YES; [self.window performClose:nil]; }];
  return NO;
}
- (void)settings:(id)s { [self guard:^{ [self.web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:@"/settings" relativeToURL:app.home].absoluteURL]]; }]; }
- (void)goHome:(id)s { [self guard:^{ [self.web loadRequest:[NSURLRequest requestWithURL:app.home]]; }]; }
- (void)back:(id)s { [self guard:^{ [self.web goBack]; }]; }
- (void)forward:(id)s { [self guard:^{ [self.web goForward]; }]; }
- (void)reloadPage:(id)s { [self guard:^{ [self.web reload]; }]; }
- (void)zoomIn:(id)s { self.web.pageZoom = MIN(self.web.pageZoom + 0.1, 3); }
- (void)zoomOut:(id)s { self.web.pageZoom = MAX(self.web.pageZoom - 0.1, 0.5); }
- (void)zoomReset:(id)s { self.web.pageZoom = 1; }

- (BOOL)validateMenuItem:(NSMenuItem *)i {
  if (i.action == @selector(back:)) return self.web.canGoBack;
  if (i.action == @selector(forward:)) return self.web.canGoForward;
  return YES;
}
@end

@implementation RBApp

- (RBTab *)openTab:(NSURLRequest *)request inFront:(BOOL)front {
  NSWindow *in = NSApp.keyWindow ?: NSApp.mainWindow ?: self.tabs.lastObject.window;
  RBTab *t = [RBTab new];
  [self.tabs addObject:t];
  if (in) {
    [t.window setFrame:in.frame display:NO];
    [in addTabbedWindow:t.window ordered:NSWindowAbove];
  } else {
    [t.window center];
    [t.window setFrameAutosaveName:@"main"];
  }
  [t.web loadRequest:request];
  if (front || !in) [t.window makeKeyAndOrderFront:nil];
  return t;
}

// AppKit calls this for the + in the tab bar, which it only shows when the
// method exists; Cmd+T uses it as well.
- (void)newWindowForTab:(id)s { [self openTab:[NSURLRequest requestWithURL:self.home] inFront:YES]; }
- (void)showFolder:(id)s { [[NSWorkspace sharedWorkspace] openURL:self.folder]; }

- (void)applicationDidFinishLaunching:(NSNotification *)n {
  [NSApp activateIgnoringOtherApps:YES];
  // The web view takes Ctrl+Tab for moving the focus, so the menu item
  // never sees it: handle it before the page does.
  [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *e) {
    const unsigned short tabKey = 48;
    if (e.keyCode != tabKey || !(e.modifierFlags & NSEventModifierFlagControl) || !NSApp.keyWindow.tabbedWindows) return e;
    if (e.modifierFlags & NSEventModifierFlagShift) [NSApp.keyWindow selectPreviousTab:nil];
    else [NSApp.keyWindow selectNextTab:nil];
    return nil;
  }];
}
// Quitting asks each open tab with unsaved changes, one after the other.
- (void)askFrom:(NSUInteger)i of:(NSArray<RBTab *> *)tabs {
  while (i < tabs.count && tabs[i].closing) i++;
  if (i == tabs.count) { [NSApp replyToApplicationShouldTerminate:YES]; return; }
  [tabs[i] ask:^(BOOL leave) {
    if (leave) [self askFrom:i + 1 of:tabs];
    else [NSApp replyToApplicationShouldTerminate:NO];
  }];
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)a {
  [self askFrom:0 of:[self.tabs copy]];
  return NSTerminateLater;
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)a { return YES; }
- (BOOL)applicationSupportsSecureRestorableState:(NSApplication *)a { return YES; }
- (void)applicationWillTerminate:(NSNotification *)n { rbOnQuit(); }
@end

static NSMenu *submenu(NSMenu *bar, NSString *title) {
  NSMenuItem *item = [bar addItemWithTitle:title action:nil keyEquivalent:@""];
  NSMenu *m = [[NSMenu alloc] initWithTitle:title];
  item.submenu = m;
  return m;
}

static void ours(NSMenu *m, NSString *title, SEL action, NSString *key) {
  [m addItemWithTitle:title action:action keyEquivalent:key]; // goes to the key window's RBTab, else RBApp
}

static void buildMenu(void) {
  NSMenu *bar = [NSMenu new];
  NSMenu *m = submenu(bar, @"runbook");
  [m addItemWithTitle:@"About runbook" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
  [m addItem:[NSMenuItem separatorItem]];
  ours(m, @"Settings…", @selector(settings:), @",");
  [m addItem:[NSMenuItem separatorItem]];
  [m addItemWithTitle:@"Hide runbook" action:@selector(hide:) keyEquivalent:@"h"];
  [m addItemWithTitle:@"Quit runbook" action:@selector(terminate:) keyEquivalent:@"q"];

  m = submenu(bar, @"File");
  ours(m, @"New Tab", @selector(newWindowForTab:), @"t");
  ours(m, @"Show Folder in Finder", @selector(showFolder:), @"O");
  [m addItemWithTitle:@"Close Tab" action:@selector(performClose:) keyEquivalent:@"w"];

  // without these items the shortcuts do nothing in a web view
  m = submenu(bar, @"Edit");
  [m addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
  [m addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
  [m addItem:[NSMenuItem separatorItem]];
  [m addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
  [m addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
  [m addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
  [m addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];

  m = submenu(bar, @"View");
  ours(m, @"Overview", @selector(goHome:), @"H");
  ours(m, @"Back", @selector(back:), @"[");
  ours(m, @"Forward", @selector(forward:), @"]");
  ours(m, @"Reload", @selector(reloadPage:), @"r");
  [m addItem:[NSMenuItem separatorItem]];
  ours(m, @"Zoom In", @selector(zoomIn:), @"+");
  ours(m, @"Zoom Out", @selector(zoomOut:), @"-");
  ours(m, @"Actual Size", @selector(zoomReset:), @"0");

  m = submenu(bar, @"Window");
  [m addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
  [m addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
  [m addItem:[NSMenuItem separatorItem]];
  ours(m, @"Show Next Tab", @selector(selectNextTab:), @"\t");
  m.itemArray.lastObject.keyEquivalentModifierMask = NSEventModifierFlagControl;
  ours(m, @"Show Previous Tab", @selector(selectPreviousTab:), @"\t");
  m.itemArray.lastObject.keyEquivalentModifierMask = NSEventModifierFlagControl | NSEventModifierFlagShift;
  NSApp.windowsMenu = m;
  NSApp.mainMenu = bar;
}

// setup makes the process a normal app; a dialog may come before the window.
static void setup(void) {
  if (app) return;
  [NSApplication sharedApplication];
  [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
  app = [RBApp new];
  app.tabs = [NSMutableArray new];
  NSApp.delegate = app;
  buildMenu();
}

void rbRun(const char *url, const char *folder) {
  @autoreleasepool {
    setup();
    app.home = [NSURL URLWithString:@(url)];
    app.folder = [NSURL fileURLWithPath:@(folder)];
    [app newWindowForTab:nil];
  }
  [NSApp run];
}

// onMain runs b on the main thread and waits. Not dispatch_sync: a dialog
// opened from inside a main queue block would keep that queue from running.
static void onMain(void (^b)(void)) {
  if (NSThread.isMainThread) { b(); return; }
  dispatch_semaphore_t done = dispatch_semaphore_create(0);
  CFRunLoopPerformBlock(CFRunLoopGetMain(), kCFRunLoopCommonModes, ^{ b(); dispatch_semaphore_signal(done); });
  CFRunLoopWakeUp(CFRunLoopGetMain());
  dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
}

void rbSetFolder(const char *folder) {
  NSURL *u = [NSURL fileURLWithPath:@(folder)];
  onMain(^{ app.folder = u; });
}

void rbShowFolder(void) { onMain(^{ [app showFolder:nil]; }); }

void rbOthersHome(void) {
  onMain(^{
    for (RBTab *t in app.tabs) if (t.window != NSApp.keyWindow) [t goHome:nil];
  });
}

char *rbChooseFolder(const char *start) {
  NSURL *from = [NSURL fileURLWithPath:@(start)];
  __block char *out = NULL;
  onMain(^{
    setup();
    [NSApp activateIgnoringOtherApps:YES];
    NSOpenPanel *p = [NSOpenPanel openPanel];
    p.canChooseDirectories = YES;
    p.canChooseFiles = NO;
    p.canCreateDirectories = YES;
    p.directoryURL = from;
    p.message = @"Choose the folder for “projects” and “.env”.";
    p.prompt = @"Use Folder";
    if ([p runModal] == NSModalResponseOK) out = strdup(p.URL.path.UTF8String);
  });
  return out;
}

// returns 0 to quit, 1 to try again, 2 to choose another folder
int rbRetry(const char *title, const char *text, const char *folder) {
  @autoreleasepool {
    setup();
    [NSApp activateIgnoringOtherApps:YES];
    for (;;) {
      NSAlert *a = [NSAlert new];
      a.messageText = @(title);
      a.informativeText = @(text);
      [a addButtonWithTitle:@"Try Again"];
      [a addButtonWithTitle:@"Choose Other Folder…"];
      [a addButtonWithTitle:@"Show in Finder"];
      [a addButtonWithTitle:@"Quit"];
      switch ([a runModal] - NSAlertFirstButtonReturn) {
      case 0: return 1;
      case 1: return 2;
      case 2: [[NSWorkspace sharedWorkspace] openURL:[NSURL fileURLWithPath:@(folder)]]; break;
      default: return 0;
      }
    }
  }
}

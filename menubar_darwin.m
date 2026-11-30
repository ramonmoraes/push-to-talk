#import <Cocoa/Cocoa.h>
#include "menubar_darwin.h"

extern void goMenuBarOpenWindowClicked(void);
extern void goMenuBarShowLogsClicked(void);
extern void goMenuBarQuitClicked(void);

static const CGFloat pttMicrophonePointSize = 15;
static const CGFloat pttTranscribingAlpha = 0.35;

@interface PTTMenuTarget : NSObject
- (void)openWindow:(id)sender;
- (void)showLogs:(id)sender;
- (void)quit:(id)sender;
@end

@implementation PTTMenuTarget
- (void)openWindow:(id)sender {
    goMenuBarOpenWindowClicked();
}
- (void)showLogs:(id)sender {
    goMenuBarShowLogsClicked();
}
- (void)quit:(id)sender {
    goMenuBarQuitClicked();
}
@end

static NSStatusItem *pttStatusItem;
static PTTMenuTarget *pttMenuTarget;
static NSImage *pttTemplateMicrophone;
static NSImage *pttRedMicrophone;

static NSImage *pttMicrophoneWithConfiguration(NSImageSymbolConfiguration *extra) {
    NSImage *symbol = [NSImage imageWithSystemSymbolName:@"mic.fill" accessibilityDescription:@"Push to Talk"];
    NSImageSymbolConfiguration *size = [NSImageSymbolConfiguration configurationWithPointSize:pttMicrophonePointSize weight:NSFontWeightRegular];
    NSImageSymbolConfiguration *configuration = extra ? [size configurationByApplyingConfiguration:extra] : size;
    return [[symbol imageWithSymbolConfiguration:configuration] retain];
}

static void pttBuildMicrophoneImages(void) {
    pttTemplateMicrophone = pttMicrophoneWithConfiguration(nil);
    [pttTemplateMicrophone setTemplate:YES];
    pttRedMicrophone = pttMicrophoneWithConfiguration([NSImageSymbolConfiguration configurationWithPaletteColors:@[[NSColor systemRedColor]]]);
    [pttRedMicrophone setTemplate:NO];
}

static NSMenu *pttBuildMenu(void) {
    NSMenu *menu = [[NSMenu alloc] initWithTitle:@""];
    NSMenuItem *openWindow = [[NSMenuItem alloc] initWithTitle:@"Open Window" action:@selector(openWindow:) keyEquivalent:@""];
    openWindow.target = pttMenuTarget;
    [menu addItem:openWindow];
    NSMenuItem *showLogs = [[NSMenuItem alloc] initWithTitle:@"Show Logs" action:@selector(showLogs:) keyEquivalent:@""];
    showLogs.target = pttMenuTarget;
    [menu addItem:showLogs];
    [menu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *quit = [[NSMenuItem alloc] initWithTitle:@"Quit Push to Talk" action:@selector(quit:) keyEquivalent:@"q"];
    quit.target = pttMenuTarget;
    [menu addItem:quit];
    return menu;
}

static void pttApplyIndicatorOnMainThread(int indicator) {
    NSStatusBarButton *button = pttStatusItem.button;
    switch (indicator) {
    case PTTIndicatorRecording:
        button.image = pttRedMicrophone;
        button.alphaValue = 1;
        button.toolTip = @"Push to Talk: recording";
        break;
    case PTTIndicatorTranscribing:
        button.image = pttTemplateMicrophone;
        button.alphaValue = pttTranscribingAlpha;
        button.toolTip = @"Push to Talk: transcribing";
        break;
    default:
        button.image = pttTemplateMicrophone;
        button.alphaValue = 1;
        button.toolTip = @"Push to Talk: hold Caps Lock to talk";
        break;
    }
}

void pttInstallMenuBarIcon(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        pttMenuTarget = [[PTTMenuTarget alloc] init];
        pttBuildMicrophoneImages();
        pttStatusItem = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];
        pttStatusItem.menu = pttBuildMenu();
        pttApplyIndicatorOnMainThread(PTTIndicatorIdle);
    });
}

void pttShowIndicator(int indicator) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (pttStatusItem != nil) {
            pttApplyIndicatorOnMainThread(indicator);
        }
    });
}

void pttBringAppToFront(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp activateIgnoringOtherApps:YES];
    });
}

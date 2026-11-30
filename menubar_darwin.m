#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#include "menubar_darwin.h"

extern void goMenuBarOpenWindowClicked(void);
extern void goMenuBarShowLogsClicked(void);
extern void goMenuBarQuitClicked(void);
extern void goMenuBarModelChosen(char *modelID);

static const CGFloat pttMicrophonePointSize = 15;
static const CGFloat pttMicrophonePointSizeInsideBorder = 12;
static const CGFloat pttProgressBorderInset = 2;
static const CGFloat pttProgressBorderCornerRadius = 5;
static const CGFloat pttProgressBorderLineWidth = 1.5;
static const CGFloat pttProgressTrackOpacity = 0.25;
static const CGFloat pttProgressRunnerShareOfBorder = 0.3;
static const CFTimeInterval pttProgressSecondsPerLap = 1.1;

@interface PTTMenuTarget : NSObject
- (void)openWindow:(id)sender;
- (void)showLogs:(id)sender;
- (void)quit:(id)sender;
- (void)chooseModel:(NSMenuItem *)sender;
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
- (void)chooseModel:(NSMenuItem *)sender {
    goMenuBarModelChosen((char *)[sender.representedObject UTF8String]);
}
@end

static NSStatusItem *pttStatusItem;
static PTTMenuTarget *pttMenuTarget;
static NSImage *pttTemplateMicrophone;
static NSImage *pttRedMicrophone;
static NSImage *pttSmallMicrophoneInsideBorder;
static NSView *pttProgressBorder;
static CAShapeLayer *pttProgressTrack;
static CAShapeLayer *pttProgressRunner;
static NSImageView *pttAnimatedIcon;
static NSMenu *pttModelMenu;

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
    NSImage *symbol = [NSImage imageWithSystemSymbolName:@"mic.fill" accessibilityDescription:@"Push to Talk: transcribing"];
    pttSmallMicrophoneInsideBorder = [[symbol imageWithSymbolConfiguration:[NSImageSymbolConfiguration configurationWithPointSize:pttMicrophonePointSizeInsideBorder weight:NSFontWeightRegular]] retain];
    [pttSmallMicrophoneInsideBorder setTemplate:YES];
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
    NSMenuItem *model = [[NSMenuItem alloc] initWithTitle:@"Model" action:nil keyEquivalent:@""];
    pttModelMenu = [[NSMenu alloc] initWithTitle:@"Model"];
    model.submenu = pttModelMenu;
    [menu addItem:model];
    [menu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *quit = [[NSMenuItem alloc] initWithTitle:@"Quit Push to Talk" action:@selector(quit:) keyEquivalent:@"q"];
    quit.target = pttMenuTarget;
    [menu addItem:quit];
    return menu;
}

static NSSymbolEffectOptions *pttRepeatForever(void) {
    if (@available(macOS 15.0, *)) {
        return [NSSymbolEffectOptions optionsWithRepeatBehavior:[NSSymbolEffectOptionsRepeatBehavior behaviorContinuous]];
    }
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    return [NSSymbolEffectOptions optionsWithRepeating];
#pragma clang diagnostic pop
}

static void pttInstallAnimatedIconInside(NSStatusBarButton *button) {
    pttAnimatedIcon = [[NSImageView alloc] initWithFrame:button.bounds];
    pttAnimatedIcon.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    pttAnimatedIcon.imageScaling = NSImageScaleNone;
    pttAnimatedIcon.imageAlignment = NSImageAlignCenter;
    [button addSubview:pttAnimatedIcon];
}

static CAShapeLayer *pttBorderLayer(CGPathRef path, CGFloat opacity) {
    CAShapeLayer *layer = [CAShapeLayer layer];
    layer.path = path;
    layer.fillColor = nil;
    layer.lineWidth = pttProgressBorderLineWidth;
    layer.lineCap = kCALineCapRound;
    layer.opacity = opacity;
    return layer;
}

static void pttInstallProgressBorderInside(NSStatusBarButton *button) {
    pttProgressBorder = [[NSView alloc] initWithFrame:button.bounds];
    pttProgressBorder.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    pttProgressBorder.wantsLayer = YES;
    pttProgressBorder.hidden = YES;
    [button addSubview:pttProgressBorder];
}

static void pttLayOutProgressBorderInCurrentAppearance(void) {
    [pttProgressTrack removeFromSuperlayer];
    [pttProgressRunner removeFromSuperlayer];
    NSRect box = NSInsetRect(pttProgressBorder.bounds, pttProgressBorderInset, pttProgressBorderInset);
    CGPathRef path = CGPathCreateWithRoundedRect(NSRectToCGRect(box), pttProgressBorderCornerRadius, pttProgressBorderCornerRadius, NULL);
    CGFloat lengthOfTheWholeBorder = 2 * (box.size.width + box.size.height) - (8 - 2 * M_PI) * pttProgressBorderCornerRadius;
    pttProgressTrack = pttBorderLayer(path, pttProgressTrackOpacity);
    pttProgressRunner = pttBorderLayer(path, 1);
    CGPathRelease(path);

    __block CGColorRef labelColor = NULL;
    [pttProgressBorder.effectiveAppearance performAsCurrentDrawingAppearance:^{
        labelColor = CGColorRetain([NSColor labelColor].CGColor);
    }];
    pttProgressTrack.strokeColor = labelColor;
    pttProgressRunner.strokeColor = labelColor;
    CGColorRelease(labelColor);

    CGFloat runnerLength = lengthOfTheWholeBorder * pttProgressRunnerShareOfBorder;
    pttProgressRunner.lineDashPattern = @[@(runnerLength), @(lengthOfTheWholeBorder - runnerLength)];
    [pttProgressBorder.layer addSublayer:pttProgressTrack];
    [pttProgressBorder.layer addSublayer:pttProgressRunner];

    BOOL userAskedForLessMotion = [NSWorkspace sharedWorkspace].accessibilityDisplayShouldReduceMotion;
    if (userAskedForLessMotion) {
        pttProgressRunner.hidden = YES;
        return;
    }
    CABasicAnimation *lap = [CABasicAnimation animationWithKeyPath:@"lineDashPhase"];
    lap.fromValue = @0;
    lap.toValue = @(lengthOfTheWholeBorder);
    lap.duration = pttProgressSecondsPerLap;
    lap.repeatCount = HUGE_VALF;
    [pttProgressRunner addAnimation:lap forKey:@"lap"];
}

static void pttShowProgressBorder(BOOL visible) {
    if (visible) {
        pttLayOutProgressBorderInCurrentAppearance();
    }
    pttProgressBorder.hidden = !visible;
}

static void pttApplyAnimatedIndicator(int indicator) {
    [pttAnimatedIcon removeAllSymbolEffects];
    pttShowProgressBorder(indicator == PTTIndicatorTranscribing);
    switch (indicator) {
    case PTTIndicatorRecording:
        pttAnimatedIcon.image = pttRedMicrophone;
        [pttAnimatedIcon addSymbolEffect:[[NSSymbolPulseEffect effect] effectWithWholeSymbol] options:pttRepeatForever() animated:YES];
        break;
    case PTTIndicatorTranscribing:
        pttAnimatedIcon.image = pttSmallMicrophoneInsideBorder;
        break;
    default:
        pttAnimatedIcon.image = pttTemplateMicrophone;
        break;
    }
}

static void pttApplyIndicatorOnMainThread(int indicator) {
    NSStatusBarButton *button = pttStatusItem.button;
    switch (indicator) {
    case PTTIndicatorRecording:
        button.toolTip = @"Push to Talk: recording";
        break;
    case PTTIndicatorTranscribing:
        button.toolTip = @"Push to Talk: transcribing";
        break;
    default:
        button.toolTip = @"Push to Talk: hold Caps Lock to talk";
        break;
    }
    pttApplyAnimatedIndicator(indicator);
}

void pttInstallMenuBarIcon(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        pttMenuTarget = [[PTTMenuTarget alloc] init];
        pttBuildMicrophoneImages();
        pttStatusItem = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];
        pttStatusItem.menu = pttBuildMenu();
        pttInstallAnimatedIconInside(pttStatusItem.button);
        pttInstallProgressBorderInside(pttStatusItem.button);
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

void pttClearModelMenu(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [pttModelMenu removeAllItems];
    });
}

void pttAddModelMenuItem(const char *modelID, const char *title, const char *detail, int chosen) {
    NSString *identifier = [NSString stringWithUTF8String:modelID];
    NSString *name = [NSString stringWithUTF8String:title];
    NSString *explanation = [NSString stringWithUTF8String:detail];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSMenuItem *item = [[[NSMenuItem alloc] initWithTitle:name action:@selector(chooseModel:) keyEquivalent:@""] autorelease];
        item.target = pttMenuTarget;
        item.representedObject = identifier;
        item.toolTip = explanation;
        item.state = chosen ? NSControlStateValueOn : NSControlStateValueOff;
        [pttModelMenu addItem:item];
    });
}

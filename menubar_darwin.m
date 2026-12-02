#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#include "menubar_darwin.h"

extern void goMenuBarOpenWindowClicked(void);
extern void goMenuBarShowLogsClicked(void);
extern void goMenuBarQuitClicked(void);
extern void goMenuBarModelChosen(char *modelID);
extern void goMenuBarWebhookHotkeyChosen(char *hotkeyID);
extern void goMenuBarConfigureWebhookClicked(void);
extern void goMenuBarOpenOutboxClicked(void);

static const CGFloat pttMicrophonePointSize = 15;
static const CGFloat pttMicrophonePointSizeInsideBorder = 12;
static const CGFloat pttBorderInset = 2;
static const CGFloat pttBorderCornerRadius = 5;
static const CGFloat pttProgressBorderLineWidth = 1.5;
static const CGFloat pttRainbowBorderLineWidth = 2;
static const CGFloat pttProgressTrackOpacity = 0.25;
static const CGFloat pttProgressRunnerShareOfBorder = 0.3;
static const CFTimeInterval pttProgressSecondsPerLap = 1.1;
static const CFTimeInterval pttRainbowSecondsPerTurn = 2;
static const CGFloat pttOutboxDotDiameter = 6;
static const CGFloat pttOutboxDotInset = 2;

@interface PTTMenuTarget : NSObject
- (void)openWindow:(id)sender;
- (void)showLogs:(id)sender;
- (void)quit:(id)sender;
- (void)chooseModel:(NSMenuItem *)sender;
- (void)chooseWebhookHotkey:(NSMenuItem *)sender;
- (void)configureWebhook:(id)sender;
- (void)openOutbox:(id)sender;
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
- (void)chooseWebhookHotkey:(NSMenuItem *)sender {
    goMenuBarWebhookHotkeyChosen((char *)[sender.representedObject UTF8String]);
}
- (void)configureWebhook:(id)sender {
    goMenuBarConfigureWebhookClicked();
}
- (void)openOutbox:(id)sender {
    goMenuBarOpenOutboxClicked();
}
@end

static NSStatusItem *pttStatusItem;
static PTTMenuTarget *pttMenuTarget;
static NSImage *pttTemplateMicrophone;
static NSImage *pttSmallMicrophoneInsideBorder;
static NSView *pttBorder;
static NSImageView *pttIcon;
static NSMenu *pttModelMenu;
static NSMenu *pttWebhookHotkeyMenu;
static NSMenuItem *pttOutboxItem;
static NSView *pttOutboxDot;

static NSImage *pttTemplateMicrophoneOfSize(CGFloat pointSize) {
    NSImage *symbol = [NSImage imageWithSystemSymbolName:@"mic.fill" accessibilityDescription:@"Push to Talk"];
    NSImage *sized = [[symbol imageWithSymbolConfiguration:[NSImageSymbolConfiguration configurationWithPointSize:pointSize weight:NSFontWeightRegular]] retain];
    [sized setTemplate:YES];
    return sized;
}

static void pttBuildMicrophoneImages(void) {
    pttTemplateMicrophone = pttTemplateMicrophoneOfSize(pttMicrophonePointSize);
    pttSmallMicrophoneInsideBorder = pttTemplateMicrophoneOfSize(pttMicrophonePointSizeInsideBorder);
}

static NSMenuItem *pttBuildWebhookMenuItem(void) {
    NSMenuItem *webhook = [[NSMenuItem alloc] initWithTitle:@"Send to Webhook" action:nil keyEquivalent:@""];
    NSMenu *webhookMenu = [[NSMenu alloc] initWithTitle:@"Send to Webhook"];
    NSMenuItem *hotkey = [[NSMenuItem alloc] initWithTitle:@"Hold to Send" action:nil keyEquivalent:@""];
    hotkey.toolTip = @"Hold this key to talk; the transcript is sent to the webhook instead of typed";
    pttWebhookHotkeyMenu = [[NSMenu alloc] initWithTitle:@"Hold to Send"];
    hotkey.submenu = pttWebhookHotkeyMenu;
    [webhookMenu addItem:hotkey];
    NSMenuItem *configure = [[NSMenuItem alloc] initWithTitle:@"Configure Endpoint…" action:@selector(configureWebhook:) keyEquivalent:@""];
    configure.target = pttMenuTarget;
    [webhookMenu addItem:configure];
    pttOutboxItem = [[NSMenuItem alloc] initWithTitle:@"Outbox…" action:@selector(openOutbox:) keyEquivalent:@""];
    pttOutboxItem.target = pttMenuTarget;
    pttOutboxItem.toolTip = @"Dictations the webhook has not accepted yet, and the ones it has";
    [webhookMenu addItem:pttOutboxItem];
    webhook.submenu = webhookMenu;
    return webhook;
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
    [menu addItem:pttBuildWebhookMenuItem()];
    [menu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *quit = [[NSMenuItem alloc] initWithTitle:@"Quit Push to Talk" action:@selector(quit:) keyEquivalent:@"q"];
    quit.target = pttMenuTarget;
    [menu addItem:quit];
    return menu;
}

static void pttInstallIconInside(NSStatusBarButton *button) {
    pttIcon = [[NSImageView alloc] initWithFrame:button.bounds];
    pttIcon.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    pttIcon.imageScaling = NSImageScaleNone;
    pttIcon.imageAlignment = NSImageAlignCenter;
    [button addSubview:pttIcon];
}

static void pttInstallOutboxDotInside(NSStatusBarButton *button) {
    NSRect bounds = button.bounds;
    NSRect topRight = NSMakeRect(NSMaxX(bounds) - pttOutboxDotDiameter - pttOutboxDotInset, NSMaxY(bounds) - pttOutboxDotDiameter - pttOutboxDotInset, pttOutboxDotDiameter, pttOutboxDotDiameter);
    if (button.isFlipped) {
        topRight.origin.y = pttOutboxDotInset;
    }
    pttOutboxDot = [[NSView alloc] initWithFrame:topRight];
    pttOutboxDot.autoresizingMask = NSViewMinXMargin | (button.isFlipped ? NSViewMaxYMargin : NSViewMinYMargin);
    pttOutboxDot.wantsLayer = YES;
    pttOutboxDot.layer.backgroundColor = [NSColor systemOrangeColor].CGColor;
    pttOutboxDot.layer.cornerRadius = pttOutboxDotDiameter / 2;
    pttOutboxDot.hidden = YES;
    [button addSubview:pttOutboxDot];
}

static void pttInstallBorderInside(NSStatusBarButton *button) {
    pttBorder = [[NSView alloc] initWithFrame:button.bounds];
    pttBorder.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    pttBorder.wantsLayer = YES;
    pttBorder.hidden = YES;
    [button addSubview:pttBorder];
}

static CAShapeLayer *pttStrokeAlong(CGPathRef path, CGFloat lineWidth, CGColorRef color, CGFloat opacity) {
    CAShapeLayer *layer = [CAShapeLayer layer];
    layer.path = path;
    layer.fillColor = nil;
    layer.strokeColor = color;
    layer.lineWidth = lineWidth;
    layer.lineCap = kCALineCapRound;
    layer.opacity = opacity;
    return layer;
}

static CGColorRef pttCopyMenuBarTextColor(void) {
    __block CGColorRef color = NULL;
    [pttBorder.effectiveAppearance performAsCurrentDrawingAppearance:^{
        color = CGColorRetain([NSColor labelColor].CGColor);
    }];
    return color;
}

static BOOL pttUserAskedForLessMotion(void) {
    return [NSWorkspace sharedWorkspace].accessibilityDisplayShouldReduceMotion;
}

static void pttRepeatForever(CALayer *layer, NSString *keyPath, id from, id to, CFTimeInterval seconds) {
    CABasicAnimation *animation = [CABasicAnimation animationWithKeyPath:keyPath];
    animation.fromValue = from;
    animation.toValue = to;
    animation.duration = seconds;
    animation.repeatCount = HUGE_VALF;
    [layer addAnimation:animation forKey:keyPath];
}

static NSArray *pttRainbowColors(void) {
    NSArray<NSColor *> *colors = @[[NSColor systemPinkColor], [NSColor systemOrangeColor], [NSColor systemYellowColor], [NSColor systemGreenColor], [NSColor systemTealColor], [NSColor systemBlueColor], [NSColor systemPurpleColor], [NSColor systemPinkColor]];
    NSMutableArray *cgColors = [NSMutableArray array];
    for (NSColor *color in colors) {
        [cgColors addObject:(id)color.CGColor];
    }
    return cgColors;
}

static void pttAddRainbowFlowingAround(CGPathRef path) {
    NSRect bounds = pttBorder.bounds;
    CALayer *ring = [CALayer layer];
    ring.frame = bounds;
    ring.mask = pttStrokeAlong(path, pttRainbowBorderLineWidth, [NSColor blackColor].CGColor, 1);

    CGFloat sideThatStillCoversTheIconWhenTurned = hypot(bounds.size.width, bounds.size.height);
    CAGradientLayer *rainbow = [CAGradientLayer layer];
    rainbow.type = kCAGradientLayerConic;
    rainbow.colors = pttRainbowColors();
    rainbow.startPoint = CGPointMake(0.5, 0.5);
    rainbow.endPoint = CGPointMake(0.5, 0);
    rainbow.bounds = CGRectMake(0, 0, sideThatStillCoversTheIconWhenTurned, sideThatStillCoversTheIconWhenTurned);
    rainbow.position = CGPointMake(NSMidX(bounds), NSMidY(bounds));
    [ring addSublayer:rainbow];
    [pttBorder.layer addSublayer:ring];

    if (!pttUserAskedForLessMotion()) {
        pttRepeatForever(rainbow, @"transform.rotation.z", @0, @(-2 * M_PI), pttRainbowSecondsPerTurn);
    }
}

static void pttAddRunnerLappingAround(CGPathRef path, CGFloat lengthOfTheWholeBorder) {
    CGColorRef color = pttCopyMenuBarTextColor();
    CAShapeLayer *track = pttStrokeAlong(path, pttProgressBorderLineWidth, color, pttProgressTrackOpacity);
    CAShapeLayer *runner = pttStrokeAlong(path, pttProgressBorderLineWidth, color, 1);
    CGColorRelease(color);
    CGFloat runnerLength = lengthOfTheWholeBorder * pttProgressRunnerShareOfBorder;
    runner.lineDashPattern = @[@(runnerLength), @(lengthOfTheWholeBorder - runnerLength)];
    [pttBorder.layer addSublayer:track];
    if (pttUserAskedForLessMotion()) {
        return;
    }
    [pttBorder.layer addSublayer:runner];
    pttRepeatForever(runner, @"lineDashPhase", @0, @(lengthOfTheWholeBorder), pttProgressSecondsPerLap);
}

static void pttShowBorderFor(int indicator) {
    pttBorder.layer.sublayers = nil;
    BOOL busy = indicator == PTTIndicatorRecording || indicator == PTTIndicatorTranscribing;
    pttBorder.hidden = !busy;
    if (!busy) {
        return;
    }
    NSRect box = NSInsetRect(pttBorder.bounds, pttBorderInset, pttBorderInset);
    CGPathRef path = CGPathCreateWithRoundedRect(NSRectToCGRect(box), pttBorderCornerRadius, pttBorderCornerRadius, NULL);
    CGFloat lengthOfTheWholeBorder = 2 * (box.size.width + box.size.height) - (8 - 2 * M_PI) * pttBorderCornerRadius;
    if (indicator == PTTIndicatorRecording) {
        pttAddRainbowFlowingAround(path);
    } else {
        pttAddRunnerLappingAround(path, lengthOfTheWholeBorder);
    }
    CGPathRelease(path);
}

static void pttApplyAnimatedIndicator(int indicator) {
    BOOL busy = indicator == PTTIndicatorRecording || indicator == PTTIndicatorTranscribing;
    pttIcon.image = busy ? pttSmallMicrophoneInsideBorder : pttTemplateMicrophone;
    pttShowBorderFor(indicator);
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
        pttInstallIconInside(pttStatusItem.button);
        pttInstallBorderInside(pttStatusItem.button);
        pttInstallOutboxDotInside(pttStatusItem.button);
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

void pttClearWebhookHotkeyMenu(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [pttWebhookHotkeyMenu removeAllItems];
    });
}

void pttAddWebhookHotkeyMenuItem(const char *hotkeyID, const char *title, int chosen) {
    NSString *identifier = [NSString stringWithUTF8String:hotkeyID];
    NSString *name = [NSString stringWithUTF8String:title];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSMenuItem *item = [[[NSMenuItem alloc] initWithTitle:name action:@selector(chooseWebhookHotkey:) keyEquivalent:@""] autorelease];
        item.target = pttMenuTarget;
        item.representedObject = identifier;
        item.state = chosen ? NSControlStateValueOn : NSControlStateValueOff;
        [pttWebhookHotkeyMenu addItem:item];
    });
}

void pttShowOutboxWaiting(int waiting) {
    dispatch_async(dispatch_get_main_queue(), ^{
        pttOutboxItem.title = waiting > 0 ? [NSString stringWithFormat:@"Outbox (%d waiting)…", waiting] : @"Outbox…";
        pttOutboxDot.hidden = waiting == 0;
    });
}

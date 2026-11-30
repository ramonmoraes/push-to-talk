#import <Cocoa/Cocoa.h>
#include "overlay_darwin.h"

static const CGFloat pttOverlayWidth = 560;
static const CGFloat pttOverlayPadding = 16;
static const CGFloat pttOverlayCornerRadius = 14;
static const CGFloat pttOverlayDistanceFromScreenBottom = 120;
static const CGFloat pttOverlayFontSize = 15;
static const CGFloat pttOverlayMinimumTextHeight = 20;

static NSPanel *pttOverlayPanel;
static NSTextField *pttOverlayText;

static NSPanel *pttBuildOverlayThatNeverTakesFocus(void) {
    NSPanel *panel = [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, pttOverlayWidth, 60)
                                                styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
                                                  backing:NSBackingStoreBuffered
                                                    defer:YES];
    panel.level = NSStatusWindowLevel;
    panel.opaque = NO;
    panel.backgroundColor = [NSColor clearColor];
    panel.hasShadow = YES;
    panel.ignoresMouseEvents = YES;
    panel.hidesOnDeactivate = NO;
    panel.becomesKeyOnlyIfNeeded = YES;
    panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary | NSWindowCollectionBehaviorStationary;

    NSVisualEffectView *background = [[NSVisualEffectView alloc] initWithFrame:panel.contentView.bounds];
    background.material = NSVisualEffectMaterialHUDWindow;
    background.blendingMode = NSVisualEffectBlendingModeBehindWindow;
    background.state = NSVisualEffectStateActive;
    background.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    background.wantsLayer = YES;
    background.layer.cornerRadius = pttOverlayCornerRadius;
    background.layer.masksToBounds = YES;
    background.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    panel.contentView = background;
    [background release];

    pttOverlayText = [NSTextField wrappingLabelWithString:@""];
    pttOverlayText.font = [NSFont systemFontOfSize:pttOverlayFontSize];
    pttOverlayText.preferredMaxLayoutWidth = pttOverlayWidth - 2 * pttOverlayPadding;
    [background addSubview:pttOverlayText];
    return panel;
}

static NSAttributedString *pttCommittedThenDimGuess(NSString *committed, NSString *guess) {
    NSFont *font = [NSFont systemFontOfSize:pttOverlayFontSize];
    NSMutableAttributedString *text = [[[NSMutableAttributedString alloc] init] autorelease];
    [text appendAttributedString:[[[NSAttributedString alloc] initWithString:committed attributes:@{NSFontAttributeName: font, NSForegroundColorAttributeName: [NSColor whiteColor]}] autorelease]];
    if (guess.length > 0) {
        NSString *separator = committed.length > 0 ? @" " : @"";
        [text appendAttributedString:[[[NSAttributedString alloc] initWithString:[separator stringByAppendingString:guess] attributes:@{NSFontAttributeName: font, NSForegroundColorAttributeName: [NSColor colorWithWhite:1 alpha:0.45]}] autorelease]];
    }
    if (text.length == 0) {
        [text appendAttributedString:[[[NSAttributedString alloc] initWithString:@"Listening…" attributes:@{NSFontAttributeName: font, NSForegroundColorAttributeName: [NSColor colorWithWhite:1 alpha:0.45]}] autorelease]];
    }
    return text;
}

static void pttPlaceOverlayAtBottomCentreOfTheFocusedScreen(CGFloat textHeight) {
    NSScreen *screen = [NSScreen mainScreen] ?: [NSScreen screens].firstObject;
    NSRect visible = screen.visibleFrame;
    CGFloat height = textHeight + 2 * pttOverlayPadding;
    NSRect frame = NSMakeRect(NSMidX(visible) - pttOverlayWidth / 2, NSMinY(visible) + pttOverlayDistanceFromScreenBottom, pttOverlayWidth, height);
    [pttOverlayPanel setFrame:frame display:YES];
    pttOverlayText.frame = NSMakeRect(pttOverlayPadding, pttOverlayPadding, pttOverlayWidth - 2 * pttOverlayPadding, textHeight);
}

void pttShowOverlay(const char *committedUTF8, const char *guessUTF8) {
    NSString *committed = [NSString stringWithUTF8String:committedUTF8];
    NSString *guess = [NSString stringWithUTF8String:guessUTF8];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (pttOverlayPanel == nil) {
            pttOverlayPanel = pttBuildOverlayThatNeverTakesFocus();
        }
        pttOverlayText.attributedStringValue = pttCommittedThenDimGuess(committed, guess);
        CGFloat textHeight = MAX(pttOverlayMinimumTextHeight, ceil([pttOverlayText sizeThatFits:NSMakeSize(pttOverlayWidth - 2 * pttOverlayPadding, CGFLOAT_MAX)].height));
        pttPlaceOverlayAtBottomCentreOfTheFocusedScreen(textHeight);
        [pttOverlayPanel orderFrontRegardless];
    });
}

void pttHideOverlay(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [pttOverlayPanel orderOut:nil];
    });
}

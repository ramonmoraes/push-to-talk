#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#include "typing_darwin.h"

static NSString *const pttConcealedTypeSoClipboardManagersSkipIt = @"org.nspasteboard.ConcealedType";
static NSString *const pttTransientTypeSoClipboardManagersSkipIt = @"org.nspasteboard.TransientType";

static NSArray<NSPasteboardItem *> *pttCopyEveryClipboardItemAndType(NSPasteboard *pasteboard) {
    NSMutableArray<NSPasteboardItem *> *copies = [NSMutableArray array];
    for (NSPasteboardItem *item in pasteboard.pasteboardItems) {
        NSPasteboardItem *copy = [[NSPasteboardItem alloc] init];
        for (NSPasteboardType type in item.types) {
            NSData *data = [item dataForType:type];
            if (data != nil) {
                [copy setData:data forType:type];
            }
        }
        [copies addObject:copy];
        [copy release];
    }
    return [copies retain];
}

static void pttPressCommandV(void) {
    CGEventSourceRef source = CGEventSourceCreate(kCGEventSourceStateHIDSystemState);
    CGEventRef vDown = CGEventCreateKeyboardEvent(source, kVK_ANSI_V, true);
    CGEventRef vUp = CGEventCreateKeyboardEvent(source, kVK_ANSI_V, false);
    CGEventSetFlags(vDown, kCGEventFlagMaskCommand);
    CGEventSetFlags(vUp, kCGEventFlagMaskCommand);
    CGEventPost(kCGHIDEventTap, vDown);
    CGEventPost(kCGHIDEventTap, vUp);
    CFRelease(vDown);
    CFRelease(vUp);
    if (source != NULL) {
        CFRelease(source);
    }
}

void pttPasteIntoFrontAppThenRestoreClipboard(const char *utf8Text, double secondsBeforeRestoringClipboard) {
    NSString *text = [NSString stringWithUTF8String:utf8Text];
    dispatch_sync(dispatch_get_main_queue(), ^{
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
        NSArray<NSPasteboardItem *> *saved = pttCopyEveryClipboardItemAndType(pasteboard);

        [pasteboard clearContents];
        [pasteboard setString:text forType:NSPasteboardTypeString];
        [pasteboard setData:[NSData data] forType:pttConcealedTypeSoClipboardManagersSkipIt];
        [pasteboard setData:[NSData data] forType:pttTransientTypeSoClipboardManagersSkipIt];
        NSInteger changeCountHoldingOurText = pasteboard.changeCount;

        pttPressCommandV();

        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(secondsBeforeRestoringClipboard * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
            BOOL userCopiedSomethingSince = pasteboard.changeCount != changeCountHoldingOurText;
            if (!userCopiedSomethingSince) {
                [pasteboard clearContents];
                if (saved.count > 0) {
                    [pasteboard writeObjects:saved];
                }
            }
            [saved release];
        });
    });
}

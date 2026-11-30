#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>
#import <IOKit/hidsystem/IOHIDLib.h>
#import <IOKit/hidsystem/IOHIDParameter.h>
#include "capslock_darwin.h"

extern void goTalkKeyWentDown(void);
extern void goTalkKeyWentUp(void);

static CFMachPortRef pttTalkKeyTap;
static CFRunLoopSourceRef pttTalkKeyTapSource;
static int64_t pttTalkKeyCode;

static CGEventRef pttOnTalkKeyEventSwallowOnlyTheTalkKey(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *unused) {
    BOOL macOSDisabledTheTap = type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput;
    if (macOSDisabledTheTap) {
        if (pttTalkKeyTap != NULL) {
            CGEventTapEnable(pttTalkKeyTap, true);
        }
        return event;
    }
    if (type != kCGEventKeyDown && type != kCGEventKeyUp) {
        return event;
    }
    if (CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode) != pttTalkKeyCode) {
        return event;
    }
    if (type == kCGEventKeyUp) {
        goTalkKeyWentUp();
    } else if (CGEventGetIntegerValueField(event, kCGKeyboardEventAutorepeat) == 0) {
        goTalkKeyWentDown();
    }
    return NULL;
}

static void pttRunOnMainThreadAndWait(dispatch_block_t block) {
    if ([NSThread isMainThread]) {
        block();
    } else {
        dispatch_sync(dispatch_get_main_queue(), block);
    }
}

void pttAskForAccessibilityPermission(void) {
    NSDictionary *options = @{(__bridge NSString *)kAXTrustedCheckOptionPrompt: @YES};
    AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)options);
}

int pttHasAccessibilityPermission(void) {
    return AXIsProcessTrusted() ? 1 : 0;
}

int pttHasInputMonitoringPermission(void) {
    return CGPreflightListenEventAccess() ? 1 : 0;
}

void pttAskForInputMonitoringPermission(void) {
    CGRequestListenEventAccess();
}

int pttStartTalkKeyTap(int keyCode) {
    __block int started = 0;
    pttRunOnMainThreadAndWait(^{
        if (pttTalkKeyTap != NULL) {
            started = 1;
            return;
        }
        pttTalkKeyCode = keyCode;
        CGEventMask keyDownAndUp = CGEventMaskBit(kCGEventKeyDown) | CGEventMaskBit(kCGEventKeyUp);
        pttTalkKeyTap = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault, keyDownAndUp, pttOnTalkKeyEventSwallowOnlyTheTalkKey, NULL);
        if (pttTalkKeyTap == NULL) {
            return;
        }
        pttTalkKeyTapSource = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, pttTalkKeyTap, 0);
        CFRunLoopAddSource(CFRunLoopGetMain(), pttTalkKeyTapSource, kCFRunLoopCommonModes);
        CGEventTapEnable(pttTalkKeyTap, true);
        started = 1;
    });
    return started;
}

void pttStopTalkKeyTap(void) {
    pttRunOnMainThreadAndWait(^{
        if (pttTalkKeyTap == NULL) {
            return;
        }
        CGEventTapEnable(pttTalkKeyTap, false);
        CFRunLoopRemoveSource(CFRunLoopGetMain(), pttTalkKeyTapSource, kCFRunLoopCommonModes);
        CFRelease(pttTalkKeyTapSource);
        CFMachPortInvalidate(pttTalkKeyTap);
        CFRelease(pttTalkKeyTap);
        pttTalkKeyTapSource = NULL;
        pttTalkKeyTap = NULL;
    });
}

void pttToggleCapsLock(void) {
    io_service_t hidSystem = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching(kIOHIDSystemClass));
    if (hidSystem == IO_OBJECT_NULL) {
        return;
    }
    io_connect_t connection;
    if (IOServiceOpen(hidSystem, mach_task_self(), kIOHIDParamConnectType, &connection) == KERN_SUCCESS) {
        bool capsLockOn = false;
        IOHIDGetModifierLockState(connection, kIOHIDCapsLockState, &capsLockOn);
        IOHIDSetModifierLockState(connection, kIOHIDCapsLockState, !capsLockOn);
        IOServiceClose(connection);
    }
    IOObjectRelease(hidSystem);
}

#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>
#import <IOKit/hidsystem/IOHIDLib.h>
#import <IOKit/hidsystem/IOHIDParameter.h>
#include "capslock_darwin.h"

extern void goTalkKeyWentDown(void);
extern void goTalkKeyWentUp(void);
extern void goWebhookKeyWentDown(void);
extern void goWebhookKeyWentUp(void);
extern void goWebhookKeyUsedInAShortcut(void);

static const int64_t pttNoWebhookKey = -1;

static CFMachPortRef pttTalkKeyTap;
static CFRunLoopSourceRef pttTalkKeyTapSource;
static int64_t pttTalkKeyCode;
static int64_t pttWebhookKeyCode = pttNoWebhookKey;
static uint64_t pttWebhookKeyDeviceModifierMask;
static BOOL pttWebhookModifierIsDown;

static BOOL pttWebhookKeyIsAModifier(void) {
    return pttWebhookKeyDeviceModifierMask != 0;
}

static void pttFollowWebhookModifier(CGEventRef event) {
    BOOL down = (CGEventGetFlags(event) & pttWebhookKeyDeviceModifierMask) != 0;
    if (down == pttWebhookModifierIsDown) {
        return;
    }
    pttWebhookModifierIsDown = down;
    if (down) {
        goWebhookKeyWentDown();
    } else {
        goWebhookKeyWentUp();
    }
}

static CGEventRef pttOnFunctionKeyEventSwallowIt(CGEventType type, CGEventRef event, void (*wentDown)(void), void (*wentUp)(void)) {
    if (type == kCGEventKeyUp) {
        wentUp();
    } else if (CGEventGetIntegerValueField(event, kCGKeyboardEventAutorepeat) == 0) {
        wentDown();
    }
    return NULL;
}

static CGEventRef pttOnKeyEventSwallowOnlyOurFunctionKeys(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *unused) {
    BOOL macOSDisabledTheTap = type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput;
    if (macOSDisabledTheTap) {
        if (pttTalkKeyTap != NULL) {
            CGEventTapEnable(pttTalkKeyTap, true);
        }
        return event;
    }
    int64_t keyCode = CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
    if (type == kCGEventFlagsChanged) {
        if (pttWebhookKeyIsAModifier() && keyCode == pttWebhookKeyCode) {
            pttFollowWebhookModifier(event);
        }
        return event;
    }
    if (type != kCGEventKeyDown && type != kCGEventKeyUp) {
        return event;
    }
    if (keyCode == pttTalkKeyCode) {
        return pttOnFunctionKeyEventSwallowIt(type, event, goTalkKeyWentDown, goTalkKeyWentUp);
    }
    if (!pttWebhookKeyIsAModifier() && keyCode == pttWebhookKeyCode) {
        return pttOnFunctionKeyEventSwallowIt(type, event, goWebhookKeyWentDown, goWebhookKeyWentUp);
    }
    if (pttWebhookModifierIsDown && type == kCGEventKeyDown) {
        goWebhookKeyUsedInAShortcut();
    }
    return event;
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
        CGEventMask keysAndModifiers = CGEventMaskBit(kCGEventKeyDown) | CGEventMaskBit(kCGEventKeyUp) | CGEventMaskBit(kCGEventFlagsChanged);
        pttTalkKeyTap = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault, keysAndModifiers, pttOnKeyEventSwallowOnlyOurFunctionKeys, NULL);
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

void pttListenForWebhookKey(int keyCode, unsigned long long deviceModifierMask) {
    dispatch_async(dispatch_get_main_queue(), ^{
        pttWebhookKeyCode = keyCode;
        pttWebhookKeyDeviceModifierMask = deviceModifierMask;
        pttWebhookModifierIsDown = NO;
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

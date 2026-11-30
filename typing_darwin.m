#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#include <unistd.h>
#include "typing_darwin.h"

enum { pttLongestStringOneKeyEventCarries = 20 };
static const useconds_t pttPauseSoSlowAppsDropNoKeystrokes = 3000;

static void pttPostKeyDownAndUp(CGKeyCode keyCode, NSString *characters) {
    CGEventSourceRef source = CGEventSourceCreate(kCGEventSourceStateHIDSystemState);
    CGEventRef down = CGEventCreateKeyboardEvent(source, keyCode, true);
    CGEventRef up = CGEventCreateKeyboardEvent(source, keyCode, false);
    CGEventSetFlags(down, 0);
    CGEventSetFlags(up, 0);
    if (characters != nil) {
        UniChar buffer[pttLongestStringOneKeyEventCarries];
        NSUInteger length = characters.length;
        [characters getCharacters:buffer range:NSMakeRange(0, length)];
        CGEventKeyboardSetUnicodeString(down, length, buffer);
        CGEventKeyboardSetUnicodeString(up, length, buffer);
    }
    CGEventPost(kCGHIDEventTap, down);
    CGEventPost(kCGHIDEventTap, up);
    CFRelease(down);
    CFRelease(up);
    if (source != NULL) {
        CFRelease(source);
    }
    usleep(pttPauseSoSlowAppsDropNoKeystrokes);
}

void pttTypeText(const char *utf8Text) {
    NSString *text = [NSString stringWithUTF8String:utf8Text];
    NSUInteger position = 0;
    while (position < text.length) {
        NSUInteger length = MIN(pttLongestStringOneKeyEventCarries, text.length - position);
        NSRange chunk = [text rangeOfComposedCharacterSequencesForRange:NSMakeRange(position, length)];
        if (chunk.length > pttLongestStringOneKeyEventCarries) {
            chunk = [text rangeOfComposedCharacterSequenceAtIndex:position];
        }
        pttPostKeyDownAndUp(kVK_ANSI_A, [text substringWithRange:chunk]);
        position = NSMaxRange(chunk);
    }
}

void pttPressBackspace(int times) {
    for (int i = 0; i < times; i++) {
        pttPostKeyDownAndUp(kVK_Delete, nil);
    }
}

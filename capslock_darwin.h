#ifndef PTT_CAPSLOCK_DARWIN_H
#define PTT_CAPSLOCK_DARWIN_H

void pttAskForAccessibilityPermission(void);
int pttStartTalkKeyTap(int keyCode);
void pttStopTalkKeyTap(void);
void pttToggleCapsLock(void);

#endif

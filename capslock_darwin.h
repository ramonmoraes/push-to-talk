#ifndef PTT_CAPSLOCK_DARWIN_H
#define PTT_CAPSLOCK_DARWIN_H

void pttAskForAccessibilityPermission(void);
int pttHasAccessibilityPermission(void);
int pttHasInputMonitoringPermission(void);
void pttAskForInputMonitoringPermission(void);
int pttStartTalkKeyTap(int keyCode);
void pttStopTalkKeyTap(void);
void pttToggleCapsLock(void);
void pttListenForWebhookKey(int keyCode, unsigned long long deviceModifierMask);

#endif

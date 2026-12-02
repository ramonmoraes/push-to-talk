#ifndef PTT_MENUBAR_DARWIN_H
#define PTT_MENUBAR_DARWIN_H

enum {
    PTTIndicatorIdle = 0,
    PTTIndicatorRecording = 1,
    PTTIndicatorTranscribing = 2,
};

void pttInstallMenuBarIcon(void);
void pttShowIndicator(int indicator);
void pttBringAppToFront(void);
void pttClearModelMenu(void);
void pttAddModelMenuItem(const char *modelID, const char *title, const char *detail, int chosen);
void pttClearWebhookHotkeyMenu(void);
void pttAddWebhookHotkeyMenuItem(const char *hotkeyID, const char *title, int chosen);
void pttShowOutboxWaiting(int waiting);

#endif

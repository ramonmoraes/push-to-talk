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

#endif

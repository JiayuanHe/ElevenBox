//go:build darwin

#ifndef ELEVENBOX_TRAY_DARWIN_H
#define ELEVENBOX_TRAY_DARWIN_H

#define EB_TRAY_SHOW 1
#define EB_TRAY_TOGGLE 2
#define EB_TRAY_EMERGENCY 3
#define EB_TRAY_QUIT 4

void ebTrayStart(const void *iconBytes, int iconLen);
void ebTrayStop(void);
void ebTraySetBackground(int background);
void ebTraySetConnected(int connected);
void ebTrayUpdateIcon(const void *iconBytes, int iconLen);

extern int ebTrayIsConnected(void);
extern void ebTrayOnAction(int action);

#endif

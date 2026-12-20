//go:build darwin

#import <Cocoa/Cocoa.h>
#include "tray_darwin.h"

@interface EBTrayDelegate : NSObject <NSMenuDelegate>
@property (nonatomic, retain) NSMenuItem *toggleItem;
@property (nonatomic, retain) NSMenu *actions;
@end

@implementation EBTrayDelegate

- (void)dealloc {
    [_actions setDelegate:nil];
    [_actions release];
    [_toggleItem release];
    [super dealloc];
}

- (void)menuWillOpen:(NSMenu *)menu {
    (void)menu;
    if (self.toggleItem != nil) {
        int connected = ebTrayIsConnected();
        [self.toggleItem setTitle:(connected ? @"断开当前代理" : @"一键开启代理")];
    }
}

- (void)onStatusClick:(NSStatusBarButton *)button {
    NSEvent *event = [NSApp currentEvent];
    if (event.type == NSEventTypeRightMouseUp || (event.modifierFlags & NSEventModifierFlagControl)) {
        [self.actions popUpMenuPositioningItem:nil
                                   atLocation:NSMakePoint(0, NSMaxY(button.bounds))
                                       inView:button];
        return;
    }
    ebTrayOnAction(EB_TRAY_TOGGLE);
}

- (void)onShow:(id)sender {
    (void)sender;
    ebTrayOnAction(EB_TRAY_SHOW);
}

- (void)onToggle:(id)sender {
    (void)sender;
    ebTrayOnAction(EB_TRAY_TOGGLE);
}

- (void)onEmergency:(id)sender {
    (void)sender;
    ebTrayOnAction(EB_TRAY_EMERGENCY);
}

- (void)onQuit:(id)sender {
    (void)sender;
    ebTrayOnAction(EB_TRAY_QUIT);
}

@end

static NSStatusItem *gStatusItem = nil;
static EBTrayDelegate *gDelegate = nil;

static NSImage *ebCreateTrayImage(NSData *data) {
    if (data == nil || [data length] == 0) {
        return nil;
    }
    NSImage *img = [[NSImage alloc] initWithData:data];
    if (img == nil) {
        return nil;
    }
    [img setSize:NSMakeSize(18, 18)];
    [img setTemplate:NO];
    return img;
}

void ebTrayStart(const void *iconBytes, int iconLen) {
    @autoreleasepool {
        NSData *iconData = nil;
        if (iconBytes != NULL && iconLen > 0) {
            iconData = [NSData dataWithBytes:iconBytes length:(NSUInteger)iconLen];
        }

        dispatch_async(dispatch_get_main_queue(), ^{
            if (gStatusItem != nil) {
                return;
            }

            NSStatusItem *item = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];
            gStatusItem = item;

            if (item.button != nil) {
                [item.button setToolTip:@"ElevenBox · 单击开启代理，右键显示菜单"];
                NSImage *img = ebCreateTrayImage(iconData);
                if (img != nil) {
                    [item.button setImage:img];
                    [img release];
                } else {
                    [item.button setTitle:@"11"];
                }
            }

            EBTrayDelegate *delegate = [[EBTrayDelegate alloc] init];
            gDelegate = delegate;

            NSMenu *menu = [[NSMenu alloc] initWithTitle:@"ElevenBox"];
            [menu setDelegate:delegate];

            NSMenuItem *showItem = [[NSMenuItem alloc] initWithTitle:@"显示 ElevenBox 主窗口"
                                                             action:@selector(onShow:)
                                                      keyEquivalent:@""];
            [showItem setTarget:delegate];
            [menu addItem:showItem];
            [showItem release];

            NSMenuItem *toggleItem = [[NSMenuItem alloc] initWithTitle:@"一键开启代理"
                                                               action:@selector(onToggle:)
                                                        keyEquivalent:@""];
            [toggleItem setTarget:delegate];
            delegate.toggleItem = toggleItem;
            [menu addItem:toggleItem];
            [toggleItem release];

            NSMenuItem *emergencyItem = [[NSMenuItem alloc] initWithTitle:@"一键网络急救"
                                                                  action:@selector(onEmergency:)
                                                           keyEquivalent:@""];
            [emergencyItem setTarget:delegate];
            [menu addItem:emergencyItem];
            [emergencyItem release];

            [menu addItem:[NSMenuItem separatorItem]];

            NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"彻底退出 ElevenBox"
                                                             action:@selector(onQuit:)
                                                      keyEquivalent:@""];
            [quitItem setTarget:delegate];
            [menu addItem:quitItem];
            [quitItem release];

            // A directly attached menu consumes the primary click.
            delegate.actions = menu;
            [item.button setTarget:delegate];
            [item.button setAction:@selector(onStatusClick:)];
            [item.button sendActionOn:(NSEventMaskLeftMouseUp | NSEventMaskRightMouseUp)];
            [menu release];
        });
    }
}

void ebTraySetBackground(int background) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (background) {
            if (gStatusItem != nil) {
                [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
            }
        } else {
            [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
            [NSApp activateIgnoringOtherApps:YES];
        }
    });
}

void ebTraySetConnected(int connected) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSStatusBarButton *button = gStatusItem.button;
        [button setToolTip:connected ? @"ElevenBox · 已连接，单击断开，右键显示菜单"
                                     : @"ElevenBox · 单击开启代理，右键显示菜单"];
        [button setAppearsDisabled:!connected];
    });
}

void ebTrayStop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil) {
            [[NSStatusBar systemStatusBar] removeStatusItem:gStatusItem];
            [gStatusItem release];
            gStatusItem = nil;
        }
        if (gDelegate != nil) {
            [gDelegate release];
            gDelegate = nil;
        }
    });
}

void ebTrayUpdateIcon(const void *iconBytes, int iconLen) {
    @autoreleasepool {
        NSData *iconData = nil;
        if (iconBytes != NULL && iconLen > 0) {
            iconData = [NSData dataWithBytes:iconBytes length:(NSUInteger)iconLen];
        }

        dispatch_async(dispatch_get_main_queue(), ^{
            if (gStatusItem == nil || gStatusItem.button == nil) {
                return;
            }
            NSImage *img = ebCreateTrayImage(iconData);
            if (img != nil) {
                [gStatusItem.button setImage:img];
                [img release];
            }
        });
    }
}

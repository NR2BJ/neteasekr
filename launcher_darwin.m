#import <AppKit/AppKit.h>
#include <stdatomic.h>

static atomic_bool reopened = false;
@interface KoreanLauncher : NSObject <NSApplicationDelegate>
@end
@implementation KoreanLauncher
- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
    atomic_store(&reopened, true);
    return NO;
}
@end

bool takeReopen(void) { return atomic_exchange(&reopened, false); }

void serve(void) {
    @autoreleasepool {
        NSApplication *app = [NSApplication sharedApplication];
        KoreanLauncher *delegate = [[KoreanLauncher alloc] init];
        app.delegate = delegate;
        [app run];
        [delegate release];
    }
}

static NSString *const clientID = @"com.netease.163music";
bool musicRunning(void) {
    @autoreleasepool {
        return [NSRunningApplication runningApplicationsWithBundleIdentifier:clientID].count > 0;
    }
}
char *musicExecutable(void) {
    @autoreleasepool {
        NSURL *url = [[NSWorkspace sharedWorkspace] URLForApplicationWithBundleIdentifier:clientID];
        NSString *path = url ? [NSBundle bundleWithURL:url].executablePath : nil;
        return strdup(path ? path.fileSystemRepresentation : "");
    }
}

bool alert(const char *message, bool retry) {
    @autoreleasepool {
        CFOptionFlags response = 0;
        SInt32 err = CFUserNotificationDisplayAlert(0, kCFUserNotificationNoteAlertLevel, NULL, NULL, NULL,
            CFSTR("NetEaseMusic KO"), (CFStringRef)[NSString stringWithUTF8String:message],
            retry ? CFSTR("다시 시도") : CFSTR("확인"), retry ? CFSTR("취소") : NULL, NULL, &response);
        return err == 0 && response == kCFUserNotificationDefaultResponse;
    }
}

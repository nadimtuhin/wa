#import "bridge.h"
#import <AppKit/AppKit.h>


bool waIsTrusted(void) { return AXIsProcessTrusted(); }

// AppKit only refreshes its list of running apps while the main run loop turns.
static void refreshAppState(void) { CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.05, false); }

pid_t waProcessID(const char *bundleID) {
    @autoreleasepool {
        refreshAppState();
        NSArray *apps = [NSRunningApplication runningApplicationsWithBundleIdentifier:@(bundleID)];
        return apps.count == 0 ? 0 : [apps[0] processIdentifier];
    }
}

pid_t waFrontmostProcessID(void) {
    @autoreleasepool {
        refreshAppState();
        return NSWorkspace.sharedWorkspace.frontmostApplication.processIdentifier;
    }
}

void waActivate(pid_t process) {
    @autoreleasepool {
        [[NSRunningApplication runningApplicationWithProcessIdentifier:process] activateWithOptions:0];
    }
}

static AXError copyAttribute(AXUIElementRef element, CFStringRef attribute, CFTypeID type, CFTypeRef *value) {
    *value = NULL;
    AXError result = AXUIElementCopyAttributeValue(element, attribute, value);
    if (result == kAXErrorNoValue) return kAXErrorSuccess;
    if (result == kAXErrorSuccess && *value != NULL && CFGetTypeID(*value) != type) {
        CFRelease(*value);
        *value = NULL;
    }
    return result;
}

AXError waCopyString(AXUIElementRef element, CFStringRef attribute, char **text) {
    *text = NULL;
    CFTypeRef value;
    AXError result = copyAttribute(element, attribute, CFStringGetTypeID(), &value);
    if (result != kAXErrorSuccess || value == NULL) return result;
    @autoreleasepool {
        const char *utf8 = [(__bridge NSString *)value UTF8String];
        if (utf8 != NULL) *text = strdup(utf8);
    }
    CFRelease(value);
    return result;
}

AXError waCopyChildren(AXUIElementRef element, CFArrayRef *children) {
    CFTypeRef value;
    AXError result = copyAttribute(element, kAXChildrenAttribute, CFArrayGetTypeID(), &value);
    *children = result == kAXErrorSuccess ? value : NULL;
    return result;
}

bool waIsFocused(AXUIElementRef element) {
    CFTypeRef value;
    if (copyAttribute(element, kAXFocusedAttribute, CFBooleanGetTypeID(), &value) != kAXErrorSuccess || value == NULL) return false;
    bool isFocused = CFBooleanGetValue(value);
    CFRelease(value);
    return isFocused;
}

AXUIElementRef waChildAt(CFArrayRef children, CFIndex index) {
    return (AXUIElementRef)CFArrayGetValueAtIndex(children, index);
}

bool waPress(AXUIElementRef element) {
    return AXUIElementPerformAction(element, kAXPressAction) == kAXErrorSuccess;
}

bool waScrollPage(AXUIElementRef element, bool isDown) {
    return AXUIElementPerformAction(element, isDown ? CFSTR("AXScrollDownByPage") : CFSTR("AXScrollUpByPage")) == kAXErrorSuccess;
}
bool waSetValue(AXUIElementRef element, const char *text) {
    @autoreleasepool {
        return AXUIElementSetAttributeValue(element, kAXValueAttribute, (__bridge CFStringRef)@(text)) == kAXErrorSuccess;
    }
}

#include <ApplicationServices/ApplicationServices.h>
#include <stdbool.h>

bool waIsTrusted(void);
pid_t waProcessID(const char *bundleID);
pid_t waFrontmostProcessID(void);
void waActivate(pid_t process);

// *text is malloc'd, or NULL when the attribute is empty.
AXError waCopyString(AXUIElementRef element, CFStringRef attribute, char **text);
// *children is NULL when there are none.
AXError waCopyChildren(AXUIElementRef element, CFArrayRef *children);
bool waIsFocused(AXUIElementRef element);
AXUIElementRef waChildAt(CFArrayRef children, CFIndex index);
bool waPress(AXUIElementRef element);
bool waSetValue(AXUIElementRef element, const char *text);

void waTypeText(pid_t process, const UniChar *text, size_t length);
void waTypeBackspace(pid_t process);

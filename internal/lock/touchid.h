#include <stdbool.h>

// Shows the macOS Touch ID or password prompt and waits for the answer.
// On refusal *problem is a malloc'd explanation.
bool waAuthenticate(const char *reason, int timeoutSeconds, char **problem);

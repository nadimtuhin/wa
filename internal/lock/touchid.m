#import "touchid.h"
#import <LocalAuthentication/LocalAuthentication.h>

bool waAuthenticate(const char *reason, int timeoutSeconds, char **problem) {
    *problem = NULL;
    @autoreleasepool {
        LAContext *context = [LAContext new];
        dispatch_semaphore_t answered = dispatch_semaphore_create(0);
        __block BOOL isApproved = NO;
        __block NSString *explanation = nil;
        [context evaluatePolicy:LAPolicyDeviceOwnerAuthentication
                localizedReason:@(reason)
                          reply:^(BOOL success, NSError *error) {
                              isApproved = success;
                              explanation = error.localizedDescription;
                              dispatch_semaphore_signal(answered);
                          }];
        dispatch_time_t limit = dispatch_time(DISPATCH_TIME_NOW, (int64_t)timeoutSeconds * NSEC_PER_SEC);
        if (dispatch_semaphore_wait(answered, limit) != 0) {
            [context invalidate];
            *problem = strdup("nobody answered the prompt in time");
            return false;
        }
        if (!isApproved) *problem = strdup((explanation ?: @"the prompt was refused").UTF8String);
        return isApproved;
    }
}

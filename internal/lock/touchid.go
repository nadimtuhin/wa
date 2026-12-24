package lock

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework LocalAuthentication
#include <stdlib.h>
#include "touchid.h"
*/
import "C"

import (
	"fmt"
	"unsafe"
)

const promptTimeoutSeconds = 60

func askForTouchID(reason string) error {
	text := C.CString(reason)
	defer C.free(unsafe.Pointer(text))
	var problem *C.char
	if bool(C.waAuthenticate(text, promptTimeoutSeconds, &problem)) {
		return nil
	}
	defer C.free(unsafe.Pointer(problem))
	return fmt.Errorf("wa is locked: %s", C.GoString(problem))
}

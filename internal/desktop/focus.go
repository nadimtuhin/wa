package desktop

// #include "bridge.h"
import "C"

// rememberFocus returns a function that gives focus back to the app in front now, if WhatsApp took it.
func rememberFocus() func() {
	previous := C.waFrontmostProcessID()
	return func() {
		if previous != 0 && C.waFrontmostProcessID() != previous {
			C.waActivate(previous)
		}
	}
}

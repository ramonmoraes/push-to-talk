package main

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#include "overlay_darwin.h"
*/
import "C"

import "unsafe"

func showOverlay(committed, guess string) {
	cCommitted, cGuess := C.CString(committed), C.CString(guess)
	defer C.free(unsafe.Pointer(cCommitted))
	defer C.free(unsafe.Pointer(cGuess))
	C.pttShowOverlay(cCommitted, cGuess)
}

func hideOverlay() { C.pttHideOverlay() }

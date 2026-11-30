package main

/*
#cgo LDFLAGS: -framework Cocoa -framework Carbon
#include <stdlib.h>
#include "typing_darwin.h"
*/
import "C"

import "unsafe"

type keystrokesIntoFrontApp struct{}

func (keystrokesIntoFrontApp) typeText(text string) {
	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	C.pttTypeText(cText)
}

func (keystrokesIntoFrontApp) pressBackspace(times int) { C.pttPressBackspace(C.int(times)) }

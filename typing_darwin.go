package main

/*
#cgo LDFLAGS: -framework Cocoa -framework Carbon
#include <stdlib.h>
#include "typing_darwin.h"
*/
import "C"

import (
	"time"
	"unsafe"
)

const waitForTheFrontAppToReadThePasteBeforeRestoringClipboard = 1 * time.Second

func pasteIntoFrontApp(text string) {
	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	C.pttPasteIntoFrontAppThenRestoreClipboard(cText, C.double(waitForTheFrontAppToReadThePasteBeforeRestoringClipboard.Seconds()))
}

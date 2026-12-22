// Package desktop shows a local web page in a native window.
package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
void rbRun(const char *url, const char *folder);
void rbSetFolder(const char *folder);
void rbShowFolder(void);
void rbOthersHome(void);
char *rbChooseFolder(const char *start);
int rbRetry(const char *title, const char *text, const char *folder);
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// AppKit only works on the process's first thread; init runs on it.
func init() { runtime.LockOSThread() }

var onQuit func()

//export rbOnQuit
func rbOnQuit() { onQuit() }

// Run opens the window on url and does not return: the process ends when
// the last window is closed, after calling quit. folder is what the menu
// item "Show Config Folder" opens. Call it, and Retry, from the main
// goroutine.
func Run(url, folder string, quit func()) error {
	onQuit = quit
	u, f := C.CString(url), C.CString(folder)
	defer C.free(unsafe.Pointer(u))
	defer C.free(unsafe.Pointer(f))
	C.rbRun(u, f)
	return nil
}

// What to do about a folder that does not load.
const (
	Quit = iota
	TryAgain
	ChooseOther
)

// Retry shows a problem with the files in folder, offers to open it, and
// returns Quit, TryAgain or ChooseOther.
func Retry(title, text, folder string) int {
	a, b, f := C.CString(title), C.CString(text), C.CString(folder)
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(b))
	defer C.free(unsafe.Pointer(f))
	return int(C.rbRetry(a, b, f))
}

// The functions below may be called from any goroutine.

// ChooseFolder asks for a folder, beginning at start; "" when cancelled.
func ChooseFolder(start string) string {
	c := C.CString(start)
	defer C.free(unsafe.Pointer(c))
	out := C.rbChooseFolder(c)
	if out == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out)
}

// SetFolder changes what "Show Folder in Finder" opens.
func SetFolder(folder string) {
	c := C.CString(folder)
	defer C.free(unsafe.Pointer(c))
	C.rbSetFolder(c)
}

// ShowFolder opens the folder in Finder.
func ShowFolder() { C.rbShowFolder() }

// OthersHome sends every tab but the current one to the start page.
func OthersHome() { C.rbOthersHome() }

//go:build windows

package httpapp

import (
	"syscall"
	"unsafe"

	"kelin-go/internal/legacy"
)

var nativeMessageLCMapString = syscall.NewLazyDLL("kernel32.dll").NewProc("LCMapStringW")

// VisualBasic StrConv uses Windows NLS, not a hand-authored Unicode dictionary.
// The native target's original culture is zh-CN LCID 0x0804. No CLR executes.
func nativeMessageNLSConvert(source legacy.Text, traditional bool) (legacy.Text, error) {
	if len(source) == 0 {
		return legacy.Text{}, nil
	}
	flags := uintptr(0x02000000)
	if traditional {
		flags = 0x04000000
	}
	count, _, callError := nativeMessageLCMapString.Call(0x0804, flags, uintptr(unsafe.Pointer(&source[0])), uintptr(len(source)), 0, 0)
	if count == 0 {
		return nil, callError
	}
	dest := make(legacy.Text, int(count))
	written, _, callError := nativeMessageLCMapString.Call(0x0804, flags, uintptr(unsafe.Pointer(&source[0])), uintptr(len(source)), uintptr(unsafe.Pointer(&dest[0])), uintptr(len(dest)))
	if written == 0 {
		return nil, callError
	}
	return dest[:int(written)], nil
}

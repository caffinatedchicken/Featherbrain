package main

import (
	"syscall"
	"unsafe"
)

var playSound = syscall.NewLazyDLL("winmm.dll").NewProc("PlaySoundW")

// play returns at once. Windows plays the sound even when the page is closed.
func play() {
	const async, noDefault, memory = 1, 2, 4
	if playSound.Find() == nil {
		playSound.Call(uintptr(unsafe.Pointer(&klonk[0])), 0, async|noDefault|memory)
	}
}

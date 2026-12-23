package main

import (
	"sync"
	"syscall"
	"unsafe"
)

var playSound = syscall.NewLazyDLL("winmm.dll").NewProc("PlaySoundW")

// Windows reads the sound while it plays, so it must stay in memory until the next one.
var playing []byte
var playLock sync.Mutex

// play returns at once. Windows plays the sound even when the page is closed.
func play(sound string, vol int) {
	if vol <= 0 {
		return
	}
	playLock.Lock()
	defer playLock.Unlock()
	wav := makeSound(sound, vol)
	const async, noDefault, memory = 1, 2, 4
	if playSound.Find() == nil {
		playSound.Call(uintptr(unsafe.Pointer(&wav[0])), 0, async|noDefault|memory)
		playing = wav
	}
}

package main

import (
	"fmt"
	"log"
	"math/rand/v2"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// The popup is a plain Windows window drawn by hand. It stays on top until it
// is answered, but never takes the keyboard from the program in use.

const hasPopup = true

var (
	u32 = syscall.NewLazyDLL("user32.dll")
	g32 = syscall.NewLazyDLL("gdi32.dll")
	k32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClass = u32.NewProc("RegisterClassExW")
	pCreateWindow  = u32.NewProc("CreateWindowExW")
	pDefProc       = u32.NewProc("DefWindowProcW")
	pGetMessage    = u32.NewProc("GetMessageW")
	pDispatch      = u32.NewProc("DispatchMessageW")
	pSetTimer      = u32.NewProc("SetTimer")
	pShow          = u32.NewProc("ShowWindow")
	pSetPos        = u32.NewProc("SetWindowPos")
	pInvalidate    = u32.NewProc("InvalidateRect")
	pBeginPaint    = u32.NewProc("BeginPaint")
	pEndPaint      = u32.NewProc("EndPaint")
	pFillRect      = u32.NewProc("FillRect")
	pDrawText      = u32.NewProc("DrawTextW")
	pSysParam      = u32.NewProc("SystemParametersInfoW")
	pDpiAware      = u32.NewProc("SetProcessDPIAware")
	pDpi           = u32.NewProc("GetDpiForSystem")
	pLoadCursor    = u32.NewProc("LoadCursorW")
	pToClient      = u32.NewProc("ScreenToClient")
	pSetRgn        = u32.NewProc("SetWindowRgn")

	pCompatDC  = g32.NewProc("CreateCompatibleDC")
	pCompatBmp = g32.NewProc("CreateCompatibleBitmap")
	pSelect    = g32.NewProc("SelectObject")
	pDelObj    = g32.NewProc("DeleteObject")
	pDelDC     = g32.NewProc("DeleteDC")
	pBitBlt    = g32.NewProc("BitBlt")
	pDIBits    = g32.NewProc("SetDIBitsToDevice")
	pBrush     = g32.NewProc("CreateSolidBrush")
	pFont      = g32.NewProc("CreateFontW")
	pTextCol   = g32.NewProc("SetTextColor")
	pBkMode    = g32.NewProc("SetBkMode")
	pRoundRgn  = g32.NewProc("CreateRoundRectRgn")

	pModule = k32.NewProc("GetModuleHandleW")
)

type rect struct{ l, t, r, b int32 }

func (r rect) has(x, y int32) bool { return x >= r.l && x < r.r && y >= r.t && y < r.b }

type wndClass struct {
	size, style            uint32
	proc                   uintptr
	clsExtra, wndExtra     int32
	inst, icon, cursor, bg uintptr
	menu, name             *uint16
	iconSm                 uintptr
}

type paintStruct struct {
	dc       uintptr
	erase    int32
	r        rect
	res, inc int32
	pad      [32]byte
}

type msgStruct struct {
	hwnd   uintptr
	msg    uint32
	wp, lp uintptr
	time   uint32
	x, y   int32
	priv   uint32
}

type bmpInfo struct {
	size          uint32
	w, h          int32
	planes, bits  uint16
	comp, imgSize uint32
	xp, yp        int32
	used, imp     uint32
}

type popWin struct {
	g                *Igor
	hwnd             uintptr
	scale            float64
	w, h             int32
	note             Note
	more             int
	visible          bool
	sport            int
	begun            time.Time
	big, text, small uintptr
	later, done      rect
}

func ref(c uint32) uintptr { return uintptr(c>>16&255 | c&0xff00 | c&255<<16) }

func u16(s string) *uint16 {
	p, e := syscall.UTF16PtrFromString(s)
	if e != nil {
		p, _ = syscall.UTF16PtrFromString("?")
	}
	return p
}

func (p *popWin) px(v float64) int32 { return int32(v*p.scale + 0.5) }

func (p *popWin) box(l, t, r, b float64) rect { return rect{p.px(l), p.px(t), p.px(r), p.px(b)} }

func (p *popWin) font(size float64, weight int, face string) uintptr {
	f, _, _ := pFont.Call(uintptr(-p.px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16(face))))
	return f
}

func fill(dc uintptr, r rect, col uint32) {
	b, _, _ := pBrush.Call(ref(col))
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
	pDelObj.Call(b)
}

const (
	dtCenter = 0x1
	dtOne    = 0x4 | 0x20 // middle, single line
	dtWrap   = 0x10 | 0x2000 | 0x8000
	dtPlain  = 0x800 // & is just a letter
)

func write(dc, font uintptr, s string, r rect, col uint32, how uintptr) {
	old, _, _ := pSelect.Call(dc, font)
	pTextCol.Call(dc, ref(col))
	pDrawText.Call(dc, uintptr(unsafe.Pointer(u16(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), how|dtPlain)
	pSelect.Call(dc, old)
}

func (p *popWin) paint() {
	var ps paintStruct
	win, _, _ := pBeginPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
	if win == 0 {
		return
	}
	dc, _, _ := pCompatDC.Call(win)
	bmp, _, _ := pCompatBmp.Call(win, uintptr(p.w), uintptr(p.h))
	old, _, _ := pSelect.Call(dc, bmp)
	defer func() {
		pSelect.Call(dc, old)
		pDelObj.Call(bmp)
		pDelDC.Call(dc)
	}()
	pBkMode.Call(dc, 1)
	fill(dc, rect{0, 0, p.w, p.h}, 0xe5b454)
	b := max(p.px(2), 1)
	fill(dc, rect{b, b, p.w - b, p.h - b}, 0x20232a)

	now := sceneFor(p.sport, time.Since(p.note.At))
	img := sceneFrame(now, time.Since(p.begun).Seconds(), p.scale*1.5)
	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
	}
	iw, ih := int32(img.Rect.Dx()), int32(img.Rect.Dy())
	bi := bmpInfo{size: 40, w: iw, h: -ih, planes: 1, bits: 32}
	pDIBits.Call(dc, uintptr((p.w-iw)/2), uintptr(p.px(8)), uintptr(iw), uintptr(ih), 0, 0, 0, uintptr(ih),
		uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bi)), 0)

	write(dc, p.big, tplus(time.Since(p.note.At)), p.box(10, 196, 310, 238), 0xe5b454, dtCenter|dtOne)
	write(dc, p.text, p.note.Text, p.box(18, 240, 302, 292), 0xece8df, dtCenter|dtWrap)
	under := scenes[now].says
	if p.more > 0 {
		under = fmt.Sprintf("og %d mere bagefter", p.more)
	}
	write(dc, p.small, under, p.box(10, 293, 310, 313), 0xa5a79f, dtCenter|dtOne)
	fill(dc, p.later, 0x343944)
	left := "Om en time"
	if p.note.URL != "" {
		left = "Åbn"
	}
	write(dc, p.small, left, p.later, 0xece8df, dtCenter|dtOne)
	fill(dc, p.done, 0xe5b454)
	write(dc, p.small, "Set", p.done, 0x16181d, dtCenter|dtOne)
	pBitBlt.Call(win, 0, 0, uintptr(p.w), uintptr(p.h), dc, 0, 0, 0x00CC0020)
}

func (p *popWin) tick() {
	n, more, ok := p.g.waiting()
	if !ok {
		if p.visible {
			p.visible = false
			pShow.Call(p.hwnd, 0)
			pSetTimer.Call(p.hwnd, 1, 500, 0)
		}
		return
	}
	if !p.visible || n.ID != p.note.ID {
		p.sport = (p.sport + 1 + rand.IntN(len(sports)-1)) % len(sports) // never the same twice in a row
		p.begun = time.Now()
	}
	p.note, p.more = n, more
	if !p.visible {
		p.visible = true
		wa := rect{0, 0, 1024, 768}
		pSysParam.Call(0x30, 0, uintptr(unsafe.Pointer(&wa)), 0)
		m := p.px(16)
		// top of the pile, shown, but not made active
		pSetPos.Call(p.hwnd, ^uintptr(0), uintptr(wa.r-p.w-m), uintptr(wa.b-p.h-m), uintptr(p.w), uintptr(p.h), 0x10|0x40)
		pSetTimer.Call(p.hwnd, 1, 45, 0)
	}
	pInvalidate.Call(p.hwnd, 0, 0)
}

func (p *popWin) proc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	xy := func() (int32, int32) { return int32(int16(lp)), int32(int16(lp >> 16)) }
	switch msg {
	case 0x0F: // paint
		p.hwnd = hwnd
		p.paint()
		return 0
	case 0x14: // no flicker
		return 1
	case 0x113: // timer
		p.tick()
		return 0
	case 0x10: // close: the reminder must be answered, not lost
		return 0
	case 0x21: // clicked: do not take the keyboard
		return 3
	case 0x84: // everything but the buttons can be dragged
		q := struct{ x, y int32 }{}
		q.x, q.y = xy()
		pToClient.Call(hwnd, uintptr(unsafe.Pointer(&q)))
		if p.later.has(q.x, q.y) || p.done.has(q.x, q.y) {
			return 1
		}
		return 2
	case 0x202: // mouse up
		what := ""
		if x, y := xy(); p.done.has(x, y) {
			what = "set"
		} else if p.later.has(x, y) {
			what = "igen"
			if p.note.URL != "" {
				what = "aabn"
			}
		}
		if what != "" && p.visible {
			p.g.act(what, map[string]string{"id": fmt.Sprint(p.note.ID)})
			p.tick()
		}
		return 0
	}
	r, _, _ := pDefProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func popup(g *Igor) {
	runtime.LockOSThread() // a window belongs to one thread
	p := &popWin{g: g, scale: 1}
	pDpiAware.Call()
	if pDpi.Find() == nil {
		if d, _, _ := pDpi.Call(); d >= 96 {
			p.scale = float64(d) / 96
		}
	}
	p.w, p.h = p.px(320), p.px(368)
	p.later, p.done = p.box(18, 320, 156, 354), p.box(164, 320, 302, 354)
	p.big, p.text, p.small = p.font(32, 700, "Consolas"), p.font(18, 600, "Segoe UI"), p.font(14, 400, "Segoe UI")
	inst, _, _ := pModule.Call(0)
	cur, _, _ := pLoadCursor.Call(0, 32512)
	name := u16("FeatherBrainIgor")
	wc := wndClass{inst: inst, cursor: cur, name: name, proc: syscall.NewCallback(p.proc)}
	wc.size = uint32(unsafe.Sizeof(wc))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, e := pCreateWindow.Call(0x8|0x80|0x08000000, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(u16("Igor"))),
		0x80000000, 0, 0, uintptr(p.w), uintptr(p.h), 0, 0, inst, 0)
	if hwnd == 0 {
		log.Println("Igor kunne ikke lave sin popop:", e)
		return
	}
	p.hwnd = hwnd
	rgn, _, _ := pRoundRgn.Call(0, 0, uintptr(p.w+1), uintptr(p.h+1), uintptr(p.px(14)), uintptr(p.px(14)))
	pSetRgn.Call(hwnd, rgn, 0)
	pSetTimer.Call(hwnd, 1, 500, 0)
	var m msgStruct
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

//go:build windows

package strip

import (
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// 状态条窗口是任务栏（Shell_TrayWnd）的分层子窗口，放置在通知区域左侧，
// 位置与 Windows 11 上的 TrafficMonitor 一致。跨进程子窗口会与宿主进程线程共享输入队列，
// 任一线程卡死都会冻结整个任务栏：因此状态条窗口运行在独立线程上，
// 该线程只负责定位窗口与拷贝已绘制好的位图；绘制、采样等可能耗时的工作均在别处完成。
//
// 每次贴图前都会先检查窗口状态：Explorer 重启时旧任务栏会一并销毁子窗口，
// 下次贴图时会在新任务栏中重建窗口。

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procRegisterClassEx     = user32.NewProc("RegisterClassExW")
	procCreateWindowEx      = user32.NewProc("CreateWindowExW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procDefWindowProc       = user32.NewProc("DefWindowProcW")
	procGetMessage          = user32.NewProc("GetMessageW")
	procPeekMessage         = user32.NewProc("PeekMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessage     = user32.NewProc("DispatchMessageW")
	procPostThreadMessage   = user32.NewProc("PostThreadMessageW")
	procFindWindow          = user32.NewProc("FindWindowW")
	procFindWindowEx        = user32.NewProc("FindWindowExW")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procGetParent           = user32.NewProc("GetParent")
	procIsWindow            = user32.NewProc("IsWindow")
	procGetWindow           = user32.NewProc("GetWindow")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	procGetDpiForWindow     = user32.NewProc("GetDpiForWindow")
	procSendMessage         = user32.NewProc("SendMessageW")
	procLoadCursor          = user32.NewProc("LoadCursorW")

	gdi32                  = windows.NewLazySystemDLL("gdi32.dll")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")

	comctl32                 = windows.NewLazySystemDLL("comctl32.dll")
	procInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wmDestroy       = 0x0002
	wmQuit          = 0x0012
	wmMouseActivate = 0x0021
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmUser          = 0x0400
	wmApp           = 0x8000
	wmShow          = wmApp + 1
	wmTipOn         = wmApp + 2

	wsChild        = 0x40000000
	wsClipSiblings = 0x04000000
	wsPopup        = 0x80000000

	wsExLayered        = 0x00080000
	wsExNoActivate     = 0x08000000
	wsExNoParentNotify = 0x00000004
	wsExTopmost        = 0x00000008
	wsExToolWindow     = 0x00000080

	csDblClks      = 0x0008
	maNoActivate   = 3
	swpNoActivate  = 0x0010
	swpShowWindow  = 0x0040
	swpNoOwnerZ    = 0x0200
	gwHwndPrev     = 3
	ulwAlpha       = 0x2
	acSrcOver      = 0x00
	acSrcAlpha     = 0x01
	idcArrow       = 32512
	pmNoRemove     = 0x0000
	iccWin95       = 0x000000FF
	ttsAlwaysTip   = 0x01
	ttsNoPrefix    = 0x02
	ttfIDIsHwnd    = 0x0001
	ttfSubclass    = 0x0010
	ttmAddTool     = wmUser + 50
	ttmUpdateText  = wmUser + 57
	ttmSetMaxWidth = wmUser + 24
	ttmSetDelay    = wmUser + 3
	ttmActivate    = wmUser + 1
	ttdtAutoPop    = 2

	// fallbackRightSpace 是找不到通知区域时距离任务栏右端的预留 DIP 宽度，
	// 沿用 TrafficMonitor 的默认值。
	fallbackRightSpace = 280
)

var (
	className     = windows.StringToUTF16Ptr("TrafficMeterStrip")
	trayClass     = windows.StringToUTF16Ptr("Shell_TrayWnd")
	notifyClass   = windows.StringToUTF16Ptr("TrayNotifyWnd")
	tooltipsClass = windows.StringToUTF16Ptr("tooltips_class32")
)

type rect struct{ left, top, right, bottom int32 }

func (r rect) width() int32  { return r.right - r.left }
func (r rect) height() int32 { return r.bottom - r.top }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
	private uint32
}

// toolInfo 对应 Windows 结构体 TTTOOLINFOW。
type toolInfo struct {
	size     uint32
	flags    uint32
	hwnd     uintptr
	id       uintptr
	rect     rect
	instance uintptr
	text     *uint16
	lParam   uintptr
	reserved uintptr
}

// Callbacks 定义状态条上的点击回调。每个回调都在独立协程中执行，
// 避免阻塞状态条线程，并在回调返回前关闭悬停提示：这样展示右键菜单时
// 菜单关闭后回调才会返回，悬停提示就不会盖在菜单上方。
type Callbacks struct {
	DoubleClick func()
	RightClick  func()
}

// Host 管理状态条窗口及其专属线程。
type Host struct {
	cb     Callbacks
	thread uint32
	ready  chan struct{}

	mu    sync.Mutex
	image *Image
	tip   string

	// 以下窗口状态仅在窗口线程中访问。
	hwnd, tooltip uintptr
	placed        rect
	shownTip      string
	tipText       []uint16
	// surface 保存接收图像拷贝的位图；只要尺寸未变就一直复用。
	surface surface
}

// surface 封装一个内存 DC 及其选入的自顶向下 32 位 DIB 位图。
type surface struct {
	dc, bitmap, old uintptr
	bits            []byte
	w, h            int
}

// host 为全局唯一的 Host 实例，供窗口过程回调查找。
var host *Host

// Start 启动状态条线程。窗口会在收到首帧图像时创建并显示。
func Start(cb Callbacks) *Host {
	h := &Host{cb: cb, ready: make(chan struct{})}
	host = h
	go h.loop()
	<-h.ready
	return h
}

// Show 在任务栏上显示 img，并将状态条悬停提示更新为 tip。
func (h *Host) Show(img Image, tip string) {
	h.mu.Lock()
	h.image, h.tip = &img, tip
	h.mu.Unlock()
	_, _, _ = procPostThreadMessage.Call(uintptr(h.thread), wmShow, 0, 0)
}

// Close 移除状态条并结束其线程。
func (h *Host) Close() {
	_, _, _ = procPostThreadMessage.Call(uintptr(h.thread), wmQuit, 0, 0)
}

// Taskbar 读取绘制状态条所需的任务栏参数；当任务栏不存在（例如 Explorer 正在重启）时 ok 为 false。
func Taskbar() (Look, bool) {
	tb := taskbar()
	if tb == 0 {
		return Look{}, false
	}
	var r rect
	_, _, _ = procGetWindowRect.Call(tb, uintptr(unsafe.Pointer(&r)))
	dpi, _, _ := procGetDpiForWindow.Call(tb)
	if dpi == 0 {
		dpi = 96
	}
	return Look{Scale: float32(dpi) / 96, Height: int(r.height()), Dark: taskbarDark()}, r.height() > 0
}

func taskbar() uintptr {
	tb, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(trayClass)), 0)
	return tb
}

// taskbarDark 读取任务栏是否处于深色模式：Windows 将任务栏的主题模式记为“系统”主题。
func taskbarDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer func() { _ = k.Close() }()
	light, _, err := k.GetIntegerValue("SystemUsesLightTheme")
	return err != nil || light == 0
}

func (h *Host) loop() {
	runtime.LockOSThread()
	h.thread = windows.GetCurrentThreadId()
	var m msg
	// 线程调用一次消息查询后，系统才会为其建立消息队列。
	_, _, _ = procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmNoRemove)
	registerClass()
	close(h.ready)
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if m.hwnd == 0 && m.message == wmShow {
			h.present()
			continue
		}
		if m.hwnd == 0 && m.message == wmTipOn {
			h.activateTip(true)
			continue
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	h.destroy()
	h.surface.free()
}

func registerClass() {
	icc := struct{ size, classes uint32 }{8, iccWin95}
	_, _, _ = procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
	cursor, _, _ := procLoadCursor.Call(0, idcArrow)
	wc := struct {
		size, style                 uint32
		proc                        uintptr
		clsExtra, wndExtra          int32
		instance, icon, cursor, bg  uintptr
		menuName, className, iconSm uintptr
	}{
		style:     csDblClks,
		proc:      windows.NewCallback(wndProc),
		instance:  instance(),
		cursor:    cursor,
		className: uintptr(unsafe.Pointer(className)),
	}
	wc.size = uint32(unsafe.Sizeof(wc))
	_, _, _ = procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
}

func instance() uintptr {
	var mod windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &mod)
	return uintptr(mod)
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	h := host
	switch message {
	case wmLButtonDblClk:
		if h != nil {
			h.run(h.cb.DoubleClick)
		}
		return 0
	case wmRButtonUp:
		if h != nil {
			h.run(h.cb.RightClick)
		}
		return 0
	case wmMouseActivate:
		return maNoActivate
	case wmDestroy:
		if h != nil && h.hwnd == hwnd {
			h.forget()
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, message, wParam, lParam)
	return r
}

// run 在独立协程中执行点击回调，并在回调返回前关闭悬停提示。
func (h *Host) run(fn func()) {
	if fn == nil {
		return
	}
	h.activateTip(false)
	go func() {
		fn()
		_, _, _ = procPostThreadMessage.Call(uintptr(h.thread), wmTipOn, 0, 0)
	}()
}

// present 展示最新图像，必要时先创建或调整窗口位置。
func (h *Host) present() {
	h.mu.Lock()
	img, tip := h.image, h.tip
	h.mu.Unlock()
	if img == nil || img.W == 0 || img.H == 0 {
		return
	}
	tb := taskbar()
	if tb == 0 {
		h.destroy()
		return
	}
	if !h.alive(tb) {
		h.destroy()
		if !h.create(tb) {
			return
		}
	}
	h.place(tb, img)
	h.blit(img)
	h.setTip(tip)
}

// alive 报告状态条窗口是否仍存活于当前任务栏中。
func (h *Host) alive(tb uintptr) bool {
	if h.hwnd == 0 {
		return false
	}
	ok, _, _ := procIsWindow.Call(h.hwnd)
	parent, _, _ := procGetParent.Call(h.hwnd)
	return ok != 0 && parent == tb
}

func (h *Host) create(tb uintptr) bool {
	hwnd, _, _ := procCreateWindowEx.Call(wsExLayered|wsExNoActivate|wsExNoParentNotify,
		uintptr(unsafe.Pointer(className)), 0, wsChild|wsClipSiblings,
		0, 0, 1, 1, tb, 0, instance(), 0)
	if hwnd == 0 {
		return false
	}
	h.hwnd = hwnd
	h.tooltip, _, _ = procCreateWindowEx.Call(wsExTopmost|wsExToolWindow,
		uintptr(unsafe.Pointer(tooltipsClass)), 0,
		wsPopup|ttsAlwaysTip|ttsNoPrefix, 0, 0, 0, 0, hwnd, 0, instance(), 0)
	if h.tooltip != 0 {
		ti := h.toolInfo("")
		_, _, _ = procSendMessage.Call(h.tooltip, ttmAddTool, 0, uintptr(unsafe.Pointer(&ti)))
		_, _, _ = procSendMessage.Call(h.tooltip, ttmSetMaxWidth, 0, 800)
		_, _, _ = procSendMessage.Call(h.tooltip, ttmSetDelay, ttdtAutoPop, 30000)
	}
	return true
}

func (h *Host) destroy() {
	if h.tooltip != 0 {
		_, _, _ = procDestroyWindow.Call(h.tooltip)
	}
	if h.hwnd != 0 {
		_, _, _ = procDestroyWindow.Call(h.hwnd)
	}
	h.forget()
}

// forget 在窗口销毁后清空窗口状态字段。
func (h *Host) forget() {
	h.hwnd, h.tooltip, h.shownTip, h.placed = 0, 0, "", rect{}
}

// place 将窗口放到通知区域左侧、任务栏垂直居中位置，并置于任务栏其他子窗口之上。
func (h *Host) place(tb uintptr, img *Image) {
	var bar, notify rect
	_, _, _ = procGetWindowRect.Call(tb, uintptr(unsafe.Pointer(&bar)))
	right := int32(0)
	if n, _, _ := procFindWindowEx.Call(tb, 0, uintptr(unsafe.Pointer(notifyClass)), 0); n != 0 {
		_, _, _ = procGetWindowRect.Call(n, uintptr(unsafe.Pointer(&notify)))
		right = notify.left - bar.left
	}
	if right <= 0 {
		dpi, _, _ := procGetDpiForWindow.Call(tb)
		right = bar.width() - int32(fallbackRightSpace*max(dpi, 96)/96)
	}
	want := rect{left: right - int32(img.W), top: (bar.height() - int32(img.H)) / 2}
	want.right, want.bottom = want.left+int32(img.W), want.top+int32(img.H)
	above, _, _ := procGetWindow.Call(h.hwnd, gwHwndPrev)
	if want == h.placed && above == 0 {
		return
	}
	_, _, _ = procSetWindowPos.Call(h.hwnd, 0, uintptr(want.left), uintptr(want.top), uintptr(img.W), uintptr(img.H),
		swpNoActivate|swpNoOwnerZ|swpShowWindow)
	h.placed = want
}

// blit 将图像像素拷贝并提交到分层窗口。
func (h *Host) blit(img *Image) {
	sf := &h.surface
	if sf.w != img.W || sf.h != img.H {
		sf.free()
		if !sf.make(img.W, img.H) {
			return
		}
	}
	copy(sf.bits, img.Pix)
	size := struct{ cx, cy int32 }{int32(img.W), int32(img.H)}
	var src struct{ x, y int32 }
	blend := uint32(acSrcOver) | 255<<16 | acSrcAlpha<<24
	_, _, _ = procUpdateLayeredWindow.Call(h.hwnd, 0, 0, uintptr(unsafe.Pointer(&size)), sf.dc,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), ulwAlpha)
}

func (sf *surface) make(w, h int) bool {
	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return false
	}
	bi := struct {
		size                          uint32
		width, height                 int32
		planes, bitCount              uint16
		compression, sizeImage        uint32
		xPels, yPels, used, important uint32
	}{width: int32(w), height: -int32(h), planes: 1, bitCount: 32}
	bi.size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		_, _, _ = procDeleteDC.Call(dc)
		return false
	}
	old, _, _ := procSelectObject.Call(dc, bmp)
	*sf = surface{dc: dc, bitmap: bmp, old: old, bits: unsafe.Slice((*byte)(bits), w*h*4), w: w, h: h}
	return true
}

func (sf *surface) free() {
	if sf.dc == 0 {
		return
	}
	_, _, _ = procSelectObject.Call(sf.dc, sf.old)
	_, _, _ = procDeleteObject.Call(sf.bitmap)
	_, _, _ = procDeleteDC.Call(sf.dc)
	*sf = surface{}
}

func (h *Host) toolInfo(text string) toolInfo {
	h.tipText = windows.StringToUTF16(text)
	ti := toolInfo{flags: ttfIDIsHwnd | ttfSubclass, hwnd: h.hwnd, id: h.hwnd, instance: instance(), text: &h.tipText[0]}
	ti.size = uint32(unsafe.Sizeof(ti))
	return ti
}

// activateTip 启用或禁用悬停提示；禁用时同时隐藏当前已显示的提示框。
func (h *Host) activateTip(on bool) {
	if h.tooltip == 0 {
		return
	}
	var w uintptr
	if on {
		w = 1
	}
	_, _, _ = procSendMessage.Call(h.tooltip, ttmActivate, w, 0)
}

func (h *Host) setTip(tip string) {
	if h.tooltip == 0 || tip == h.shownTip {
		return
	}
	ti := h.toolInfo(tip)
	_, _, _ = procSendMessage.Call(h.tooltip, ttmUpdateText, 0, uintptr(unsafe.Pointer(&ti)))
	h.shownTip = tip
}

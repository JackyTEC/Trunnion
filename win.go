//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	comdlg32              = syscall.NewLazyDLL("comdlg32.dll")
	ole32                 = syscall.NewLazyDLL("ole32.dll")
	pMessageBoxW          = user32.NewProc("MessageBoxW")
	pGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
	pSetDpiContext        = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetSaveFileNameW     = comdlg32.NewProc("GetSaveFileNameW")
	pCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")
	pCoInitializeEx       = ole32.NewProc("CoInitializeEx")
	pCoUninitialize       = ole32.NewProc("CoUninitialize")
)

func init() {
	// crisp (not blurry) Save dialog on scaled displays; harmless where unsupported
	if pSetDpiContext.Find() == nil {
		pSetDpiContext.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	}
}

func fatal(msg string) {
	t, _ := syscall.UTF16PtrFromString(msg)
	c, _ := syscall.UTF16PtrFromString("Trunnion")
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10) // MB_ICONERROR
	os.Exit(1)
}

// ---------------------------------------------------------------- app window

func findBrowser() string {
	pf, pf86, local := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")
	for _, p := range []string{
		filepath.Join(pf86, `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(pf, `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(local, `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(pf, `Google\Chrome\Application\chrome.exe`),
		filepath.Join(pf86, `Google\Chrome\Application\chrome.exe`),
		filepath.Join(local, `Google\Chrome\Application\chrome.exe`),
		filepath.Join(pf, `BraveSoftware\Brave-Browser\Application\brave.exe`),
		filepath.Join(local, `BraveSoftware\Brave-Browser\Application\brave.exe`),
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func browserArgs(url string) []string {
	return []string{
		"--app=" + url,
		"--user-data-dir=" + filepath.Join(dataDir, "window"), // own profile: own window, portable, separate from your browsing
		"--window-size=1500,920",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-features=Translate",
	}
}

// openAppWindow starts the app window and closes done when that browser process exits.
func openAppWindow(url string, done chan struct{}) error {
	exe := findBrowser()
	if exe == "" { // no Edge/Chrome: use the default browser; the page's heartbeat tells us when it closes
		close(done)
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	}
	cmd := exec.Command(exe, browserArgs(url)...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { cmd.Wait(); close(done) }()
	return nil
}

// openWindow asks an already running Trunnion's browser for one more window.
func openWindow(url string) error {
	exe := findBrowser()
	if exe == "" {
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	}
	return exec.Command(exe, browserArgs(url)...).Start()
}

// ---------------------------------------------------------------- Save As dialog

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

const (
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnExplorer        = 0x00080000
)

var fileTypes = map[string][2]string{
	".glb":  {"Godot / glTF model (*.glb)", "*.glb"},
	".json": {"Trunnion project (*.trunnion.json)", "*.json"},
	".png":  {"PNG image (*.png)", "*.png"},
	".zip":  {"Zip archive (*.zip)", "*.zip"},
}

// saveDialog shows Windows' Save As box. Returns "" if the user cancelled.
func saveDialog(name, dir string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED: the Explorer-style dialog wants an STA
	defer pCoUninitialize.Call()

	ext := strings.ToLower(filepath.Ext(name))
	filter := ""
	if ft, ok := fileTypes[ext]; ok {
		filter = ft[0] + "\x00" + ft[1] + "\x00"
	}
	filter += "All files (*.*)\x00*.*\x00\x00"
	filterW := utf16.Encode([]rune(filter))

	buf := make([]uint16, 4096)
	copy(buf, utf16.Encode([]rune(name)))

	ofn := openFileName{
		lpstrFilter:  &filterW[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		flags:        ofnOverwritePrompt | ofnNoChangeDir | ofnPathMustExist | ofnExplorer,
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.hwndOwner, _, _ = pGetForegroundWindow.Call()
	var dirW, titleW, extW []uint16
	if dir != "" {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			dirW = utf16.Encode([]rune(dir + "\x00"))
			ofn.lpstrInitialDir = &dirW[0]
		}
	}
	titleW = utf16.Encode([]rune("Save " + name + "\x00"))
	ofn.lpstrTitle = &titleW[0]
	if ext != "" {
		extW = utf16.Encode([]rune(ext[1:] + "\x00"))
		ofn.lpstrDefExt = &extW[0]
	}

	r, _, _ := pGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filterW)
	runtime.KeepAlive(buf)
	runtime.KeepAlive(dirW)
	runtime.KeepAlive(titleW)
	runtime.KeepAlive(extW)
	if r == 0 {
		code, _, _ := pCommDlgExtendedError.Call()
		if code == 0 {
			return "", nil // cancelled
		}
		return "", errors.New(fmt.Sprintf("the Save dialog failed (code 0x%x)", code))
	}
	return syscall.UTF16ToString(buf), nil
}

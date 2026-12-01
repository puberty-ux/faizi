//go:build windows

// Package win holds the few Win32 calls the QC Lab setup and launcher need,
// using only the Go standard library (syscall).
package win

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")
	ole32   = syscall.NewLazyDLL("ole32.dll")
	advapi  = syscall.NewLazyDLL("advapi32.dll")

	procMessageBoxW          = user32.NewProc("MessageBoxW")
	procSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")
	procShellExecuteW        = shell32.NewProc("ShellExecuteW")
	procCoInitializeEx       = ole32.NewProc("CoInitializeEx")
	procCoUninitialize       = ole32.NewProc("CoUninitialize")
	procCoCreateInstance     = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
	procRegCreateKeyExW      = advapi.NewProc("RegCreateKeyExW")
	procRegSetValueExW       = advapi.NewProc("RegSetValueExW")
	procRegCloseKey          = advapi.NewProc("RegCloseKey")
	procRegDeleteTreeW       = advapi.NewProc("RegDeleteTreeW")
	procRegDeleteKeyW        = advapi.NewProc("RegDeleteKeyW")
)

// MessageBox flags and results.
const (
	MB_OK              = 0x0
	MB_YESNO           = 0x4
	MB_ICONERROR       = 0x10
	MB_ICONQUESTION    = 0x20
	MB_ICONWARNING     = 0x30
	MB_ICONINFORMATION = 0x40
	MB_DEFBUTTON2      = 0x100
	IDYES              = 6

	mbRTL = 0x80000 | 0x100000 | 0x10000 | 0x40000 // MB_RIGHT | MB_RTLREADING | MB_SETFOREGROUND | MB_TOPMOST
)

// LTR wraps left-to-right text (paths, versions) so it reads correctly inside a right-to-left message.
func LTR(s string) string { return "‪" + s + "‬" }

// Msg shows a right-to-left (Persian) message box and returns the button pressed.
func Msg(title, text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(title)
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags|mbRTL)
	return int(r)
}

type guid struct {
	d1     uint32
	d2, d3 uint16
	d4     [8]byte
}

var (
	folderDesktop      = guid{0xB4BFCC3A, 0xDB2C, 0x424C, [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
	folderPrograms     = guid{0xA77F5D77, 0x2E2B, 0x44C3, [8]byte{0xA6, 0xA2, 0xAB, 0xA6, 0x01, 0x05, 0x4A, 0x51}}
	folderLocalAppData = guid{0xF1B32785, 0x6FBA, 0x4FCF, [8]byte{0x9D, 0x55, 0x7B, 0x8E, 0x7F, 0x15, 0x70, 0x91}}

	clsidShellLink  = guid{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW  = guid{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile = guid{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

func knownFolder(id *guid) string {
	var p *uint16
	hr, _, _ := procSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if int32(hr) < 0 || p == nil {
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// DesktopDir is the user's real Desktop (follows OneDrive/folder redirection).
func DesktopDir() string {
	return firstNonEmpty(knownFolder(&folderDesktop), filepath.Join(os.Getenv("USERPROFILE"), "Desktop"))
}

// ProgramsDir is the user's Start Menu\Programs folder.
func ProgramsDir() string {
	return firstNonEmpty(knownFolder(&folderPrograms),
		filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`))
}

// LocalAppData is %LOCALAPPDATA%.
func LocalAppData() string {
	return firstNonEmpty(knownFolder(&folderLocalAppData), os.Getenv("LOCALAPPDATA"))
}

// ShellOpen opens a file with its default program.
func ShellOpen(path string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	f, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(f)), 0, 0, 1)
	if r <= 32 {
		return fmt.Errorf("ShellExecute failed (%d)", r)
	}
	return nil
}

// ---------- COM: .lnk shortcuts ----------

type comObj struct{ vtbl *[32]uintptr }

//go:uintptrescapes
func (o *comObj) call(i int, args ...uintptr) uintptr {
	a := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[i], a...)
	return r
}

func hrErr(what string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s: HRESULT 0x%08X", what, uint32(hr))
	}
	return nil
}

// CreateShortcut writes a Windows .lnk file pointing at target.
func CreateShortcut(lnk, target, workDir, description, icon string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}
	var link *comObj
	hr, _, _ = procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 0x1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if err := hrErr("CoCreateInstance(ShellLink)", hr); err != nil {
		return err
	}
	defer link.call(2) // Release

	u := func(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
	if err := hrErr("SetPath", link.call(20, uintptr(unsafe.Pointer(u(target))))); err != nil {
		return err
	}
	link.call(9, uintptr(unsafe.Pointer(u(workDir))))     // SetWorkingDirectory
	link.call(7, uintptr(unsafe.Pointer(u(description)))) // SetDescription
	link.call(17, uintptr(unsafe.Pointer(u(icon))), 0)    // SetIconLocation

	var pf *comObj
	if err := hrErr("QueryInterface(IPersistFile)", link.call(0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&pf)))); err != nil {
		return err
	}
	defer pf.call(2)
	return hrErr("IPersistFile.Save", pf.call(6, uintptr(unsafe.Pointer(u(lnk))), 1))
}

// ---------- Registry (HKEY_CURRENT_USER) ----------

const (
	regSZ    = 1
	regDWORD = 4
)

// RegValue is one value to store: string or uint32.
type RegValue struct {
	Name string
	Str  string
	Num  uint32
	IsNum bool
}

// RegWriteHKCU creates (or opens) HKCU\subKey and writes the given values.
func RegWriteHKCU(subKey string, values []RegValue) error {
	sk, _ := syscall.UTF16PtrFromString(subKey)
	var h syscall.Handle
	r, _, _ := procRegCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(sk)), 0, 0, 0,
		0x20006, // KEY_WRITE
		0, uintptr(unsafe.Pointer(&h)), 0)
	if r != 0 {
		return fmt.Errorf("RegCreateKeyEx: %v", syscall.Errno(r))
	}
	defer procRegCloseKey.Call(uintptr(h))
	for _, v := range values {
		name, _ := syscall.UTF16PtrFromString(v.Name)
		if v.IsNum {
			n := v.Num
			r, _, _ = procRegSetValueExW.Call(uintptr(h), uintptr(unsafe.Pointer(name)), 0, regDWORD, uintptr(unsafe.Pointer(&n)), 4)
		} else {
			data, _ := syscall.UTF16FromString(v.Str)
			r, _, _ = procRegSetValueExW.Call(uintptr(h), uintptr(unsafe.Pointer(name)), 0, regSZ, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
		}
		if r != 0 {
			return fmt.Errorf("RegSetValueEx %s: %v", v.Name, syscall.Errno(r))
		}
	}
	return nil
}

// RegDeleteHKCU removes HKCU\subKey and everything under it.
func RegDeleteHKCU(subKey string) {
	sk, _ := syscall.UTF16PtrFromString(subKey)
	procRegDeleteTreeW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(sk)))
	procRegDeleteKeyW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(sk)))
}

// RegReadDefault reads the default (unnamed) string value of a key under root, or "".
func RegReadDefault(root syscall.Handle, subKey string) string {
	sk, _ := syscall.UTF16PtrFromString(subKey)
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, sk, 0, syscall.KEY_READ, &h) != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf) * 2)
	var typ uint32
	if syscall.RegQueryValueEx(h, nil, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

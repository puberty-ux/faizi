//go:build windows

// QC-Lab.exe: opens QC-Lab.html (next to this exe) in its own app window
// using Microsoft Edge or Google Chrome, with a dedicated profile so the
// QC data is not lost when the user clears their normal browser data.
package main

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"qclab/internal/win"
)

const title = "QC Lab"

func exists(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

func findBrowser() string {
	var c []string
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles"), win.LocalAppData()} {
		if base != "" {
			c = append(c, filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`))
		}
	}
	const appPaths = `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`
	c = append(c,
		win.RegReadDefault(syscall.HKEY_LOCAL_MACHINE, appPaths+"msedge.exe"),
		win.RegReadDefault(syscall.HKEY_CURRENT_USER, appPaths+"msedge.exe"),
		win.RegReadDefault(syscall.HKEY_LOCAL_MACHINE, appPaths+"chrome.exe"),
		win.RegReadDefault(syscall.HKEY_CURRENT_USER, appPaths+"chrome.exe"))
	for _, base := range []string{os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), win.LocalAppData()} {
		if base != "" {
			c = append(c, filepath.Join(base, `Google\Chrome\Application\chrome.exe`))
		}
	}
	for _, p := range c {
		if p != "" && exists(p) {
			return p
		}
	}
	return ""
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		win.Msg(title, "خطا در یافتن مسیر برنامه.", win.MB_ICONERROR)
		return
	}
	dir := filepath.Dir(exe)
	html := filepath.Join(dir, "QC-Lab.html")
	if !exists(html) {
		win.Msg(title, "فایل برنامه پیدا نشد:\n"+win.LTR(html)+"\n\nلطفاً QC Lab را دوباره نصب کنید.", win.MB_ICONERROR)
		return
	}
	appURL := (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(html)}).String()
	profile := filepath.Join(win.LocalAppData(), "QC-Lab", "Profile")
	_ = os.MkdirAll(profile, 0o755)

	if b := findBrowser(); b != "" {
		cmd := exec.Command(b,
			"--app="+appURL,
			"--user-data-dir="+profile,
			"--no-first-run",
			"--no-default-browser-check",
			"--window-size=1366,860")
		cmd.Dir = dir
		if cmd.Start() == nil {
			return
		}
	}
	// Fallback: default browser (data then lives in that browser's normal profile).
	if win.ShellOpen(html) != nil {
		win.Msg(title, "مرورگر Microsoft Edge یا Google Chrome پیدا نشد.\nلطفاً یکی از آن‌ها را نصب کنید.", win.MB_ICONERROR)
	}
}

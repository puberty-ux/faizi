//go:build windows

// QC-Lab-Setup.exe: per-user installer (no admin rights needed).
//
//	QC-Lab-Setup.exe              install or update (asks first)
//	QC-Lab-Setup.exe /S           silent install
//	uninstall.exe /uninstall      remove (this same program, copied into the install folder)
package main

import (
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"qclab/internal/win"
)

//go:embed payload/QC-Lab.html payload/QC-Lab.exe
var payload embed.FS

const (
	title       = "نصب QC Lab"
	version     = "1.0.0"
	displayName = "QC Lab - کنترل کیفی آزمایشگاه"
	regKey      = `Software\Microsoft\Windows\CurrentVersion\Uninstall\QCLab`
	lnkName     = "QC Lab.lnk"
)

func installDir() string { return filepath.Join(win.LocalAppData(), "Programs", "QC-Lab") }
func dataDir() string    { return filepath.Join(win.LocalAppData(), "QC-Lab") }

func main() {
	uninstall, silent := false, false
	for _, a := range os.Args[1:] {
		switch strings.ToLower(strings.TrimLeft(a, "/-")) {
		case "uninstall", "u":
			uninstall = true
		case "s", "silent", "quiet":
			silent = true
		}
	}
	// Double-clicking the copied uninstall.exe should uninstall, not reinstall.
	if self, err := os.Executable(); err == nil && strings.EqualFold(filepath.Base(self), "uninstall.exe") {
		uninstall = true
	}
	if uninstall {
		doUninstall(silent)
	} else {
		doInstall(silent)
	}
}

func fail(silent bool, msg string, err error) {
	if !silent {
		win.Msg(title, msg+"\n\n"+win.LTR(err.Error()), win.MB_ICONERROR)
	}
	os.Exit(1)
}

func doInstall(silent bool) {
	dir := installDir()
	launcher := filepath.Join(dir, "QC-Lab.exe")
	_, statErr := os.Stat(launcher)
	update := statErr == nil

	if !silent {
		q := "برنامهٔ کنترل کیفی آزمایشگاه QC Lab (نسخهٔ " + win.LTR(version) + ") نصب شود؟\n\n" +
			"محل نصب:\n" + win.LTR(dir) + "\n\n" +
			"میان‌بر روی دسکتاپ و منوی Start ساخته می‌شود.\nبه دسترسی مدیر (Admin) و اینترنت نیازی نیست."
		if update {
			q = "QC Lab از قبل نصب است. به نسخهٔ " + win.LTR(version) + " به‌روزرسانی شود؟\n\n" +
				"داده‌های ثبت‌شدهٔ کنترل کیفی حفظ می‌شوند.\nاگر پنجرهٔ برنامه باز است، ابتدا آن را ببندید."
		}
		if win.Msg(title, q, win.MB_YESNO|win.MB_ICONQUESTION) != win.IDYES {
			return
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(silent, "ساخت پوشهٔ نصب ممکن نشد.", err)
	}
	var total int64
	for _, name := range []string{"QC-Lab.html", "QC-Lab.exe"} {
		b, _ := payload.ReadFile("payload/" + name)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			fail(silent, "کپی فایل‌های برنامه ممکن نشد. اگر برنامه باز است آن را ببندید و دوباره تلاش کنید.", err)
		}
		total += int64(len(b))
	}
	// Copy this program into the install folder as the uninstaller.
	uninst := filepath.Join(dir, "uninstall.exe")
	if self, err := os.Executable(); err == nil && !strings.EqualFold(filepath.Clean(self), uninst) {
		if b, err := os.ReadFile(self); err == nil {
			if err := os.WriteFile(uninst, b, 0o755); err != nil {
				fail(silent, "ساخت برنامهٔ حذف ممکن نشد.", err)
			}
			total += int64(len(b))
		}
	}

	var warns []string
	for _, folder := range []string{win.DesktopDir(), win.ProgramsDir()} {
		if folder == "" {
			continue
		}
		if err := win.CreateShortcut(filepath.Join(folder, lnkName), launcher, dir, displayName, launcher); err != nil {
			warns = append(warns, err.Error())
		}
	}

	err := win.RegWriteHKCU(regKey, []win.RegValue{
		{Name: "DisplayName", Str: displayName},
		{Name: "DisplayVersion", Str: version},
		{Name: "Publisher", Str: "QC Lab"},
		{Name: "DisplayIcon", Str: launcher + ",0"},
		{Name: "InstallLocation", Str: dir},
		{Name: "UninstallString", Str: `"` + uninst + `" /uninstall`},
		{Name: "QuietUninstallString", Str: `"` + uninst + `" /uninstall /S`},
		{Name: "NoModify", Num: 1, IsNum: true},
		{Name: "NoRepair", Num: 1, IsNum: true},
		{Name: "EstimatedSize", Num: uint32(total / 1024), IsNum: true},
	})
	if err != nil {
		warns = append(warns, err.Error())
	}

	if silent {
		return
	}
	msg := "نصب با موفقیت انجام شد.\n\nبرنامه را از میان‌بر «QC Lab» روی دسکتاپ یا منوی Start باز کنید.\n" +
		"یادآوری: به‌طور منظم از دکمهٔ «پشتیبان‌گیری» در برنامه استفاده کنید.\n\nاکنون اجرا شود؟"
	if len(warns) > 0 {
		msg = "نصب انجام شد، ولی ساخت میان‌بر یا ثبت در ویندوز کامل نشد:\n" + win.LTR(strings.Join(warns, "\n")) +
			"\n\nبرنامه را می‌توانید از این مسیر اجرا کنید:\n" + win.LTR(launcher) + "\n\nاکنون اجرا شود؟"
	}
	if win.Msg(title, msg, win.MB_YESNO|win.MB_ICONINFORMATION) == win.IDYES {
		_ = exec.Command(launcher).Start()
	}
}

func doUninstall(silent bool) {
	const t = "حذف QC Lab"
	deleteData := false
	if !silent {
		if win.Msg(t, "QC Lab از این رایانه حذف شود؟\n\nاگر پنجرهٔ برنامه باز است، ابتدا آن را ببندید.", win.MB_YESNO|win.MB_ICONQUESTION) != win.IDYES {
			return
		}
		deleteData = win.Msg(t, "داده‌های ثبت‌شدهٔ کنترل کیفی هم پاک شوند؟\n\n"+
			"«خیر» (پیشنهادی): داده‌ها روی رایانه می‌مانند و با نصب دوباره برمی‌گردند.\n"+
			"«بله»: همهٔ داده‌ها برای همیشه پاک می‌شوند. اگر پشتیبان نگرفته‌اید «خیر» را بزنید.",
			win.MB_YESNO|win.MB_ICONWARNING|win.MB_DEFBUTTON2) == win.IDYES
	}

	for _, folder := range []string{win.DesktopDir(), win.ProgramsDir()} {
		if folder != "" {
			_ = os.Remove(filepath.Join(folder, lnkName))
		}
	}
	win.RegDeleteHKCU(regKey)

	dir := installDir()
	for _, name := range []string{"QC-Lab.html", "QC-Lab.exe"} {
		_ = os.Remove(filepath.Join(dir, name))
	}
	var dataErr error
	if deleteData {
		dataErr = os.RemoveAll(dataDir())
	}

	// This program may be running from inside the install folder, so remove the
	// folder (and this exe) from a short-lived hidden cmd after we exit.
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		cmd := exec.Command("cmd.exe")
		cmd.Dir = os.TempDir() // must not run from inside the folder it deletes
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: 0x08000000, // CREATE_NO_WINDOW
			CmdLine:       fmt.Sprintf(`cmd.exe /d /c ping 127.0.0.1 -n 3 >nul & rmdir /s /q "%s"`, dir),
		}
		_ = cmd.Start()
	}

	if silent {
		return
	}
	if dataErr != nil {
		win.Msg(t, "QC Lab حذف شد، ولی بخشی از داده‌ها پاک نشد (احتمالاً پنجرهٔ برنامه باز بود). این پوشه را دستی حذف کنید:\n"+win.LTR(dataDir()), win.MB_ICONWARNING)
		return
	}
	win.Msg(t, "QC Lab حذف شد.", win.MB_ICONINFORMATION)
}

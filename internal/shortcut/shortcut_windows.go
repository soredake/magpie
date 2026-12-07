package shortcut

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/yetone/magpie/internal/appdir"
)

// appPath is where Win+R and `start magpie` look magpie.exe up: the user's
// own, no administrator needed. A var so the test writes a key of its own.
var appPath = `Software\Microsoft\Windows\CurrentVersion\App Paths\magpie.exe`

func registerAppPath(exe string) {
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, appPath, registry.SET_VALUE); err == nil {
		_ = k.SetStringValue("", exe)
		_ = k.SetStringValue("Path", filepath.Dir(exe))
		k.Close()
	}
	registerUninstall(exe)
}

// uninstallKey is magpie's entry in Settings › Apps › Installed apps (and
// Control Panel's Programs and Features), the user's own. With none,
// Windows' own way to remove a program didn't list magpie, so it was
// deleted by hand, which runs no code: Codex kept openai_base_url on a
// gateway that was gone (Jevik_AI on X). Its Uninstall runs magpie's own
// (UninstallCommand), which puts every agent back first. A var so the
// test writes a key of its own.
var uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\magpie`

// registerUninstall writes the entry for exe, at every start, so it
// follows an exe that was moved.
func registerUninstall(exe string) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	for name, v := range map[string]string{
		"DisplayName":     Name,
		"DisplayIcon":     exe + ",0",
		"Publisher":       Name,
		"InstallLocation": filepath.Dir(exe),
		"UninstallString": UninstallCommand(exe),
		"URLInfoAbout":    "https://usemagpie.ai",
	} {
		_ = k.SetStringValue(name, v)
	}
	// Uninstall is the one button: there is nothing to modify or repair
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
}

// unregisterUninstall takes the entry out while it is exe's, or its exe
// is gone; another magpie's stays.
func unregisterUninstall(exe string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return nil // none
	}
	v, _, err := k.GetStringValue("DisplayIcon")
	k.Close()
	v = strings.TrimSuffix(v, ",0")
	if err == nil && v != "" && !strings.EqualFold(filepath.Clean(v), filepath.Clean(exe)) {
		if _, err := os.Stat(v); err == nil {
			return nil // another magpie's
		}
	}
	return registry.DeleteKey(registry.CURRENT_USER, uninstallKey)
}

// installerKey is where an installer of magpie records itself, in the
// `Installer` value: `winget` for winget's install (the INSTALLER=winget
// switch its manifest passes, as oh-my-posh's MSI takes it) and `manual`
// for the setup.exe run by hand. A magpie installed by itself has none. A
// var so the test writes a key of its own.
var installerKey = `Software\magpie`

// installerValue is the value in installerKey the installer's name is in.
const installerValue = "Installer"

// setupUninstallKey is the Installed apps entry the installer of magpie's
// own writes, named by its AppId: the row magpie leaves to it, and what
// says which copy is the installer's. A var so the test writes a key of
// its own.
var setupUninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{7D3C1B42-58A9-4C1E-9C6D-1F0B6A2E4C77}_is1`

// installerOf is the installer that installed exe, "" when magpie
// installed itself: the Installer value is one per user, so exe is held to
// the entry the installer wrote for its own copy, and a portable magpie or
// a second copy beside an installed one reads as magpie's own.
func installerOf(exe string) string {
	name := installerName()
	if name == "" {
		return ""
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, setupUninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return "" // nothing of the installer's to leave alone
	}
	defer k.Close()
	same := func(v, want string) bool {
		v = strings.TrimSuffix(v, ",0") // DisplayIcon may carry an icon index
		return v != "" && strings.EqualFold(filepath.Clean(v), filepath.Clean(want))
	}
	if icon, _, _ := k.GetStringValue("DisplayIcon"); same(icon, exe) {
		return name
	}
	if dir, _, _ := k.GetStringValue("InstallLocation"); same(dir, filepath.Dir(exe)) {
		return name
	}
	return ""
}

// installerInstalled reports whether an installer of magpie's own put exe
// here, and so put its Start menu shortcut, App Paths and Installed apps
// entry there itself: magpie then leaves those to it rather than adding a
// second row of its own beside them.
func installerInstalled(exe string) bool { return installerOf(exe) != "" }

// installerName is the Installer value, "" when no installer recorded one.
func installerName() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, installerKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(installerValue)
	if err != nil {
		return ""
	}
	return v
}

// dropOwnUninstall takes out the Installed apps entry magpie wrote for
// itself, while it names exe: the installer of magpie's own has one of its
// own, and this one beside it would list magpie twice. The App Paths entry
// the installer wrote stays.
func dropOwnUninstall(exe string) {
	_ = unregisterUninstall(exe)
}

func registeredAppPath() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, appPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

func startMenuLink() (string, error) {
	dir, err := programs()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, Name+".lnk"), nil
}

func writeShortcut(lnk, exe string) (bool, error) { return write(lnk, exe) }

// programs is the user's Start menu Programs folder.
func programs() (string, error) {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Programs, windows.KF_FLAG_CREATE); err == nil && p != "" {
		return p, nil
	}
	a := appdir.Getenv("APPDATA")
	if a == "" {
		return "", errors.New("no Start menu folder")
	}
	p := filepath.Join(a, `Microsoft\Windows\Start Menu\Programs`)
	return p, os.MkdirAll(p, 0o755)
}

// write has the shortcut at lnk open exe, in exe's folder, with its icon,
// and reports whether it had to: one already opening exe is left as it is.
// It is Windows' own shell link, made by the shell's WScript.Shell.
func write(lnk, exe string) (bool, error) {
	// COM is set up per thread; this one keeps the goroutine
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oe *ole.OleError
		switch {
		case !errors.As(err, &oe):
			return false, err
		case oe.Code() == 1: // S_FALSE: set up already, still ours to undo
			defer ole.CoUninitialize()
		case oe.Code() != 0x80010106: // RPC_E_CHANGED_MODE: set up otherwise, usable
			return false, err
		}
	} else {
		defer ole.CoUninitialize()
	}
	unk, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return false, err
	}
	defer unk.Release()
	shell, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return false, err
	}
	defer shell.Release()
	// the shortcut at lnk, read in when there is one
	v, err := oleutil.CallMethod(shell, "CreateShortcut", lnk)
	if err != nil {
		return false, err
	}
	sc := v.ToIDispatch()
	defer sc.Release()
	prop := func(name string) string {
		p, err := oleutil.GetProperty(sc, name)
		if err != nil {
			return ""
		}
		defer p.Clear()
		return p.ToString()
	}
	if !Stale(prop("TargetPath"), prop("WorkingDirectory"), exe) {
		return false, nil
	}
	for name, val := range map[string]any{
		"TargetPath":       exe,
		"WorkingDirectory": filepath.Dir(exe),
		"IconLocation":     exe + ",0",
		"Description":      Name,
	} {
		if _, err := oleutil.PutProperty(sc, name, val); err != nil {
			return false, err
		}
	}
	if _, err := oleutil.CallMethod(sc, "Save"); err != nil {
		return false, err
	}
	return true, nil
}

// unregisterAppPath takes magpie's App Paths entry out while it opens exe,
// or an exe that is gone, and its Installed apps entry the same way.
func unregisterAppPath(exe string) error {
	uerr := unregisterUninstall(exe)
	k, err := registry.OpenKey(registry.CURRENT_USER, appPath, registry.QUERY_VALUE)
	if err != nil {
		return uerr // none
	}
	v, _, err := k.GetStringValue("")
	k.Close()
	if err == nil && v != "" && !strings.EqualFold(filepath.Clean(v), filepath.Clean(exe)) {
		if _, err := os.Stat(v); err == nil {
			return uerr // another magpie's
		}
	}
	return errors.Join(uerr, registry.DeleteKey(registry.CURRENT_USER, appPath))
}

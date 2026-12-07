package uninstall

import (
	"strings"
	"testing"
)

// A copy the installer of magpie's own installed is uninstalled by it: a run
// of magpie's own would take the Start menu shortcut, App Paths and the
// Installer value out, and leave the installer's Installed apps row and its
// files: a magpie listed with nothing to start it and no uninstaller in
// reach, and the next install there reads as magpie's own. Nothing is
// changed, and the report says where to go. The installer's uninstaller
// passes --from-installer, and then it does all as before.
func TestInstallerManagedIsLeftToTheInstaller(t *testing.T) {
	wasExe, wasOf, wasShortcut := executable, installerOf, removeShortcut
	wasService, wasAuto, wasScheme, wasPII, wasInstall := removeService, autostartOff, removeScheme, endPII, forgetInstall
	wasFrom := FromInstaller
	t.Cleanup(func() {
		executable, installerOf, removeShortcut, removeService = wasExe, wasOf, wasShortcut, wasService
		autostartOff, removeScheme, endPII, forgetInstall = wasAuto, wasScheme, wasPII, wasInstall
		FromInstaller = wasFrom
	})
	exe := `C:\Users\u\AppData\Local\Programs\magpie\magpie.exe`
	executable = func() (string, error) { return exe, nil }
	installerOf = func(string) string { return "winget" }
	noop := func() error { return nil }
	byExe := func(string) error { return nil }
	removeService, autostartOff, removeScheme, endPII, forgetInstall = noop, noop, byExe, noop, noop
	var removed []string
	removeShortcut = func(p string) error { removed = append(removed, p); return nil }

	FromInstaller = false
	r := &Report{}
	System(r)
	if r.Blocked == "" || len(removed) != 0 || len(r.System) != 0 {
		t.Fatalf("blocked %q, removed %v, system %v", r.Blocked, removed, r.System)
	}
	if !r.Failed() {
		t.Fatal("a refused uninstall reads as done")
	}
	if !strings.Contains(r.Blocked, `unins000.exe`) || !strings.Contains(r.Blocked, "Nothing was changed") {
		t.Fatalf("blocked says %q", r.Blocked)
	}
	if says := r.Says(); len(says) != 1 || !strings.HasPrefix(says[0], "! ") {
		t.Fatalf("says %v", says)
	}

	// the installer's own uninstaller: its files and row are gone already,
	// and what is left here goes as it always did
	FromInstaller = true
	r = &Report{}
	System(r)
	if r.Blocked != "" || len(removed) != 1 || removed[0] != exe || len(r.System) == 0 || r.Failed() {
		t.Fatalf("from the installer: blocked %q, removed %v, system %v", r.Blocked, removed, r.System)
	}
}

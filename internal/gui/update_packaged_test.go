package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/update"
)

// The AUR's magpie-bin installs /usr/bin/magpie, and with pkexec there
// magpie put its own download over the package's file on a restart, so
// pacman's database named one version and the disk had another, and the
// next yay upgrade wrote over it again (shuhai on Discord). A binary a
// package manager installed now says a version is out and the command
// that updates it, and never downloads or replaces anything, even where
// it may write or ask for the password.
func TestUpdatePackagedLeavesItToTheManager(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/asset" {
			t.Errorf("a packaged binary downloaded the release")
		}
		json.NewEncoder(w).Encode(update.Release{Version: "0.1.11", URL: "https://github.com/yetone/magpie-releases/releases/tag/v0.1.11", Assets: map[string]update.Asset{
			update.BinaryAsset(): {URL: "http://" + r.Host + "/asset"},
		}})
	}))
	defer srv.Close()
	t.Setenv("MAGPIE_UPDATE_FEED", srv.URL)
	old := Version
	Version = "0.1.10"
	defer func() { Version = old }()
	wasE, wasP, wasI := canElevate, packagedBy, installerOf
	defer func() { canElevate, packagedBy, installerOf = wasE, wasP, wasI }()
	canElevate = func() bool { return true }
	installerOf = func(string) string { return "" }

	dir := t.TempDir() // writable: ownership alone decides
	exe := filepath.Join(dir, "magpie")
	if err := os.WriteFile(exe, []byte("magpie"), 0o755); err != nil {
		t.Fatal(err)
	}
	packagedBy = func(string) *update.Packaged { return &update.Packaged{Manager: "pacman", Package: "magpie-bin"} }
	u := &updater{}
	u.placeExe(exe)
	if u.exe != "" {
		t.Fatalf("a packaged binary is to be replaced: %q", u.exe)
	}
	u.check()
	j := u.json()
	if j.State != "available" || j.Stuck != "package" || j.Packaged == nil || j.Packaged.Manager != "pacman" || j.Packaged.Package != "magpie-bin" || j.Packaged.Command != "yay -S magpie-bin" || j.Latest != "0.1.11" {
		t.Fatalf("%+v %+v", j, j.Packaged)
	}
	if u.install(true) {
		t.Fatal("install put something in")
	}
	if b, _ := os.ReadFile(exe); string(b) != "magpie" {
		t.Fatalf("the package's file was changed: %q", b)
	}

	// a binary no package owns updates itself as before
	packagedBy = func(string) *update.Packaged { return nil }
	u = &updater{}
	u.placeExe(exe)
	if u.exe != exe || u.stuck != "" {
		t.Fatalf("not packaged: exe %q, stuck %q", u.exe, u.stuck)
	}
}

// magpie installed by its own installer records the installer that did it
// (installer\magpie.iss's INSTALLER): winget's copy is winget's to update,
// as a package's is, and magpie never downloads or replaces it; the
// setup.exe run by hand leaves the update to magpie.
func TestUpdateInstalledByWingetLeavesItToWinget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/asset" {
			t.Errorf("a winget-installed magpie downloaded the release")
		}
		json.NewEncoder(w).Encode(update.Release{Version: "0.1.11", URL: "https://github.com/yetone/magpie-releases/releases/tag/v0.1.11", Assets: map[string]update.Asset{
			update.BinaryAsset(): {URL: "http://" + r.Host + "/asset"},
		}})
	}))
	defer srv.Close()
	t.Setenv("MAGPIE_UPDATE_FEED", srv.URL)
	old := Version
	Version = "0.1.10"
	defer func() { Version = old }()
	wasE, wasP, wasI := canElevate, packagedBy, installerOf
	defer func() { canElevate, packagedBy, installerOf = wasE, wasP, wasI }()
	canElevate = func() bool { return true } // a writable folder too: the installer decides
	packagedBy = func(string) *update.Packaged { return nil }

	dir := t.TempDir()
	exe := filepath.Join(dir, "magpie.exe")
	if err := os.WriteFile(exe, []byte("magpie"), 0o755); err != nil {
		t.Fatal(err)
	}
	installerOf = func(string) string { return "winget" }
	u := &updater{}
	u.placeExe(exe)
	if u.exe != "" || u.stuck != "package" {
		t.Fatalf("winget's: exe %q, stuck %q", u.exe, u.stuck)
	}
	u.check()
	j := u.json()
	if j.State != "available" || j.Stuck != "package" || j.Packaged == nil || j.Packaged.Manager != "winget" || j.Packaged.Command != "winget upgrade magpie" || j.Latest != "0.1.11" {
		t.Fatalf("%+v %+v", j, j.Packaged)
	}
	if u.install(true) {
		t.Fatal("install put something in")
	}
	if b, _ := os.ReadFile(exe); string(b) != "magpie" {
		t.Fatalf("winget's file was changed: %q", b)
	}

	// the setup.exe run by hand leaves the copy to magpie's own updater
	installerOf = func(string) string { return "manual" }
	u = &updater{}
	u.placeExe(exe)
	if u.exe != exe || u.stuck != "" {
		t.Fatalf("manual: exe %q, stuck %q", u.exe, u.stuck)
	}
}

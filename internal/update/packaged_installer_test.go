package update

import "testing"

// The installer of magpie's own records who installed it (installer\
// magpie.iss's INSTALLER, as oh-my-posh's MSI takes it): winget's copy is
// winget's to update, and the setup.exe run by hand leaves it to magpie.
func TestPackagedByInstaller(t *testing.T) {
	p := PackagedByInstaller("winget")
	if p == nil || p.Manager != "winget" || p.Name() != "winget" || p.Command() != "winget upgrade magpie" {
		t.Fatalf("%+v", p)
	}
	if s := p.Say(); s != "this magpie was installed with winget, which updates it, not magpie: winget upgrade magpie" {
		t.Fatalf("Say = %q", s)
	}
	// any case winget's switches come in
	if PackagedByInstaller("Winget") == nil {
		t.Fatal("Winget not read as winget")
	}
	for _, v := range []string{"", "manual", "chocolatey"} {
		if p := PackagedByInstaller(v); p != nil {
			t.Fatalf("%q: %+v", v, p)
		}
	}
}

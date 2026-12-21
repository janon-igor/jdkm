package layout

import (
	"path/filepath"
	"testing"

	"jdkm/internal/platform"
)

func TestResolveAndForbidden(t *testing.T) {
	p := platform.NewDev(t.TempDir())
	l, err := Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(l.AdminBase) != "java" || filepath.Base(filepath.Dir(l.AdminBase)) != "jdkm" {
		t.Errorf("base de admin errada: %s", l.AdminBase)
	}
	forbidden := []string{
		l.WindowsDir, l.ProgramFiles, l.Profile, l.AdminBase, l.AdminRoot, l.UserBase, l.AppDir,
		filepath.Dir(l.ProgramFiles), // contém pastas protegidas
		string(filepath.Separator),
		"relativo/pasta",
	}
	for _, f := range forbidden {
		if !l.IsForbidden(f) {
			t.Errorf("%s deveria ser proibido", f)
		}
	}
	ok := []string{
		filepath.Join(l.AdminBase, "temurin-21.0.5"),
		filepath.Join(l.WindowsDir+"x", "a"), // nome parecido, mas outra pasta
	}
	for _, f := range ok {
		if l.IsForbidden(f) {
			t.Errorf("%s não deveria ser proibido", f)
		}
	}
}

func TestIsWithin(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "a", "b")
	cases := map[string]bool{
		"a/b":       false,
		"a/b/c":     true,
		"a/b/c/d":   true,
		"a/bc":      false,
		"a/b/../c":  false,
		"a/b/./c":   true,
		"x/a/b/c":   false,
		"a/b/c/../": false,
	}
	for p, want := range cases {
		if got := IsWithin(base, root+string(filepath.Separator)+filepath.FromSlash(p)); got != want {
			t.Errorf("IsWithin(%s, %s) = %v, quer %v", base, p, got, want)
		}
	}
}

func TestRedactUser(t *testing.T) {
	p := platform.NewDev(t.TempDir())
	l, _ := Resolve(p)
	got := l.RedactUser("pasta " + filepath.Join(l.Profile, "x"))
	if got != "pasta "+filepath.Join("%USERPROFILE%", "x") {
		t.Errorf("não escondeu a pasta do usuário: %s", got)
	}
}

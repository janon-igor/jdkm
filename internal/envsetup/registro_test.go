package envsetup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jdkm/internal/layout"
	"jdkm/internal/platform"
	"jdkm/internal/store"
)

func newEnv(t *testing.T) (*Registry, *platform.DevPlatform) {
	p := platform.NewDev(t.TempDir())
	l, err := layout.Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(l.DB, filepath.Join(l.Backup, "changes.log"), store.FoldCase)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Registry{P: p, L: l, S: st}, p
}

func TestConfigureAndRestore(t *testing.T) {
	e, p := newEnv(t)
	p.SetEnvForTest(platform.User, "JAVA_HOME", platform.EnvValue{Value: `C:\Program Files\Java\jdk-21`})
	p.SetEnvForTest(platform.User, "Path", platform.EnvValue{Value: `C:\tools;C:\outra`})

	owner, _, _ := e.JavaHome()
	if owner != OwnerOther {
		t.Fatal("deveria ver JAVA_HOME de outro")
	}
	if _, err := e.Configure(); err != nil {
		t.Fatal(err)
	}
	if ok, _ := e.IsConfigured(); !ok {
		t.Fatal("deveria estar configurado")
	}
	up, _ := p.GetEnv(platform.User, "Path")
	if !strings.HasPrefix(up.Value, PathEntry()+";") || !up.Expand {
		t.Errorf("PATH errado: %+v", up)
	}
	// Configurar de novo não duplica nada.
	if _, err := e.Configure(); err != nil {
		t.Fatal(err)
	}
	up2, _ := p.GetEnv(platform.User, "Path")
	if up2.Value != up.Value {
		t.Errorf("PATH mudou na segunda vez: %s", up2.Value)
	}
	changes, _ := e.S.Changes("")
	if len(changes) != 2 {
		t.Errorf("esperava 2 mudanças registradas, veio %d", len(changes))
	}

	// O usuário acrescenta algo no PATH depois; o uninstall não desfaz isso.
	p.SetEnvForTest(platform.User, "Path", platform.EnvValue{Value: up.Value + `;C:\nova`, Expand: true})

	bk, _ := e.LoadBackup()
	if bk == nil || bk.UserJavaHome.Value != `C:\Program Files\Java\jdk-21` {
		t.Fatalf("backup errado: %+v", bk)
	}
	if ch, err := e.RestoreJavaHome(bk); err != nil || !ch {
		t.Fatalf("restaurar JAVA_HOME: %v %v", ch, err)
	}
	if ch, err := e.RemovePathEntry(bk); err != nil || !ch {
		t.Fatalf("limpar PATH: %v %v", ch, err)
	}
	jh, _ := p.GetEnv(platform.User, "JAVA_HOME")
	if jh.Value != `C:\Program Files\Java\jdk-21` {
		t.Errorf("JAVA_HOME não voltou: %s", jh.Value)
	}
	up3, _ := p.GetEnv(platform.User, "Path")
	if up3.Value != `C:\tools;C:\outra;C:\nova` {
		t.Errorf("PATH final errado: %s", up3.Value)
	}
}

func TestRestoreSkipsWhenUserChanged(t *testing.T) {
	e, p := newEnv(t)
	if _, err := e.Configure(); err != nil {
		t.Fatal(err)
	}
	p.SetEnvForTest(platform.User, "JAVA_HOME", platform.EnvValue{Value: `D:\minha-jdk`})
	bk, _ := e.LoadBackup()
	ch, err := e.RestoreJavaHome(bk)
	if err != nil || ch {
		t.Fatal("não deveria mexer no JAVA_HOME que o usuário mudou")
	}
	jh, _ := p.GetEnv(platform.User, "JAVA_HOME")
	if jh.Value != `D:\minha-jdk` {
		t.Error("mexeu no JAVA_HOME do usuário")
	}
}

func TestRestoreDeletesWhenNoneBefore(t *testing.T) {
	e, p := newEnv(t)
	if _, err := e.Configure(); err != nil {
		t.Fatal(err)
	}
	bk, _ := e.LoadBackup()
	e.RestoreJavaHome(bk)
	e.RemovePathEntry(bk)
	if v, _ := p.GetEnv(platform.User, "JAVA_HOME"); v.Exists {
		t.Error("JAVA_HOME deveria sumir, não existia antes")
	}
	if v, _ := p.GetEnv(platform.User, "Path"); v.Exists {
		t.Error("Path do usuário deveria sumir, não existia antes")
	}
}

func TestPathConflicts(t *testing.T) {
	e, p := newEnv(t)
	oracle := filepath.Join(e.L.ProgramFiles, "Common Files", "Oracle", "Java", "javapath")
	os.MkdirAll(oracle, 0o755)
	os.WriteFile(filepath.Join(oracle, "java.exe"), []byte("x"), 0o644)
	p.SetEnvForTest(platform.System, "Path", platform.EnvValue{Value: `C:\Windows;` + oracle})
	if _, err := e.Configure(); err != nil {
		t.Fatal(err)
	}
	conf, err := e.PathConflicts()
	if err != nil || len(conf) != 1 || conf[0] != oracle {
		t.Errorf("esperava conflito com %s, veio %v %v", oracle, conf, err)
	}
}

func TestExpandPercent(t *testing.T) {
	look := func(n string) (string, bool) {
		m := map[string]string{"JAVA_HOME": `C:\j`, "SystemRoot": `C:\Windows`}
		v, ok := m[n]
		return v, ok
	}
	cases := map[string]string{
		`%JAVA_HOME%\bin`:     `C:\j\bin`,
		`%SystemRoot%\system`: `C:\Windows\system`,
		`%NADA%\x`:            `%NADA%\x`,
		`100%`:                `100%`,
		`a%%b`:                `a%%b`,
	}
	for in, want := range cases {
		if got := ExpandPercent(in, look); got != want {
			t.Errorf("%s: %s, quer %s", in, got, want)
		}
	}
	if got := SplitPath(" a ; ;b;"); len(got) != 2 {
		t.Errorf("SplitPath: %v", got)
	}
}

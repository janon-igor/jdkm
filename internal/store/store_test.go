package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStore(t *testing.T) {
	dir := t.TempDir()
	logf := filepath.Join(dir, "backup", "changes.log")
	s, err := Open(filepath.Join(dir, "jdkm.db"), logf, FoldCase)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	id, err := s.AddJDK(&JDK{Vendor: "Temurin", Version: "21.0.5", FullVersion: "21.0.5+11", Major: 21, Arch: "x64",
		Path: filepath.Join(dir, "temurin-21.0.5"), Source: "installed", IsLTS: true})
	if err != nil || id == 0 {
		t.Fatal(err)
	}
	s.AddJDK(&JDK{Vendor: "Oracle", Version: "17.0.1", Major: 17, Arch: "x64", Path: filepath.Join(dir, "jdk17"), Source: "imported"})
	inst, _ := s.ListJDKs(false)
	all, _ := s.ListJDKs(true)
	if len(inst) != 1 || len(all) != 2 || !inst[0].IsLTS {
		t.Errorf("listas erradas: %d %d", len(inst), len(all))
	}
	if err := s.SetSetting("a", "1"); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := s.Setting("a"); !ok || v != "1" {
		t.Error("setting")
	}
	if err := s.RecordChange(Change{Kind: ChangeJDKInstalled, Target: filepath.Join(dir, "temurin-21.0.5")}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.HasChange(ChangeJDKInstalled, strings.ToUpper(filepath.Join(dir, "temurin-21.0.5"))); !ok {
		t.Error("HasChange deveria ignorar maiúsculas, como o Windows")
	}
	cs, _ := s.Changes("")
	s.MarkUndone(cs[0].ID)
	if cs, _ := s.Changes(""); len(cs) != 0 {
		t.Error("mudança desfeita ainda aparece")
	}
	if b, err := os.ReadFile(logf); err != nil || !strings.Contains(string(b), ChangeJDKInstalled) {
		t.Error("cópia em texto do registro de mudanças não foi gravada")
	}
}

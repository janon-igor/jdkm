package jdkinfo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in   string
		want string
		full string
	}{
		{"21.0.5", "21.0.5", "21.0.5"},
		{"21.0.5+11", "21.0.5", "21.0.5+11"},
		{"21.0.5+11-LTS", "21.0.5", "21.0.5+11"},
		{"25", "25.0.0", "25.0.0"},
		{"17.0.13+11", "17.0.13", "17.0.13+11"},
		{"1.8.0_432", "8u432", "8u432"},
		{"1.8.0_432-b06", "8u432", "8u432+6"},
		{"8u432", "8u432", "8u432"},
		{"8u432-b06", "8u432", "8u432+6"},
		{"21.0.4.1+1", "21.0.4.1", "21.0.4.1+1"},
	}
	for _, c := range cases {
		v, err := ParseVersion(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if v.String() != c.want || v.Full() != c.full {
			t.Errorf("%s: got %s / %s, want %s / %s", c.in, v.String(), v.Full(), c.want, c.full)
		}
	}
	if _, err := ParseVersion("abc"); err == nil {
		t.Error("abc deveria falhar")
	}
}

func TestCompare(t *testing.T) {
	order := []string{"1.8.0_432", "11.0.25", "17.0.13", "21.0.4", "21.0.5+9", "21.0.5+11", "25.0.1"}
	for i := 0; i < len(order)-1; i++ {
		a, _ := ParseVersion(order[i])
		b, _ := ParseVersion(order[i+1])
		if a.Compare(b) >= 0 || b.Compare(a) <= 0 {
			t.Errorf("%s deveria vir antes de %s", order[i], order[i+1])
		}
	}
	a, _ := ParseVersion("21.0.5+9")
	b, _ := ParseVersion("21.0.5+11")
	if !a.SameRelease(b) {
		t.Error("mesma versão com build diferente deveria ser SameRelease")
	}
}

func TestReadRelease(t *testing.T) {
	dir := t.TempDir()
	content := "IMPLEMENTOR=\"Eclipse Adoptium\"\nIMPLEMENTOR_VERSION=\"Temurin-21.0.5+11\"\nJAVA_RUNTIME_VERSION=\"21.0.5+11-LTS\"\nJAVA_VERSION=\"21.0.5\"\nOS_ARCH=\"x86_64\"\n"
	if err := os.WriteFile(filepath.Join(dir, "release"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := ReadRelease(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Vendor() != "Temurin" || r.Arch() != "x64" || r.Version.Full() != "21.0.5+11" {
		t.Errorf("leitura errada: %s %s %s", r.Vendor(), r.Arch(), r.Version.Full())
	}
	if _, err := ReadRelease(t.TempDir()); err == nil {
		t.Error("pasta sem release deveria falhar")
	}
}

func TestVendorName(t *testing.T) {
	m := map[string]string{
		"Eclipse Adoptium": "Temurin", "Amazon.com Inc.": "Corretto", "Azul Systems, Inc.": "Zulu",
		"BellSoft": "Liberica", "Microsoft": "Microsoft", "Oracle Corporation": "Oracle", "": "Desconhecido",
	}
	for in, want := range m {
		if got := VendorName(in); got != want {
			t.Errorf("%q: %s, quer %s", in, got, want)
		}
	}
}

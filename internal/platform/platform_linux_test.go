package platform

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxTraits(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		musl  bool
	}{
		{"ubuntu", map[string]string{"etc/os-release": "ID=ubuntu\nID_LIKE=debian\n"}, false},
		{"fedora", map[string]string{"etc/os-release": "NAME=\"Fedora Linux\"\nID=fedora\n"}, false},
		{"alpine", map[string]string{"etc/os-release": "ID=alpine\n"}, true},
		// O gcompat põe um carregador da glibc no Alpine, mas ele continua musl.
		{"alpine com gcompat", map[string]string{"etc/os-release": "ID=alpine\n", "lib64/ld-linux-x86-64.so.2": ""}, true},
		{"parecido com alpine", map[string]string{"etc/os-release": "ID=postmarketos\nID_LIKE=\"alpine\"\n"}, true},
		{"void musl", map[string]string{"etc/os-release": "ID=void\n", "lib/ld-musl-x86_64.so.1": ""}, true},
		{"debian com o pacote musl", map[string]string{"etc/os-release": "ID=debian\n", "lib/ld-musl-x86_64.so.1": "",
			"lib64/ld-linux-x86-64.so.2": ""}, false},
		{"sem os-release", nil, false},
	}
	for _, c := range cases {
		root := t.TempDir()
		for f, body := range c.files {
			write(t, filepath.Join(root, f), body)
		}
		tr := NewLinux(LinuxOptions{Home: root, SysRoot: root}).Traits()
		wantOS := "linux"
		if c.musl {
			wantOS = "alpine-linux"
		}
		if tr.Musl != c.musl || tr.CatalogOS != wantOS || !tr.Unix || tr.ArchiveExt != ".tar.gz" {
			t.Errorf("%s: %+v", c.name, tr)
		}
	}
}

func TestLinuxDirs(t *testing.T) {
	dir := func(env map[string]string) string {
		d, err := NewLinux(LinuxOptions{Home: "/home/ana", Env: env}).LocalAppDataDir()
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if d := dir(map[string]string{}); d != "/home/ana/.local/share" {
		t.Errorf("padrão: %s", d)
	}
	if d := dir(map[string]string{"XDG_DATA_HOME": "/dados/"}); d != "/dados" {
		t.Errorf("XDG_DATA_HOME: %s", d)
	}
	if d := dir(map[string]string{"XDG_DATA_HOME": "relativo"}); d != "/home/ana/.local/share" {
		t.Errorf("XDG_DATA_HOME relativo deveria ser ignorado: %s", d)
	}
}

func TestAccountShells(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "etc/passwd"),
		"root:x:0:0:root:/root:/bin/ash\nana:x:1000:1000::/home/ana:/usr/bin/zsh\nsvc:x:7:7::/:/sbin/nologin\n")
	get := func(uid int, shell string) []string {
		return NewLinux(LinuxOptions{SysRoot: root, UID: &uid, Env: map[string]string{"SHELL": shell}}).AccountShells()
	}
	if s := get(1000, "/bin/bash"); !reflect.DeepEqual(s, []string{"zsh", "bash"}) {
		t.Errorf("ana: %v", s)
	}
	if s := get(0, ""); !reflect.DeepEqual(s, []string{"ash"}) {
		t.Errorf("root: %v", s)
	}
	if s := get(7, ""); len(s) != 0 {
		t.Errorf("nologin: %v", s)
	}
}

func TestRefuseSudo(t *testing.T) {
	root, ana := 0, 1000
	home := t.TempDir()
	mk := func(uid *int, env map[string]string) []string {
		return NewLinux(LinuxOptions{Home: home, UID: uid, Env: env}).Refuse()
	}
	if why := mk(&ana, map[string]string{}); why != nil {
		t.Errorf("usuário comum: %v", why)
	}
	if why := mk(&root, map[string]string{"SUDO_UID": "1000"}); why == nil || !strings.Contains(why[0], "sem sudo") {
		t.Errorf("sudo: %v", why)
	}
	if why := mk(&root, map[string]string{"DOAS_USER": "ana"}); why == nil || !strings.Contains(why[0], "sem doas") {
		t.Errorf("doas: %v", why)
	}
	if os.Geteuid() == 0 { // a pasta temporária é do root
		if why := mk(&root, map[string]string{}); why != nil {
			t.Errorf("root direto: %v", why)
		}
		if err := os.Chown(home, 1000, 1000); err == nil {
			if why := mk(&root, map[string]string{}); why == nil {
				t.Error("root na pasta de outra conta deveria ser recusado")
			}
		}
	}
}

func TestIsLocalMount(t *testing.T) {
	info := strings.Split(`21 1 8:1 / / rw - ext4 /dev/sda1 rw
22 21 0:40 / /home rw shared:1 - nfs4 srv:/home rw
23 21 0:41 / /mnt/c rw - 9p C: rw
24 21 0:42 / /media/pasta\040com\040espaço rw - fuse.sshfs x rw
25 21 8:2 / /home/local rw - btrfs /dev/sdb rw`, "\n")
	cases := map[string]bool{
		"/opt/x": true, "/home/ana": false, "/homes/ana": true, "/mnt/c/jdks": false,
		"/media/pasta com espaço/jdk": false, "/home/local/ana": true,
	}
	for path, want := range cases {
		if got := isLocalMount(info, path); got != want {
			t.Errorf("%s: %v, quer %v", path, got, want)
		}
	}
	if !isLocalMount([]string{"1 0 0:1 / / rw - 9p none rw"}, "/root") {
		t.Error("raiz 9p de contêiner deveria contar como local")
	}
	if ok, err := NewLinux(LinuxOptions{}).IsLocalFixedDrive(filepath.Join(t.TempDir(), "não", "existe")); err != nil || !ok {
		t.Errorf("a pasta temporária deveria ser local: %v %v", ok, err)
	}
}

func TestReplaceFile(t *testing.T) {
	p := NewLinux(LinuxOptions{})
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	if err := p.ReplaceFile(a, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(a); fi.Mode().Perm() != 0o600 {
		t.Errorf("modo: %v", fi.Mode())
	}
	b := filepath.Join(dir, "b")
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}
	if err := p.ReplaceFile(a, []byte("2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(b); string(got) != "2" {
		t.Error("o hard link se separou")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("sobrou arquivo temporário: %v", entries)
	}
	os.Chmod(a, 0o444)
	if p.CanWrite(a) {
		t.Error("arquivo só de leitura deveria ser respeitado")
	}
	if !p.CanWrite(filepath.Join(dir, "nova", "pasta", "x")) {
		t.Error("dá para criar um arquivo novo aqui")
	}
	if p.CanWrite(dir) {
		t.Error("uma pasta não é um arquivo gravável")
	}
}

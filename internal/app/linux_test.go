//go:build linux

package app

// O fluxo completo no Linux, com uma conta simulada numa pasta temporária e
// uma "JDK" cujo java é um script que mostra a versão.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jdkm/internal/layout"
	"jdkm/internal/netx"
	"jdkm/internal/platform"
)

func fakeTarGz(f fakeJDK, libc, java string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := tar.NewWriter(gz)
	top := fmt.Sprintf("jdk-%s+%d/", f.ver(), f.build)
	add := func(name, body string, mode int64) {
		w.WriteHeader(&tar.Header{Name: top + name, Typeflag: tar.TypeReg, Mode: mode, Size: int64(len(body))})
		w.Write([]byte(body))
	}
	add("release", fmt.Sprintf("IMPLEMENTOR=\"Eclipse Adoptium\"\nJAVA_RUNTIME_VERSION=\"%s+%d\"\nJAVA_VERSION=\"%s\"\nLIBC=\"%s\"\nOS_ARCH=\"x86_64\"\nOS_NAME=\"Linux\"\n",
		f.ver(), f.build, f.ver(), libc), 0o644)
	if java == "" {
		java = fmt.Sprintf("#!/bin/sh\necho 'openjdk version \"%s\" 2024-10-15' >&2\n", f.ver())
	}
	add("bin/java", java, 0o755)
	add("legal/java.base/LICENSE", "licença", 0o644)
	w.WriteHeader(&tar.Header{Name: top + "legal/java.sql/LICENSE", Typeflag: tar.TypeSymlink, Linkname: "../java.base/LICENSE"})
	w.Close()
	gz.Close()
	return buf.Bytes()
}

type linuxEnv struct {
	t    *testing.T
	opt  platform.LinuxOptions
	srv  *fakeServer
	http *http.Client
}

func newLinuxEnv(t *testing.T, jdks ...fakeJDK) *linuxEnv {
	e := &linuxEnv{t: t, srv: newFakeServer(t, jdks...)}
	e.srv.system = "linux"
	for _, j := range jdks {
		e.srv.zips[j.major] = fakeTarGz(j, "gnu", "")
	}
	e.opt = platform.LinuxOptions{Home: filepath.Join(t.TempDir(), "ana"), SysRoot: t.TempDir(),
		Env: map[string]string{"SHELL": "/bin/bash", "PATH": "/usr/bin:/bin"}, Parent: "bash"}
	e.write(".bashrc", "alias ll='ls -l'\n")
	e.write(".profile", "# login\n")
	return e
}

func (e *linuxEnv) write(name, body string) {
	path := filepath.Join(e.opt.Home, name)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *linuxEnv) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(e.opt.Home, name))
	return string(b)
}

func (e *linuxEnv) layout() *layout.Layout {
	l, err := layout.Resolve(platform.NewLinux(e.opt))
	if err != nil {
		e.t.Fatal(err)
	}
	return l
}

func (e *linuxEnv) run(want int, stdin string, args ...string) string {
	return e.runCtx(context.Background(), want, stdin, args...)
}

func (e *linuxEnv) runCtx(ctx context.Context, want int, stdin string, args ...string) string {
	e.t.Helper()
	u, _ := url.Parse(e.srv.URL)
	pol := netx.Policy{AllowedHosts: []string{u.Hostname()}, AllowHTTP: true}
	client := e.http
	if client == nil {
		client = netx.Client(pol, nil)
	}
	var out bytes.Buffer
	opt := Options{Platform: platform.NewLinux(e.opt), Out: &out, In: strings.NewReader(stdin),
		CatalogURL: e.srv.URL + "/v3", HTTP: client, Policy: pol, Arch: "x64", Exe: "/usr/local/bin/jdkm"}
	code := Run(ctx, opt, args)
	if os.Getenv("JDKM_SHOW_OUTPUT") != "" {
		e.t.Logf("\n$ jdkm %s   (entrada: %q, código %d)\n%s", strings.Join(args, " "), stdin, code, out.String())
	}
	if code != want {
		e.t.Fatalf("jdkm %s: código %d, esperava %d\n%s", strings.Join(args, " "), code, want, out.String())
	}
	return out.String()
}

func (e *linuxEnv) contains(out string, wants ...string) {
	e.t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			e.t.Errorf("faltou %q na saída:\n%s", w, out)
		}
	}
	for _, w := range []string{"CMD", "junction", ".exe", "Windows", `\`, "administrador"} {
		if strings.Contains(out, w) {
			e.t.Errorf("texto do Windows (%q) numa tela do Linux:\n%s", w, out)
		}
	}
}

func TestLinuxFullFlow(t *testing.T) {
	e := newLinuxEnv(t, jdk25, jdk24, jdk21)
	l := e.layout()
	bashrc, profile := e.read(".bashrc"), e.read(".profile")
	dest21 := filepath.Join(l.UserBase, "temurin-21.0.5")

	e.contains(e.run(ExitOK, "", "list"), "Nenhuma JDK instalada")
	for _, c := range []string{"list", "update", "download", "uninstall", "--version"} {
		if out := e.run(ExitOK, "", c, "--help"); strings.Contains(out, "CMD") || strings.Contains(out, `D:\`) {
			t.Errorf("ajuda do Windows no Linux:\n%s", out)
		}
	}

	out := e.run(ExitOK, "\ns\n", "download", "3")
	e.contains(out, "(Eclipse Temurin, Linux x64)", "Instalar em ["+dest21+"]", "~/.bashrc", "~/.profile",
		"Posso mudar?", "instalada e definida como JDK padrão", "Abra outro terminal",
		`. "$HOME/.local/share/jdkm/env.sh"`)
	if got, _ := os.Readlink(l.Current); got != dest21 {
		t.Errorf("current aponta para %q", got)
	}
	if b, err := os.ReadFile(filepath.Join(dest21, "legal/java.sql/LICENSE")); err != nil || string(b) != "licença" {
		t.Errorf("atalho da JDK: %v", err)
	}
	if entries, _ := os.ReadDir(l.Cache); len(entries) != 0 {
		t.Errorf("sobrou no cache: %v", entries)
	}

	out = e.run(ExitOK, "", "download", "1", "--dir", filepath.Join(l.UserBase, "temurin-25.0.1"))
	e.contains(out, "Temurin 25.0.1 instalada.", "jdkm update 2")

	// Um terminal que já carregou o env.sh não recebe o aviso de reabrir.
	e.opt.Env["JDKM_HOME"], e.opt.Env["JAVA_HOME"] = l.AppDir, l.Current
	e.opt.Env["PATH"] = filepath.Join(l.Current, "bin") + ":/usr/bin"
	out = e.run(ExitOK, "", "list")
	e.contains(out, "JDK padrão: Temurin 21.0.5 (x64)", ">  1  Temurin     21.0.5    .../temurin-21.0.5   (padrão)")
	out = e.run(ExitOK, "", "update", "2")
	e.contains(out, "JDK padrão agora: Temurin 25.0.1 (x64)", `java -version confirma: openjdk version "25.0.1"`)
	if strings.Contains(out, "terminal") {
		t.Errorf("aviso desnecessário:\n%s", out)
	}

	out = e.run(ExitOK, "", "uninstall", "--dry-run")
	e.contains(out, "~/.bashrc -> tirar só o bloco do jdkm", "nada foi mudado")
	out = e.run(ExitOK, "s\n", "uninstall")
	e.contains(out, "Limpando os arquivos do terminal", "jdkm desinstalado")
	if e.read(".bashrc") != bashrc || e.read(".profile") != profile {
		t.Error("os arquivos do terminal não voltaram ao que eram")
	}
	if _, err := os.Lstat(l.AppDir); err == nil {
		t.Errorf("a pasta do app ficou:\n%s", out)
	}
	// O mesmo terminal, com as variáveis que sobraram, não confunde o jdkm.
	e.contains(e.run(ExitOK, "", "list"), "Nenhuma JDK padrão definida", "Nenhuma JDK instalada")
}

func TestLinuxDecline(t *testing.T) {
	e := newLinuxEnv(t, jdk21)
	bashrc := e.read(".bashrc")
	out := e.run(ExitOK, "\nn\n", "download", "1")
	e.contains(out, "ficaram como estavam", "cole você mesmo", "# início do jdkm", "jdkm update 1")
	if e.read(".bashrc") != bashrc {
		t.Error("mudou o .bashrc depois do não")
	}
	e.run(ExitCancelled, "n\n", "update", "1")
	// O usuário cola as linhas nos dois arquivos: não pergunta mais.
	line := ". ~/.local/share/jdkm/env.sh\n"
	e.write(".bashrc", bashrc+line)
	e.write(".profile", line)
	out = e.run(ExitOK, "", "update", "1")
	e.contains(out, "JDK padrão agora: Temurin 21.0.5")
	if _, err := os.Stat(filepath.Join(e.layout().AppDir, "env.sh")); err != nil {
		t.Error("o env.sh não foi criado")
	}
	e.contains(e.run(ExitOK, "", "uninstall", "--dry-run"), "Apague você mesmo a linha do jdkm em ~/.bashrc")
}

func TestLinuxOtherJavaHome(t *testing.T) {
	e := newLinuxEnv(t, jdk21)
	e.opt.Env["JAVA_HOME"] = "/usr/lib/jvm/java-17"
	e.contains(e.run(ExitOK, "", "list"), "definida fora do jdkm (JAVA_HOME = /usr/lib/jvm/java-17)")
	e.contains(e.run(ExitOK, "\ns\n", "download", "1"), "já aponta para outra JDK", "/usr/lib/jvm/java-17")
	e.opt.Env["JDKM_HOME"] = e.layout().AppDir
	e.contains(e.run(ExitOK, "", "list"), "Neste terminal, o JAVA_HOME não é o do jdkm")
}

func TestLinuxAlpine(t *testing.T) {
	e := newLinuxEnv(t, jdk21)
	os.MkdirAll(filepath.Join(e.opt.SysRoot, "etc"), 0o755)
	os.WriteFile(filepath.Join(e.opt.SysRoot, "etc", "os-release"), []byte("ID=alpine\n"), 0o644)
	e.srv.system = "alpine-linux"

	// Servidor com a JDK errada: recusa e não deixa sobra.
	out := e.run(ExitError, "\n", "download", "1")
	e.contains(out, "Alpine Linux x64", "não roda no Alpine")
	if entries, _ := os.ReadDir(e.layout().UserBase); len(entries) != 0 {
		t.Errorf("sobrou: %v", entries)
	}
	e.srv.zips[21] = fakeTarGz(jdk21, "musl", "")
	e.contains(e.run(ExitOK, "\ns\n", "download", "1"), "definida como JDK padrão")
}

func TestLinuxJavaThatDoesNotRun(t *testing.T) {
	e := newLinuxEnv(t, jdk21, jdk25)
	e.run(ExitOK, "\ns\n", "download", "2")
	e.srv.zips[25] = fakeTarGz(jdk25, "gnu", "#!/bin/sh\necho 'falta a biblioteca libfoo.so' >&2\nexit 127\n")
	e.contains(e.run(ExitError, "\n", "download", "1"), "não roda neste sistema", "falta a biblioteca libfoo.so")
	e.contains(e.run(ExitError, "", "update", "2"), "Nada mudou", "falta a biblioteca libfoo.so")
	if got, _ := os.Readlink(e.layout().Current); !strings.HasSuffix(got, "temurin-21.0.5") {
		t.Errorf("a JDK padrão mudou: %s", got)
	}
}

func TestLinuxRefusesSudoAndSystemDirs(t *testing.T) {
	e := newLinuxEnv(t, jdk21)
	for _, d := range []string{"/", "/usr", "/usr/lib/jvm/x", "/etc/jdk", "/opt", "/home", e.opt.Home, filepath.Join(e.opt.Home, ".local")} {
		if out := e.run(ExitUsage, "", "download", "1", "--dir", d); !strings.Contains(out, "protegida") {
			t.Errorf("%s deveria ser recusada:\n%s", d, out)
		}
	}
	root := 0
	e = newLinuxEnv(t, jdk21)
	e.opt.UID = &root
	e.opt.Env["SUDO_UID"] = "1000"
	for _, c := range []string{"list", "update", "download", "uninstall"} {
		if out := e.run(ExitError, "", c); !strings.Contains(out, "Rode o jdkm sem sudo") {
			t.Errorf("sudo jdkm %s:\n%s", c, out)
		}
	}
	e.run(ExitOK, "", "--help")
	e.run(ExitOK, "", "--version")
	if _, err := os.Lstat(filepath.Join(e.opt.Home, ".local")); err == nil {
		t.Error("com sudo, o jdkm criou arquivos na pasta do usuário")
	}
	// O auxiliar de administrador só existe no Windows.
	delete(e.opt.Env, "SUDO_UID")
	e.opt.UID = nil
	e.run(ExitUsage, "", adminCommand, "remove", "--path", "/tmp")
}

func TestLinuxTildeAndOutsideDir(t *testing.T) {
	e := newLinuxEnv(t, jdk21)
	out := e.run(ExitOK, "~/jdks/21\ns\n", "download", "1")
	e.contains(out, "não vai apagar essa JDK")
	if _, err := os.Stat(filepath.Join(e.opt.Home, "jdks", "21", "bin", "java")); err != nil {
		t.Error(err)
	}
	e.run(ExitOK, "s\n", "uninstall")
	if _, err := os.Stat(filepath.Join(e.opt.Home, "jdks", "21", "bin", "java")); err != nil {
		t.Error("o uninstall apagou uma JDK fora da pasta do jdkm")
	}
}

func TestLinuxCancelAndLeftovers(t *testing.T) {
	e := newLinuxEnv(t, jdk21)
	l := e.layout()
	// Sobras de um download interrompido à força.
	os.MkdirAll(filepath.Join(l.UserBase, "temurin-9.partial", "bin"), 0o755)
	os.MkdirAll(l.Cache, 0o755)
	os.WriteFile(filepath.Join(l.Cache, "x.tar.gz.part"), []byte("x"), 0o644)
	e.run(ExitCancelled, "\n", "download")
	for _, p := range []string{filepath.Join(l.UserBase, "temurin-9.partial"), filepath.Join(l.Cache, "x.tar.gz.part")} {
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s deveria ter sido apagado", p)
		}
	}
	// Terminal fechado (ou Ctrl+C) no meio do download.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/dl/") {
			w.Write(make([]byte, 100))
			w.(http.Flusher).Flush()
			time.AfterFunc(100*time.Millisecond, cancel)
			<-r.Context().Done()
			return
		}
		e.srv.handle(w, r)
	}))
	defer slow.Close()
	e.srv.Server.Close()
	e.srv.Server = slow
	e.contains(e.runCtx(ctx, ExitCancelled, "\n", "download", "1"), "Download cancelado")
	if entries, _ := os.ReadDir(l.Cache); len(entries) != 0 {
		t.Errorf("sobrou no cache: %v", entries)
	}
}

func TestLinuxCertificateHint(t *testing.T) {
	e := newLinuxEnv(t, jdk21)
	srv := httptest.NewTLSServer(http.HandlerFunc(e.srv.handle))
	defer srv.Close()
	e.srv.Server = srv
	e.http = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}}
	e.contains(e.run(ExitNetwork, "", "download", "1"), "ca-certificates", "apk add")
}

func TestLinuxKeepsOwnExecutable(t *testing.T) {
	e := newLinuxEnv(t, jdk21)
	e.run(ExitOK, "\ns\n", "download", "1")
	l := e.layout()
	exe := filepath.Join(l.AppDir, "bin", "jdkm")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("x"), 0o755)
	a := &App{p: platform.NewLinux(e.opt), l: l, opt: Options{Exe: exe}}
	if err := a.removeAppDir(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(exe); err != nil {
		t.Error("o uninstall apagou o próprio jdkm")
	}
}

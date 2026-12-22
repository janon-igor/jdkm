package app

// Teste de ponta a ponta: um servidor falso faz o papel da API da Adoptium,
// e a plataforma de desenvolvimento faz o papel do Windows. O "auxiliar de
// administrador" roda como um processo separado (o próprio binário de
// teste), como no Windows.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jdkm/internal/envsetup"
	"jdkm/internal/installer"
	"jdkm/internal/layout"
	"jdkm/internal/netx"
	"jdkm/internal/platform"
	"jdkm/internal/store"
)

func TestMain(m *testing.M) {
	if os.Getenv("JDKM_TEST_HELPER") == "1" {
		// Processo "elevado": roda o jdkm com os argumentos recebidos, sempre
		// na plataforma simulada (nunca na pasta de programas de verdade).
		p := platform.NewDev(os.Getenv("JDKM_DEV_ROOT"))
		os.Exit(Run(context.Background(), Options{Platform: p}, os.Args[1:]))
	}
	os.Exit(m.Run())
}

type fakeJDK struct {
	major, minor, security, build int
	lts                           bool
}

func (f fakeJDK) ver() string { return fmt.Sprintf("%d.%d.%d", f.major, f.minor, f.security) }

func fakeZip(f fakeJDK) []byte {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	top := fmt.Sprintf("jdk-%s+%d/", f.ver(), f.build)
	add := func(name, body string) {
		fw, _ := w.Create(top + name)
		fw.Write([]byte(body))
	}
	add("release", fmt.Sprintf("IMPLEMENTOR=\"Eclipse Adoptium\"\nJAVA_RUNTIME_VERSION=\"%s+%d\"\nJAVA_VERSION=\"%s\"\nOS_ARCH=\"x86_64\"\n",
		f.ver(), f.build, f.ver()))
	add("bin/java.exe", "não é um java de verdade")
	add("lib/modules", strings.Repeat("m", 2048))
	w.Close()
	return buf.Bytes()
}

type fakeServer struct {
	*httptest.Server
	jdks      []fakeJDK
	zips      map[int][]byte
	badSHAFor int
	// system é o sistema dos arquivos servidos; vazio quer dizer windows.
	system string
}

func newFakeServer(t *testing.T, jdks ...fakeJDK) *fakeServer {
	fs := &fakeServer{jdks: jdks, zips: map[int][]byte{}}
	for _, j := range jdks {
		fs.zips[j.major] = fakeZip(j)
	}
	fs.Server = httptest.NewServer(http.HandlerFunc(fs.handle))
	t.Cleanup(fs.Close)
	return fs
}

func (fs *fakeServer) handle(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/v3/info/available_releases":
		var all, lts []int
		for _, j := range fs.jdks {
			all = append(all, j.major)
			if j.lts {
				lts = append(lts, j.major)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"available_releases": all, "available_lts_releases": lts})
	case strings.HasPrefix(r.URL.Path, "/v3/assets/latest/"):
		var major int
		fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/v3/assets/latest/"), "%d", &major)
		for _, j := range fs.jdks {
			if j.major != major {
				continue
			}
			sum := sha256.Sum256(fs.zips[major])
			sha := hex.EncodeToString(sum[:])
			if fs.badSHAFor == major {
				sha = strings.Repeat("0", 64)
			}
			system, ext := "windows", "zip"
			if fs.system != "" {
				system, ext = fs.system, "tar.gz"
			}
			if got := r.URL.Query().Get("os"); got != system {
				json.NewEncoder(w).Encode([]any{})
				return
			}
			name := fmt.Sprintf("OpenJDK%dU-jdk_x64_%s_hotspot_%s_%d.%s", major, system, j.ver(), j.build, ext)
			asset := map[string]any{
				"binary": map[string]any{
					"architecture": "x64", "image_type": "jdk", "os": system,
					"package": map[string]any{"checksum": sha, "link": fs.URL + "/dl/" + name, "name": name,
						"size": len(fs.zips[major])},
				},
				"release_name": fmt.Sprintf("jdk-%s+%d", j.ver(), j.build),
				"version":      map[string]any{"major": j.major, "minor": j.minor, "security": j.security, "build": j.build},
			}
			json.NewEncoder(w).Encode([]any{asset})
			return
		}
		http.NotFound(w, r)
	case strings.HasPrefix(r.URL.Path, "/dl/"):
		var major int
		fmt.Sscanf(r.URL.Path, "/dl/OpenJDK%dU", &major)
		w.Write(fs.zips[major])
	default:
		http.NotFound(w, r)
	}
}

type env struct {
	t   *testing.T
	p   *platform.DevPlatform
	l   *layout.Layout
	srv *fakeServer
}

func newEnv(t *testing.T, jdks ...fakeJDK) *env {
	root := t.TempDir()
	p := platform.NewDev(root)
	p.ExtraEnv = []string{"JDKM_TEST_HELPER=1"}
	l, err := layout.Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, p: p, l: l, srv: newFakeServer(t, jdks...)}
}

func (e *env) run(stdin string, args ...string) (int, string) {
	u, _ := url.Parse(e.srv.URL)
	pol := netx.Policy{AllowedHosts: []string{u.Hostname()}, AllowHTTP: true}
	var out bytes.Buffer
	exe, _ := os.Executable()
	opt := Options{
		Platform:   e.p,
		Out:        &out,
		In:         strings.NewReader(stdin),
		CatalogURL: e.srv.URL + "/v3",
		HTTP:       netx.Client(pol, nil),
		Policy:     pol,
		Arch:       "x64",
		Exe:        exe,
	}
	code := Run(context.Background(), opt, args)
	return code, out.String()
}

func (e *env) mustRun(wantCode int, stdin string, args ...string) string {
	e.t.Helper()
	code, out := e.run(stdin, args...)
	if os.Getenv("JDKM_SHOW_OUTPUT") != "" {
		e.t.Logf("\nC:\\> jdkm %s   (entrada: %q, código %d)\n%s", strings.Join(args, " "), stdin, code, out)
	}
	if code != wantCode {
		e.t.Fatalf("jdkm %s: código %d, esperava %d\n%s", strings.Join(args, " "), code, wantCode, out)
	}
	return out
}

func (e *env) userEnv(name string) platform.EnvValue {
	v, _ := e.p.GetEnv(platform.User, name)
	return v
}

func (e *env) currentTarget() string {
	t, _ := e.p.ReadJunction(e.l.Current)
	return t
}

var (
	jdk21 = fakeJDK{21, 0, 5, 11, true}
	jdk25 = fakeJDK{25, 0, 1, 8, true}
	jdk24 = fakeJDK{24, 0, 2, 12, false}
)

func TestFullFlow(t *testing.T) {
	e := newEnv(t, jdk25, jdk24, jdk21)

	out := e.mustRun(ExitOK, "", "list")
	if !strings.Contains(out, "Nenhuma JDK instalada") {
		t.Errorf("list vazio errado:\n%s", out)
	}

	// Primeiro download: máquina sem Java. Enter aceita a pasta sugerida.
	out = e.mustRun(ExitOK, "\n", "download", "3")
	dest21 := filepath.Join(e.l.AdminBase, "temurin-21.0.5")
	for _, want := range []string{"Consultando versões disponíveis ... ok", "21.0.5", "LTS",
		"Instalar em [" + dest21 + "]", "checksum SHA-256 ... ok", "Primeira configuração",
		"instalada e definida como JDK padrão", "Abra uma nova janela do CMD"} {
		if !strings.Contains(out, want) {
			t.Errorf("faltou %q na saída:\n%s", want, out)
		}
	}
	if e.p.ElevatedRuns != 1 {
		t.Errorf("esperava 1 pedido de administrador, veio %d", e.p.ElevatedRuns)
	}
	if _, err := installer.ReadMarker(dest21); err != nil {
		t.Errorf("sem marcador: %v", err)
	}
	if !layout.SamePath(e.currentTarget(), dest21) {
		t.Errorf("current aponta para %q", e.currentTarget())
	}
	if jh := e.userEnv("JAVA_HOME"); jh.Value != e.l.Current {
		t.Errorf("JAVA_HOME = %q", jh.Value)
	}
	if p := e.userEnv("Path"); !strings.HasPrefix(p.Value, envsetup.PathEntry()) {
		t.Errorf("PATH = %q", p.Value)
	}
	entries, _ := os.ReadDir(e.l.Cache)
	if len(entries) != 0 {
		t.Errorf("o zip ficou no cache: %v", entries)
	}

	// Segundo download: já configurado, não muda a padrão.
	out = e.mustRun(ExitOK, "", "download", "1", "--dir", filepath.Join(e.l.AdminBase, "temurin-25.0.1"))
	if !strings.Contains(out, "Temurin 25.0.1 instalada.") || !strings.Contains(out, "jdkm update 2") {
		t.Errorf("segundo download:\n%s", out)
	}
	if !layout.SamePath(e.currentTarget(), dest21) {
		t.Error("o segundo download trocou a JDK padrão")
	}

	// Download de uma que já existe: marca * e não baixa.
	runsBefore := e.p.ElevatedRuns
	out = e.mustRun(ExitOK, "", "download", "3")
	if !strings.Contains(out, "*  3   21.0.5") || !strings.Contains(out, "já está instalada (número 1 no list)") {
		t.Errorf("download repetido:\n%s", out)
	}
	if e.p.ElevatedRuns != runsBefore {
		t.Error("pediu administrador para uma JDK já instalada")
	}

	// list com a padrão marcada.
	out = e.mustRun(ExitOK, "", "list")
	if !strings.Contains(out, ">  1  Temurin     21.0.5") || !strings.Contains(out, "(padrão)") ||
		!strings.Contains(out, "2  Temurin     25.0.1") || !strings.Contains(out, "JDK padrão: Temurin 21.0.5 (x64)") {
		t.Errorf("list:\n%s", out)
	}

	// update.
	out = e.mustRun(ExitOK, "", "update", "2")
	if !strings.Contains(out, "Trocando para 2 - Temurin 25.0.1") || !strings.Contains(out, "JDK padrão agora: Temurin 25.0.1 (x64)") {
		t.Errorf("update:\n%s", out)
	}
	if !strings.HasSuffix(e.currentTarget(), "temurin-25.0.1") {
		t.Error("a junction não trocou")
	}
	out = e.mustRun(ExitOK, "", "update", "2")
	if !strings.Contains(out, "já é a JDK padrão. Nada mudou.") {
		t.Errorf("update repetido:\n%s", out)
	}
	out = e.mustRun(ExitUsage, "", "update", "9")
	if !strings.Contains(out, "Não existe JDK número 9. A lista vai de 1 a 2.") {
		t.Errorf("update 9:\n%s", out)
	}
	e.mustRun(ExitUsage, "", "update", "abc")
	out = e.mustRun(ExitOK, "1\n", "update")
	if !strings.HasSuffix(e.currentTarget(), "temurin-21.0.5") || !strings.Contains(out, "Digite o número") {
		t.Errorf("update interativo:\n%s", out)
	}
	e.mustRun(ExitCancelled, "\n", "update")

	// --no-header.
	out = e.mustRun(ExitOK, "", "--no-header", "list")
	if strings.Contains(out, "-----") {
		t.Error("--no-header mostrou o cabeçalho")
	}

	// Comando da fase 2 e comando desconhecido.
	e.mustRun(ExitUsage, "", "doctor")
	e.mustRun(ExitUsage, "", "xyz")

	// uninstall --dry-run não muda nada.
	out = e.mustRun(ExitOK, "", "uninstall", "--dry-run")
	if !strings.Contains(out, "2 JDKs instaladas pelo jdkm") || !strings.Contains(out, "nada foi mudado") {
		t.Errorf("dry-run:\n%s", out)
	}
	if _, err := os.Stat(dest21); err != nil {
		t.Fatal("o dry-run apagou algo")
	}
	// uninstall cancelado.
	e.mustRun(ExitCancelled, "n\n", "uninstall")
	if _, err := os.Stat(dest21); err != nil {
		t.Fatal("o uninstall cancelado apagou algo")
	}

	// Uma JDK de fora do jdkm na mesma base (sem marcador) e um diretório
	// do "Windows" não podem ser tocados.
	foreign := filepath.Join(e.l.AdminBase, "jdk-de-outro")
	os.MkdirAll(filepath.Join(foreign, "bin"), 0o755)
	os.WriteFile(filepath.Join(foreign, "bin", "java.exe"), []byte("x"), 0o644)

	// uninstall de verdade.
	out = e.mustRun(ExitOK, "s\n", "uninstall")
	for _, want := range []string{"Restaurando JAVA_HOME", "Limpando PATH", "Apagando atalho current",
		"Apagando JDKs (pede permissão de administrador)", "jdkm desinstalado"} {
		if !strings.Contains(out, want) {
			t.Errorf("faltou %q:\n%s", want, out)
		}
	}
	for _, gone := range []string{dest21, filepath.Join(e.l.AdminBase, "temurin-25.0.1"), e.l.Current, e.l.DB} {
		if _, err := os.Lstat(gone); err == nil {
			t.Errorf("%s deveria ter sido apagado", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(foreign, "bin", "java.exe")); err != nil {
		t.Error("o uninstall apagou uma JDK que não é do jdkm")
	}
	if v := e.userEnv("JAVA_HOME"); v.Exists {
		t.Errorf("JAVA_HOME deveria sumir: %+v", v)
	}
	if v := e.userEnv("Path"); v.Exists {
		t.Errorf("PATH do usuário deveria sumir (não existia antes): %+v", v)
	}
	if _, err := os.Stat(e.l.AppDir); err == nil {
		t.Errorf("a pasta do app ficou:\n%s", out)
	}
}

func TestTakeOverAskAndRestore(t *testing.T) {
	e := newEnv(t, jdk21)
	old := `C:\Program Files\Java\jdk-17`
	e.p.SetEnvForTest(platform.User, "JAVA_HOME", platform.EnvValue{Value: old})
	e.p.SetEnvForTest(platform.User, "Path", platform.EnvValue{Value: `C:\tools`})

	// Recusa assumir o JAVA_HOME no download.
	userDest := filepath.Join(e.l.UserBase, "temurin-21.0.5")
	out := e.mustRun(ExitOK, "n\n", "download", "1", "--dir", userDest)
	if !strings.Contains(out, "O JAVA_HOME já aponta para outra JDK") || !strings.Contains(out, "Pergunto de novo no primeiro update") {
		t.Errorf("download:\n%s", out)
	}
	if e.p.ElevatedRuns != 0 {
		t.Error("pasta do usuário não deveria pedir administrador")
	}
	if v := e.userEnv("JAVA_HOME"); v.Value != old {
		t.Error("mexeu no JAVA_HOME depois do não")
	}
	out = e.mustRun(ExitOK, "", "list")
	if !strings.Contains(out, "definida fora do jdkm") {
		t.Errorf("cabeçalho deveria mostrar JAVA_HOME de fora:\n%s", out)
	}

	// No primeiro update, pergunta de novo; agora aceita.
	e.mustRun(ExitCancelled, "n\n", "update", "1")
	out = e.mustRun(ExitOK, "s\n", "update", "1")
	if !strings.Contains(out, "Primeira configuração") {
		t.Errorf("update:\n%s", out)
	}
	if v := e.userEnv("JAVA_HOME"); v.Value != e.l.Current {
		t.Errorf("JAVA_HOME = %q", v.Value)
	}

	// uninstall devolve o valor de antes.
	out = e.mustRun(ExitOK, "s\n", "uninstall")
	if !strings.Contains(out, "valor de antes do jdkm ("+old+")") {
		t.Errorf("uninstall:\n%s", out)
	}
	if v := e.userEnv("JAVA_HOME"); v.Value != old {
		t.Errorf("JAVA_HOME não voltou: %q", v.Value)
	}
	if v := e.userEnv("Path"); v.Value != `C:\tools` {
		t.Errorf("PATH não voltou: %q", v.Value)
	}
	if _, err := os.Stat(userDest); err == nil {
		t.Error("JDK da pasta do usuário ficou")
	}
}

func TestChecksumMismatch(t *testing.T) {
	e := newEnv(t, jdk21)
	e.srv.badSHAFor = 21
	out := e.mustRun(ExitIntegrity, "\n", "download", "1")
	if !strings.Contains(out, "checksum SHA-256 não bate") {
		t.Errorf("saída:\n%s", out)
	}
	if e.p.ElevatedRuns != 0 {
		t.Error("não deveria pedir administrador depois de checksum errado")
	}
	entries, _ := os.ReadDir(e.l.Cache)
	if len(entries) != 0 {
		t.Errorf("ficou arquivo no cache: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(e.l.AdminBase, "temurin-21.0.5")); err == nil {
		t.Error("instalou mesmo com checksum errado")
	}
}

func TestElevationDenied(t *testing.T) {
	e := newEnv(t, jdk21)
	e.p.DenyElevation = true
	out := e.mustRun(ExitAdminDenied, "\n", "download", "1")
	if !strings.Contains(out, "permissão de administrador foi negada") {
		t.Errorf("saída:\n%s", out)
	}
	code, _ := e.run("", "list")
	if code != ExitOK {
		t.Error("list falhou depois da recusa")
	}
}

func TestUninstallRefusesTamperedDB(t *testing.T) {
	e := newEnv(t, jdk21)
	e.mustRun(ExitOK, "\n", "download", "1")

	// Um programa malicioso edita o banco para apontar para a pasta do
	// Windows e para uma pasta fora da base.
	victim := filepath.Join(e.l.WindowsDir, "System32")
	os.MkdirAll(victim, 0o755)
	os.WriteFile(filepath.Join(victim, "kernel32.dll"), []byte("x"), 0o644)
	installer.WriteMarker(victim, "x", "x") // até com marcador falso
	st, err := store.Open(e.l.DB, "", store.FoldCase)
	if err != nil {
		t.Fatal(err)
	}
	st.AddJDK(&store.JDK{Vendor: "Temurin", Version: "1.0.0", Major: 1, Arch: "x64", Path: victim, Source: "installed"})
	st.RecordChange(store.Change{Kind: store.ChangeJDKInstalled, Target: victim})
	st.Close()

	out := e.mustRun(ExitOK, "s\n", "uninstall")
	if !strings.Contains(out, "não passaram nas travas de segurança") {
		t.Errorf("deveria avisar das travas:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(victim, "kernel32.dll")); err != nil {
		t.Fatal("o uninstall apagou a pasta do Windows!")
	}
}

func TestHelpAndVersion(t *testing.T) {
	e := newEnv(t)
	out := e.mustRun(ExitOK, "")
	if !strings.Contains(out, "Uso: jdkm <comando>") {
		t.Errorf("ajuda:\n%s", out)
	}
	out = e.mustRun(ExitOK, "", "update", "--help")
	if !strings.Contains(out, "apelido: use") {
		t.Errorf("ajuda do update:\n%s", out)
	}
	out = e.mustRun(ExitOK, "", "--version")
	if !strings.Contains(out, "Versão:") {
		t.Errorf("versão:\n%s", out)
	}
	// Comandos de leitura não criam pastas numa máquina nova.
	if _, err := os.Stat(e.l.AppDir); err == nil {
		t.Error("--help ou --version criou a pasta do app")
	}
}

func TestAdminHelperRefusesOutsideBase(t *testing.T) {
	e := newEnv(t, jdk21)
	// Chamada direta ao auxiliar com destino fora da base de admin.
	zipPath := filepath.Join(t.TempDir(), "x.zip")
	os.WriteFile(zipPath, e.srv.zips[21], 0o644)
	sum := sha256.Sum256(e.srv.zips[21])
	t.Setenv("JDKM_DEV_ROOT", e.p.Root)
	code := runAdmin(context.Background(), e.p, []string{"install", "--zip", zipPath,
		"--sha256", hex.EncodeToString(sum[:]), "--dest", filepath.Join(e.l.WindowsDir, "temurin")})
	if code != adminRefused {
		t.Errorf("esperava recusa, veio %d", code)
	}
	code = runAdmin(context.Background(), e.p, []string{"install", "--zip", zipPath,
		"--sha256", strings.Repeat("0", 64), "--dest", filepath.Join(e.l.AdminBase, "temurin-21.0.5")})
	if code != adminChecksum {
		t.Errorf("esperava erro de checksum, veio %d", code)
	}
	code = runAdmin(context.Background(), e.p, []string{"remove", "--path", e.l.WindowsDir})
	if code != adminRefused {
		t.Errorf("remove da pasta do Windows: esperava recusa, veio %d", code)
	}
}

func TestLockExclusive(t *testing.T) {
	e := newEnv(t)
	os.MkdirAll(e.l.AppDir, 0o755)
	c, err := e.p.LockFile(e.l.Lock)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := e.p.LockFile(e.l.Lock); err != platform.ErrLocked {
		t.Errorf("segunda trava deveria falhar com ErrLocked, veio %v", err)
	}
}

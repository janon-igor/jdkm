package platform

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// New devolve a implementação do Linux. Com a variável JDKM_DEV_ROOT, usada
// por quem desenvolve o jdkm, devolve a plataforma que simula o Windows.
func New() Platform {
	if root := os.Getenv("JDKM_DEV_ROOT"); root != "" {
		return NewDev(root)
	}
	return NewLinux(LinuxOptions{})
}

// LinuxOptions troca o que o LinuxPlatform lê do sistema. Os testes usam
// para simular uma conta dentro de uma pasta; vazio, vale o sistema real.
type LinuxOptions struct {
	Home string
	// Env são as variáveis do terminal. Nil usa as do processo.
	Env map[string]string
	// SysRoot é a pasta que faz o papel de "/" para /etc e /lib.
	SysRoot string
	// Parent é o nome do terminal que chamou o jdkm.
	Parent string
	// UID é o usuário simulado; nil usa o do processo.
	UID *int
}

// LinuxPlatform é o Linux de verdade.
type LinuxPlatform struct {
	unixFiles
	opt LinuxOptions
}

// NewLinux cria a plataforma do Linux.
func NewLinux(opt LinuxOptions) *LinuxPlatform {
	if opt.SysRoot == "" {
		opt.SysRoot = "/"
	}
	return &LinuxPlatform{opt: opt}
}

func (p *LinuxPlatform) Name() string { return "linux" }

func (p *LinuxPlatform) sys(path string) string { return filepath.Join(p.opt.SysRoot, path) }

func (p *LinuxPlatform) uid() int {
	if p.opt.UID != nil {
		return *p.opt.UID
	}
	return os.Geteuid()
}

// Traits: o Alpine (e outros com a biblioteca musl) usa uma JDK própria.
func (p *LinuxPlatform) Traits() Traits {
	t := Traits{
		Unix:       true,
		JavaExe:    "java",
		CatalogOS:  "linux",
		Label:      "Linux",
		ArchiveExt: ".tar.gz",
		HomeAlias:  "~",
		Protected: []string{"/home", "/root", "/opt", "/usr/local", "/var", "/var/lib",
			"/srv", "/mnt", "/media", "/tmp"},
		ProtectedTrees: []string{"/bin", "/sbin", "/lib", "/lib32", "/lib64", "/libx32",
			"/usr/bin", "/usr/sbin", "/usr/lib", "/usr/lib32", "/usr/lib64", "/usr/libexec",
			"/usr/share", "/usr/include", "/etc", "/boot", "/dev", "/proc", "/sys", "/run"},
	}
	if p.isMusl() {
		t.Musl = true
		t.CatalogOS = "alpine-linux"
		t.Label = "Alpine Linux"
	}
	return t
}

func (p *LinuxPlatform) isMusl() bool {
	ids := p.osRelease()
	for _, id := range ids {
		if id == "alpine" {
			return true
		}
	}
	musl, _ := filepath.Glob(p.sys("/lib/ld-musl-*.so.1"))
	if len(musl) == 0 {
		return false
	}
	// Num sistema comum pode haver o pacote musl instalado ao lado da glibc.
	for _, g := range []string{"/lib*/ld-linux*.so.*", "/usr/lib*/ld-linux*.so.*", "/lib/*/ld-linux*.so.*"} {
		if m, _ := filepath.Glob(p.sys(g)); len(m) > 0 {
			return false
		}
	}
	return true
}

// osRelease devolve o ID e o ID_LIKE do /etc/os-release.
func (p *LinuxPlatform) osRelease() []string {
	b, err := os.ReadFile(p.sys("/etc/os-release"))
	if err != nil {
		return nil
	}
	var ids []string
	for _, line := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		if k == "ID" || k == "ID_LIKE" {
			ids = append(ids, strings.Fields(strings.ToLower(strings.Trim(v, `"'`)))...)
		}
	}
	return ids
}

// ---------------------------------------------------------------------------
// Pastas

// ProgramFilesDir e WindowsDir não existem no Linux.
func (p *LinuxPlatform) ProgramFilesDir() (string, error) { return "", nil }
func (p *LinuxPlatform) WindowsDir() (string, error)      { return "", nil }

// UserProfileDir é a pasta do usuário.
func (p *LinuxPlatform) UserProfileDir() (string, error) {
	if p.opt.Home != "" {
		return p.opt.Home, nil
	}
	if h := os.Getenv("HOME"); filepath.IsAbs(h) {
		return filepath.Clean(h), nil
	}
	if u, err := user.Current(); err == nil && filepath.IsAbs(u.HomeDir) {
		return filepath.Clean(u.HomeDir), nil
	}
	return "", errors.New("não sei qual é a sua pasta de usuário: a variável HOME está vazia")
}

// LocalAppDataDir é a pasta de dados do usuário: XDG_DATA_HOME ou
// ~/.local/share. O padrão XDG manda ignorar caminhos relativos.
func (p *LinuxPlatform) LocalAppDataDir() (string, error) {
	if d := p.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Clean(d), nil
	}
	home, err := p.UserProfileDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}

// ---------------------------------------------------------------------------
// O que só existe no Windows

var errOnlyWindows = errors.New("isto só existe no Windows")

func (p *LinuxPlatform) GetEnv(Scope, string) (EnvValue, error) { return EnvValue{}, errOnlyWindows }
func (p *LinuxPlatform) SetEnv(Scope, string, EnvValue) error   { return errOnlyWindows }
func (p *LinuxPlatform) DeleteEnv(Scope, string) error          { return errOnlyWindows }
func (p *LinuxPlatform) BroadcastEnvChange() error              { return nil }

// IsElevated: o jdkm do Linux nunca pede administrador.
func (p *LinuxPlatform) IsElevated() bool                          { return false }
func (p *LinuxPlatform) RunElevated(string, []string) (int, error) { return -1, errOnlyWindows }

// Refuse recusa o sudo: o jdkm instalaria a JDK na conta do administrador
// ou deixaria arquivos dele na pasta do usuário. Entrar direto como root,
// como nos contêineres, é aceito.
func (p *LinuxPlatform) Refuse() []string {
	if p.uid() != 0 {
		return nil
	}
	by := ""
	if u := p.Getenv("SUDO_UID"); u != "" && u != "0" {
		by = "sudo"
	} else if u := p.Getenv("DOAS_USER"); u != "" && u != "root" {
		by = "doas"
	} else if home, err := p.UserProfileDir(); err == nil {
		var st unix.Stat_t
		if unix.Stat(home, &st) == nil && st.Uid != 0 {
			return []string{"Você está como root, mas a pasta de usuário (" + home + ") é de outra conta.",
				"O jdkm deixaria nela arquivos que essa conta não consegue mudar.",
				"Rode o jdkm com a própria conta, ou aponte a variável HOME para a pasta do root."}
		}
	}
	if by == "" {
		return nil
	}
	return []string{"Rode o jdkm sem " + by + ".",
		"Ele instala tudo na sua pasta de usuário e nunca precisa de administrador.",
		"Com " + by + ", a JDK iria para a conta do administrador, e não para a sua."}
}

// ---------------------------------------------------------------------------
// Disco

// networkFS são os sistemas de arquivos de rede. O SQLite não é seguro
// neles, e a troca do atalho pode demorar a aparecer.
var networkFS = map[string]bool{
	"nfs": true, "nfs4": true, "cifs": true, "smb3": true, "smbfs": true, "9p": true,
	"afs": true, "ceph": true, "lustre": true, "davfs": true, "fuse.sshfs": true,
	"fuse.glusterfs": true, "fuse.s3fs": true, "fuse.rclone": true, "fuse.davfs2": true,
}

// IsLocalFixedDrive diz se a pasta (ou a mais próxima que existir acima
// dela) fica num disco desta máquina.
func (p *LinuxPlatform) IsLocalFixedDrive(path string) (bool, error) {
	if !filepath.IsAbs(path) {
		return false, fmt.Errorf("caminho incompleto: %s", path)
	}
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return true, nil // sem /proc não dá para saber; não atrapalha
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return isLocalMount(lines, realAncestor(path)), nil
}

func realAncestor(path string) string {
	for d := filepath.Clean(path); ; d = filepath.Dir(d) {
		if r, err := filepath.EvalSymlinks(d); err == nil {
			return r
		}
		if d == filepath.Dir(d) {
			return d
		}
	}
}

// isLocalMount procura no mountinfo o ponto de montagem que contém path.
func isLocalMount(mountinfo []string, path string) bool {
	best, bestType := "", ""
	for _, line := range mountinfo {
		left, right, ok := strings.Cut(line, " - ")
		lf, rf := strings.Fields(left), strings.Fields(right)
		if !ok || len(lf) < 5 || len(rf) < 1 {
			continue
		}
		mnt := unescapeMount(lf[4])
		if mnt != "/" && path != mnt && !strings.HasPrefix(path, mnt+"/") {
			continue
		}
		if len(mnt) >= len(best) { // a última montagem no mesmo lugar vale
			best, bestType = mnt, rf[0]
		}
	}
	// Alguns contêineres mostram a raiz inteira como 9p, mas ela é local.
	if best == "/" && bestType == "9p" {
		return true
	}
	return !networkFS[bestType]
}

// unescapeMount desfaz o \040 (espaço) e parecidos do mountinfo.
func unescapeMount(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Terminal

// SetupConsole diz se dá para usar cores.
func (p *LinuxPlatform) SetupConsole() bool {
	if p.Getenv("NO_COLOR") != "" || p.Getenv("TERM") == "dumb" {
		return false
	}
	_, err := unix.IoctlGetTermios(int(os.Stdout.Fd()), unix.TCGETS)
	return err == nil
}

// Getenv lê uma variável do terminal.
func (p *LinuxPlatform) Getenv(name string) string {
	if p.opt.Env != nil {
		return p.opt.Env[name]
	}
	return os.Getenv(name)
}

// AccountShells devolve o terminal do cadastro da conta e o da variável
// SHELL, sem repetir.
func (p *LinuxPlatform) AccountShells() []string {
	var out []string
	add := func(path string) {
		name := filepath.Base(strings.TrimSpace(path))
		if path == "" || name == "nologin" || name == "false" {
			return
		}
		for _, o := range out {
			if o == name {
				return
			}
		}
		out = append(out, name)
	}
	add(p.passwdShell())
	add(p.Getenv("SHELL"))
	return out
}

func (p *LinuxPlatform) passwdShell() string {
	b, err := os.ReadFile(p.sys("/etc/passwd"))
	if err != nil {
		return ""
	}
	uid := strconv.Itoa(p.uid())
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Split(line, ":"); len(f) == 7 && f[2] == uid {
			return f[6]
		}
	}
	return ""
}

// ParentShell é o nome do processo que chamou o jdkm.
func (p *LinuxPlatform) ParentShell() string {
	if p.opt.Parent != "" || p.opt.Home != "" {
		return p.opt.Parent
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", os.Getppid()))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// CanWrite confere a permissão do arquivo e da pasta. Um arquivo marcado
// como só de leitura é respeitado até para o root.
func (p *LinuxPlatform) CanWrite(path string) bool {
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return unix.Access(existingDir(path), unix.W_OK) == nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o200 == 0 {
		return false
	}
	return unix.Access(path, unix.W_OK) == nil && unix.Access(filepath.Dir(path), unix.W_OK) == nil
}

func existingDir(path string) string {
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil || d == filepath.Dir(d) {
			return d
		}
	}
}

// ReplaceFile grava num arquivo temporário na mesma pasta e renomeia por
// cima, para o arquivo nunca ficar pela metade. Um arquivo com mais de um
// nome (hard link) é regravado no lugar, para os nomes continuarem juntos.
func (p *LinuxPlatform) ReplaceFile(path string, data []byte, perm os.FileMode) error {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err == nil && st.Nlink > 1 {
		return os.WriteFile(path, data, perm)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".jdkm-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // depois do rename não existe mais
	if _, err = f.Write(data); err == nil {
		if err = f.Chmod(perm); err == nil {
			err = f.Sync()
		}
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

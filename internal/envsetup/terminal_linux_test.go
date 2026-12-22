package envsetup

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"jdkm/internal/layout"
	"jdkm/internal/platform"
	"jdkm/internal/store"
)

type conta struct {
	t    *testing.T
	home string
	opt  platform.LinuxOptions
	e    *Terminal
}

// novaConta simula uma conta com o terminal shell e uma JDK de mentira já
// ativa em current. O nome da pasta tem espaço e aspas de propósito.
func novaConta(t *testing.T, shell string, env map[string]string) *conta {
	t.Helper()
	home := filepath.Join(t.TempDir(), "José d'Água $x")
	if env == nil {
		env = map[string]string{}
	}
	env["SHELL"] = "/bin/" + shell
	c := &conta{t: t, home: home, opt: platform.LinuxOptions{Home: home, Env: env, SysRoot: t.TempDir()}}
	c.reload()
	jdk := filepath.Join(c.e.L.UserBase, "temurin-21.0.5")
	c.write(filepath.Join(jdk, "bin", "java"), "#!/bin/sh\necho jdkm\n", 0o755)
	if err := os.Symlink(jdk, c.e.L.Current); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(c.e.L.DB, filepath.Join(c.e.L.Backup, "changes.log"), store.KeepCase)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c.e.UseStore(st)
	return c
}

func (c *conta) reload() {
	p := platform.NewLinux(c.opt)
	l, err := layout.Resolve(p)
	if err != nil {
		c.t.Fatal(err)
	}
	var s *store.Store
	if c.e != nil {
		s = c.e.S
	}
	c.e = New(p, l).(*Terminal)
	c.e.S = s
}

func (c *conta) write(path, body string, perm os.FileMode) {
	c.t.Helper()
	if !filepath.IsAbs(path) {
		path = filepath.Join(c.home, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), perm); err != nil {
		c.t.Fatal(err)
	}
}

func (c *conta) read(name string) string {
	b, err := os.ReadFile(filepath.Join(c.home, name))
	if err != nil {
		c.t.Errorf("%s: %v", name, err)
	}
	return string(b)
}

func (c *conta) configure() *Report {
	c.t.Helper()
	rep, err := c.e.Configure()
	if err != nil {
		c.t.Fatal(err)
	}
	if ok, err := c.e.IsConfigured(); !ok || err != nil {
		c.t.Errorf("deveria estar configurado: %v %v", ok, err)
	}
	return rep
}

func (c *conta) undo() string {
	c.t.Helper()
	u, err := c.e.PlanUndo()
	if err != nil {
		c.t.Fatal(err)
	}
	out := ""
	for _, s := range u.Steps {
		r, err := s.Run()
		if err != nil {
			c.t.Fatal(err)
		}
		out += r
	}
	return out
}

// foto lista os arquivos da conta com conteúdo, modo e destino dos atalhos,
// menos a pasta do jdkm.
func (c *conta) foto() map[string]string {
	m := map[string]string{}
	filepath.WalkDir(c.home, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == c.e.L.AppDir {
			return filepath.SkipDir
		}
		fi, _ := os.Lstat(p)
		v := fi.Mode().String()
		if d.Type()&os.ModeSymlink != 0 {
			to, _ := os.Readlink(p)
			v += " -> " + to
		} else if !d.IsDir() {
			b, _ := os.ReadFile(p)
			v += " " + string(b)
		}
		m[p] = v
		return nil
	})
	return m
}

func TestTargets(t *testing.T) {
	cases := []struct {
		name, shell, parent string
		files               []string
		env                 map[string]string
		want                []string
	}{
		{"bash do Ubuntu", "bash", "", []string{".bashrc", ".profile"}, nil, []string{"~/.bashrc", "~/.profile"}},
		{"bash do Fedora", "bash", "", []string{".bashrc", ".bash_profile"}, nil, []string{"~/.bashrc", "~/.bash_profile"}},
		{"bash_login", "bash", "", []string{".bash_login", ".profile"}, nil, []string{"~/.bashrc", "~/.bash_login"}},
		{"bash sem nenhum arquivo", "bash", "", nil, nil, []string{"~/.bashrc", "~/.profile"}},
		{"zsh", "zsh", "", nil, nil, []string{"~/.zshrc"}},
		{"zsh numa conta que já usou bash", "zsh", "", []string{".bashrc", ".profile"}, nil,
			[]string{"~/.bashrc", "~/.profile", "~/.zshrc"}},
		{"zsh com ZDOTDIR", "zsh", "", nil, map[string]string{"ZDOTDIR": "/z"}, []string{"/z/.zshrc"}},
		{"fish", "fish", "", nil, nil, []string{"~/.config/fish/conf.d/jdkm.fish"}},
		{"fish com XDG_CONFIG_HOME", "fish", "", nil, map[string]string{"XDG_CONFIG_HOME": "/c"}, []string{"/c/fish/conf.d/jdkm.fish"}},
		{"ash do Alpine", "ash", "", nil, nil, []string{"~/.profile"}},
		{"bash aberto dentro do ash", "ash", "bash", nil, nil, []string{"~/.bashrc", "~/.profile"}},
		{"fish aberto dentro do bash", "bash", "fish", []string{".bashrc", ".profile"}, nil,
			[]string{"~/.bashrc", "~/.profile", "~/.config/fish/conf.d/jdkm.fish"}},
		{"ash com .bash_profile", "ash", "", []string{".bash_profile"}, nil, []string{"~/.bashrc", "~/.bash_profile", "~/.profile"}},
		{"terminal desconhecido", "nu", "", nil, nil, []string{"~/.profile"}},
	}
	for _, tc := range cases {
		c := novaConta(t, tc.shell, tc.env)
		c.opt.Parent = tc.parent
		c.reload()
		for _, f := range tc.files {
			c.write(f, "# meu\n", 0o644)
		}
		got, _ := c.e.Files()
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, quer %v", tc.name, got, tc.want)
		}
	}
}

func TestConfigureAndUndoLeavesFilesIdentical(t *testing.T) {
	cases := map[string]func(c *conta){
		"arquivos comuns": func(c *conta) {
			c.write(".bashrc", "alias ll='ls -l'\n", 0o644)
			c.write(".profile", "# login\n", 0o600)
		},
		"sem quebra no fim": func(c *conta) {
			c.write(".bashrc", "alias ll='ls -l'", 0o644)
			c.write(".profile", "", 0o644)
		},
		"nenhum arquivo": func(c *conta) {},
		"arquivo que é atalho": func(c *conta) {
			c.write("dotfiles/bashrc", "export A=1\n", 0o640)
			os.Symlink("dotfiles/bashrc", filepath.Join(c.home, ".bashrc"))
		},
		"todos os terminais": func(c *conta) {
			c.write(".bashrc", "a\n", 0o644)
			c.write(".zshrc", "b", 0o644)
			c.write(".config/fish/config.fish", "c\n", 0o644)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			c := novaConta(t, "bash", nil)
			setup(c)
			before := c.foto()
			c.configure()
			after := c.foto()
			if reflect.DeepEqual(before, after) {
				t.Fatal("nada mudou")
			}
			// De novo não muda nada.
			c.configure()
			if !reflect.DeepEqual(after, c.foto()) {
				t.Error("a segunda configuração mudou os arquivos")
			}
			if out := c.undo(); out != "" {
				t.Errorf("resultado: %q", out)
			}
			if got := c.foto(); !reflect.DeepEqual(before, got) {
				t.Errorf("os arquivos não voltaram ao que eram:\nantes:  %v\ndepois: %v", before, got)
			}
		})
	}
}

func TestUndoKeepsLaterChanges(t *testing.T) {
	c := novaConta(t, "zsh", nil)
	c.write(".zshrc", "antes", 0o644)
	c.configure()
	c.write(".zshrc", c.read(".zshrc")+"depois\n", 0o644)
	c.undo()
	if got := c.read(".zshrc"); got != "antes\ndepois\n" {
		t.Errorf("sobrou %q", got)
	}

	// Arquivo criado pelo jdkm, em que o usuário escreveu depois: fica.
	c = novaConta(t, "zsh", nil)
	c.configure()
	c.write(".zshrc", c.read(".zshrc")+"meu\n", 0o644)
	c.undo()
	if got := c.read(".zshrc"); got != "meu\n" {
		t.Errorf("sobrou %q", got)
	}
}

func TestBlockWithoutEndIsLeftAlone(t *testing.T) {
	text := blockStart + "\nlinha 1\n" + strings.Repeat("minha linha\n", 20) + blockEnd + "\n"
	if _, _, ok := findBlock([]byte(text)); ok {
		t.Error("um bloco grande demais não é do jdkm")
	}
	text = blockStart + "\nsolto\n" + blockStart + "\nx\n" + blockEnd + "\nfim\n"
	s, e, ok := findBlock([]byte(text))
	if !ok || text[s:e] != blockStart+"\nx\n"+blockEnd+"\n" {
		t.Errorf("bloco errado: %q", text[s:e])
	}
}

func TestReadOnlyFile(t *testing.T) {
	c := novaConta(t, "bash", nil)
	c.write(".bashrc", "x\n", 0o444)
	c.write(".profile", "y\n", 0o644)
	os.Symlink("não-existe", filepath.Join(c.home, ".zshrc")) // atalho quebrado
	c.opt.Env["SHELL"] = "/bin/zsh"
	c.reload()
	rep := c.configure()
	var manual []string
	for _, m := range rep.Manual {
		manual = append(manual, m.Path)
		if len(m.Lines) != 3 {
			t.Errorf("linhas para colar: %v", m.Lines)
		}
	}
	if !reflect.DeepEqual(manual, []string{"~/.bashrc", "~/.zshrc"}) || !reflect.DeepEqual(rep.Done, []string{"arquivo ~/.profile"}) {
		t.Errorf("relatório: %v %v", manual, rep.Done)
	}
	if c.read(".bashrc") != "x\n" {
		t.Error("mudou um arquivo só de leitura")
	}
}

func TestBackupIsPrivate(t *testing.T) {
	c := novaConta(t, "bash", nil)
	c.write(".bashrc", "export TOKEN=segredo\n", 0o644)
	c.configure()
	for name, want := range map[string]os.FileMode{"": 0o700, ".bashrc": 0o600, "terminal.json": 0o600} {
		fi, err := os.Stat(filepath.Join(c.e.L.Backup, name))
		if err != nil || fi.Mode().Perm() != want {
			t.Errorf("backup/%s: %v %v", name, fi, err)
		}
	}
}

func TestJavaHomeOwner(t *testing.T) {
	c := novaConta(t, "bash", nil)
	owner := func() Owner { o, _, _ := c.e.JavaHome(); return o }
	if owner() != OwnerNone {
		t.Error("sem JAVA_HOME")
	}
	c.opt.Env["JAVA_HOME"] = "/usr/lib/jvm/java-17"
	c.reload()
	if owner() != OwnerOther {
		t.Error("JAVA_HOME de outra JDK")
	}
	c.configure()
	if owner() != OwnerJdkm || c.e.Loaded() || c.e.JavaHomeConflict() != "" {
		t.Error("configurado, num terminal que ainda não carregou")
	}
	// Terminal novo em que outra ferramenta mudou tudo depois do jdkm.
	other := filepath.Join(c.home, "outro", "bin")
	c.write(filepath.Join(other, "java"), "x", 0o755)
	c.opt.Env["JDKM_HOME"] = c.e.L.AppDir
	c.opt.Env["PATH"] = "/nada:" + other + ":" + c.e.ourBin()
	c.reload()
	conf, _ := c.e.PathConflicts()
	if !c.e.Loaded() || c.e.JavaHomeConflict() != "/usr/lib/jvm/java-17" || !reflect.DeepEqual(conf, []string{other}) {
		t.Errorf("conflito: %q %v", c.e.JavaHomeConflict(), conf)
	}

	// Dockerfile com ENV: configurado sem mudar arquivo nenhum.
	c = novaConta(t, "ash", nil)
	c.opt.Env["JAVA_HOME"] = c.e.L.Current
	c.opt.Env["PATH"] = c.e.ourBin() + ":/usr/bin"
	c.reload()
	if ok, _ := c.e.IsConfigured(); !ok || owner() != OwnerJdkm || !c.e.Loaded() {
		t.Error("com ENV do Dockerfile já está configurado")
	}

	// Linha colada pelo usuário, sem as marcas.
	c = novaConta(t, "zsh", nil)
	c.write(".zshrc", "source ~/.local/share/jdkm/env.sh\n", 0o644)
	if ok, _ := c.e.IsConfigured(); !ok {
		t.Error("linha colada à mão deveria valer")
	}
	if u, _ := c.e.PlanUndo(); len(u.Notes) != 1 || len(u.Restore) != 0 {
		t.Errorf("uninstall deveria avisar da linha colada: %+v", u)
	}
	c.write(".zshrc", "# source ~/.local/share/jdkm/env.sh\n", 0o644)
	if ok, _ := c.e.IsConfigured(); ok {
		t.Error("linha comentada não vale")
	}
}

// TestRealShells abre os terminais de verdade que existirem na máquina, nos
// modos comum e de login, e confere o java que cada um acha.
func TestRealShells(t *testing.T) {
	type modo struct {
		shell string
		args  []string
	}
	const cmd = `command -v java; echo "$JAVA_HOME"; echo "$PATH"`
	modos := []modo{
		{"bash", []string{"-i", "-c"}}, {"bash", []string{"-l", "-c"}}, {"bash", []string{"-l", "-i", "-c"}},
		{"zsh", []string{"-i", "-c"}}, {"zsh", []string{"-l", "-i", "-c"}},
		{"fish", []string{"-c"}}, {"fish", []string{"-l", "-c"}}, {"fish", []string{"-i", "-c"}},
		{"dash", []string{"-l", "-c"}}, {"busybox", []string{"ash", "-l", "-c"}},
	}
	for _, m := range modos {
		t.Run(m.shell+" "+strings.Join(m.args, " "), func(t *testing.T) {
			exe, err := exec.LookPath(m.shell)
			if err != nil {
				t.Skip("não instalado nesta máquina")
			}
			c := novaConta(t, m.shell, nil)
			other := filepath.Join(c.home, "outro")
			c.write(filepath.Join(other, "java"), "x", 0o755)
			c.configure()
			// O PATH herdado já tem a pasta do jdkm no meio, repetida.
			path := strings.Join([]string{other, c.e.ourBin(), "/usr/bin", c.e.ourBin(), "/bin"}, ":")
			run := exec.Command(exe, append(m.args, cmd)...)
			run.Env = []string{"HOME=" + c.home, "PATH=" + path, "TERM=dumb", "LC_ALL=C.UTF-8"}
			out, err := run.Output()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) < 3 {
				t.Fatalf("saída: %q", out)
			}
			lines = lines[len(lines)-3:]
			if lines[0] != filepath.Join(c.e.ourBin(), "java") || lines[1] != c.e.L.Current {
				t.Errorf("java %q, JAVA_HOME %q", lines[0], lines[1])
			}
			got := strings.FieldsFunc(lines[2], func(r rune) bool { return r == ':' })
			if m.shell == "fish" {
				got = nil // o fish mostra o PATH separado por espaços
				if strings.Count(lines[2], c.e.ourBin()) != 1 {
					t.Errorf("pasta repetida no PATH: %s", lines[2])
				}
			}
			if got != nil {
				n := 0
				for _, d := range got {
					if d == c.e.ourBin() {
						n++
					}
				}
				// Num terminal de login, o /etc/profile pode refazer o PATH (o do
				// Alpine refaz); nos outros, o resto dele fica como estava.
				login := strings.Contains(strings.Join(m.args, " "), "-l")
				if n != 1 || got[0] != c.e.ourBin() || !login && !strings.Contains(lines[2], other+":/usr/bin:/bin") {
					t.Errorf("PATH: %s", lines[2])
				}
			}
		})
	}
}

func TestEnvShWithoutJDK(t *testing.T) {
	c := novaConta(t, "bash", nil)
	c.configure()
	os.Remove(c.e.L.Current)
	cmd := exec.Command("sh", "-c", `set -eu; PATH=/x; . "$1"; echo "$PATH ${JAVA_HOME-nada}"`, "sh", c.e.envSh())
	cmd.Env = []string{}
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "/x nada" {
		t.Errorf("sem JDK, o env.sh não deveria mudar nada: %q %v", out, err)
	}
}

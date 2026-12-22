package platform

// Implementação de desenvolvimento e de testes. Ela simula as pastas do
// Windows dentro de uma pasta raiz (JDKM_DEV_ROOT), guarda as variáveis "do
// registro" num arquivo JSON e simula o UAC rodando o processo direto.
// Fora do Windows, a junction vira um symlink; no Windows, os testes usam
// junctions de verdade. No Windows, o executável jdkm.exe nunca usa esta
// implementação.

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// NewDev cria a plataforma de desenvolvimento numa raiz específica (usada
// pelos testes).
func NewDev(root string) *DevPlatform {
	d := &DevPlatform{Root: root}
	for _, sub := range []string{"ProgramFiles", "LocalAppData", "Users/me", "Windows"} {
		_ = os.MkdirAll(filepath.Join(root, sub), 0o755)
	}
	return d
}

// DevPlatform simula o Windows numa pasta.
type DevPlatform struct {
	Root string
	// Elevated simula um processo já elevado.
	Elevated bool
	// DenyElevation simula o usuário recusando o UAC.
	DenyElevation bool
	// ElevatedRuns conta quantas vezes o UAC foi pedido.
	ElevatedRuns int
	// ExtraEnv vai para o processo "elevado" (testes).
	ExtraEnv []string
	mu       sync.Mutex
}

func (d *DevPlatform) Name() string { return "dev" }

// Traits: a plataforma simulada sempre faz o papel do Windows.
func (d *DevPlatform) Traits() Traits { return WindowsTraits }

func (d *DevPlatform) ProgramFilesDir() (string, error) {
	return filepath.Join(d.Root, "ProgramFiles"), nil
}
func (d *DevPlatform) LocalAppDataDir() (string, error) {
	return filepath.Join(d.Root, "LocalAppData"), nil
}
func (d *DevPlatform) UserProfileDir() (string, error) {
	return filepath.Join(d.Root, "Users", "me"), nil
}
func (d *DevPlatform) WindowsDir() (string, error) {
	return filepath.Join(d.Root, "Windows"), nil
}

type devEnvFile struct {
	User   map[string]EnvValue `json:"user"`
	System map[string]EnvValue `json:"system"`
}

func (d *DevPlatform) envPath() string { return filepath.Join(d.Root, "registry-env.json") }

func (d *DevPlatform) loadEnv() devEnvFile {
	f := devEnvFile{User: map[string]EnvValue{}, System: map[string]EnvValue{}}
	b, err := os.ReadFile(d.envPath())
	if err == nil {
		_ = json.Unmarshal(b, &f)
	}
	if f.User == nil {
		f.User = map[string]EnvValue{}
	}
	if f.System == nil {
		f.System = map[string]EnvValue{}
	}
	return f
}

func (d *DevPlatform) saveEnv(f devEnvFile) error {
	b, _ := json.MarshalIndent(f, "", "  ")
	return os.WriteFile(d.envPath(), b, 0o644)
}

func (d *DevPlatform) GetEnv(scope Scope, name string) (EnvValue, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f := d.loadEnv()
	m := f.User
	if scope == System {
		m = f.System
	}
	v, ok := m[name]
	if !ok {
		return EnvValue{}, nil
	}
	v.Exists = true
	return v, nil
}

func (d *DevPlatform) SetEnv(scope Scope, name string, v EnvValue) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if scope == System && !d.Elevated {
		return errors.New("acesso negado (simulado): PATH do sistema pede administrador")
	}
	f := d.loadEnv()
	v.Exists = true
	if scope == System {
		f.System[name] = v
	} else {
		f.User[name] = v
	}
	return d.saveEnv(f)
}

func (d *DevPlatform) DeleteEnv(scope Scope, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	f := d.loadEnv()
	if scope == System {
		delete(f.System, name)
	} else {
		delete(f.User, name)
	}
	return d.saveEnv(f)
}

// SetEnvForTest grava sem checar permissão (para montar cenários).
func (d *DevPlatform) SetEnvForTest(scope Scope, name string, v EnvValue) {
	old := d.Elevated
	d.Elevated = true
	_ = d.SetEnv(scope, name, v)
	d.Elevated = old
}

func (d *DevPlatform) BroadcastEnvChange() error { return nil }

func (d *DevPlatform) IsElevated() bool { return d.Elevated }

// RunElevated roda o executável direto (sem UAC) e devolve o código.
func (d *DevPlatform) RunElevated(exe string, args []string) (int, error) {
	d.ElevatedRuns++
	if d.DenyElevation {
		return -1, ErrElevationDenied
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(append(os.Environ(), "JDKM_DEV_ROOT="+d.Root), d.ExtraEnv...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

func (d *DevPlatform) IsLocalFixedDrive(path string) (bool, error) { return true, nil }

func (d *DevPlatform) SetupConsole() bool { return false }

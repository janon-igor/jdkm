//go:build !windows

package platform

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// New devolve, fora do Windows, a plataforma de desenvolvimento com raiz em
// JDKM_DEV_ROOT, ou em ~/.jdkm-dev se a variável não existir.
func New() Platform {
	root := os.Getenv("JDKM_DEV_ROOT")
	if root == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, ".jdkm-dev")
	}
	return NewDev(root)
}

func (d *DevPlatform) CreateJunction(link, target string) error {
	target, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	return os.Symlink(target, link)
}

func (d *DevPlatform) ReadJunction(link string) (string, error) {
	isRP, err := d.IsReparsePoint(link)
	if err != nil {
		return "", err
	}
	if !isRP {
		return "", ErrNotJunction
	}
	t, err := os.Readlink(link)
	if err != nil {
		return "", err
	}
	return filepath.Clean(t), nil
}

func (d *DevPlatform) IsReparsePoint(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return fi.Mode()&os.ModeSymlink != 0, nil
}

func (d *DevPlatform) RemoveLink(path string) error {
	isRP, err := d.IsReparsePoint(path)
	if err != nil {
		return err
	}
	if !isRP {
		return ErrNotJunction
	}
	return os.Remove(path)
}

func (d *DevPlatform) FreeSpace(path string) (uint64, error) {
	for p := path; ; p = filepath.Dir(p) {
		var st syscall.Statfs_t
		if err := syscall.Statfs(p, &st); err == nil {
			return st.Bavail * uint64(st.Bsize), nil
		}
		if p == filepath.Dir(p) {
			return 0, errors.New("não foi possível ler o espaço livre")
		}
	}
}

type flockCloser struct{ f *os.File }

func (c *flockCloser) Close() error {
	_ = syscall.Flock(int(c.f.Fd()), syscall.LOCK_UN)
	return c.f.Close()
}

func (d *DevPlatform) LockFile(path string) (io.Closer, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return &flockCloser{f: f}, nil
}

func (d *DevPlatform) OpenDenyWrite(path string) (*os.File, error) { return os.Open(path) }

//go:build !windows

package platform

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// unixFiles são as operações de arquivo comuns ao Linux e à plataforma
// simulada quando ela roda fora do Windows. A "junction" aqui é um link
// simbólico.
type unixFiles struct{}

func (unixFiles) CreateJunction(link, target string) error {
	target, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	return os.Symlink(target, link)
}

func (u unixFiles) ReadJunction(link string) (string, error) {
	isRP, err := u.IsReparsePoint(link)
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

func (unixFiles) IsReparsePoint(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return fi.Mode()&os.ModeSymlink != 0, nil
}

func (u unixFiles) RemoveLink(path string) error {
	isRP, err := u.IsReparsePoint(path)
	if err != nil {
		return err
	}
	if !isRP {
		return ErrNotJunction
	}
	return os.Remove(path)
}

func (unixFiles) FreeSpace(path string) (uint64, error) {
	for p := path; ; p = filepath.Dir(p) {
		var st unix.Statfs_t
		if err := unix.Statfs(p, &st); err == nil {
			return st.Bavail * uint64(st.Bsize), nil
		}
		if p == filepath.Dir(p) {
			return 0, errors.New("não foi possível ler o espaço livre")
		}
	}
}

type flockCloser struct{ f *os.File }

func (c *flockCloser) Close() error {
	_ = unix.Flock(int(c.f.Fd()), unix.LOCK_UN)
	return c.f.Close()
}

func (unixFiles) LockFile(path string) (io.Closer, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return &flockCloser{f: f}, nil
}

// OpenDenyWrite: o Linux não tem trava obrigatória contra escrita. Aqui
// isso basta, porque nada roda com mais permissão do que o próprio usuário.
func (unixFiles) OpenDenyWrite(path string) (*os.File, error) { return os.Open(path) }

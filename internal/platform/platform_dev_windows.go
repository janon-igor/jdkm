//go:build windows

package platform

import (
	"io"
	"os"
)

// No Windows, a plataforma de testes usa junctions, travas e disco de
// verdade; só as pastas, o registro e o UAC são simulados.

var realWin = &winPlatform{}

func (d *DevPlatform) CreateJunction(link, target string) error {
	return realWin.CreateJunction(link, target)
}
func (d *DevPlatform) ReadJunction(link string) (string, error) { return realWin.ReadJunction(link) }
func (d *DevPlatform) IsReparsePoint(path string) (bool, error) { return realWin.IsReparsePoint(path) }
func (d *DevPlatform) RemoveLink(path string) error             { return realWin.RemoveLink(path) }
func (d *DevPlatform) FreeSpace(path string) (uint64, error)    { return realWin.FreeSpace(path) }
func (d *DevPlatform) LockFile(path string) (io.Closer, error)  { return realWin.LockFile(path) }
func (d *DevPlatform) OpenDenyWrite(path string) (*os.File, error) {
	return realWin.OpenDenyWrite(path)
}

//go:build !windows

package platform

import (
	"io"
	"os"
)

// Fora do Windows, a plataforma de testes usa links simbólicos no lugar das
// junctions.

var realUnix unixFiles

func (d *DevPlatform) CreateJunction(link, target string) error {
	return realUnix.CreateJunction(link, target)
}
func (d *DevPlatform) ReadJunction(link string) (string, error) { return realUnix.ReadJunction(link) }
func (d *DevPlatform) IsReparsePoint(path string) (bool, error) { return realUnix.IsReparsePoint(path) }
func (d *DevPlatform) RemoveLink(path string) error             { return realUnix.RemoveLink(path) }
func (d *DevPlatform) FreeSpace(path string) (uint64, error)    { return realUnix.FreeSpace(path) }
func (d *DevPlatform) LockFile(path string) (io.Closer, error)  { return realUnix.LockFile(path) }
func (d *DevPlatform) OpenDenyWrite(path string) (*os.File, error) {
	return realUnix.OpenDenyWrite(path)
}

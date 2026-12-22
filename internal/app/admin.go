package app

// O processo auxiliar de administrador.
//
// Só ele roda como administrador, e só faz três coisas: extrair uma JDK em
// <pasta de programas>\jdkm\java, apagar pastas de JDK de lá e apagar as
// pastas jdkm\java e jdkm se ficarem vazias. Ele refaz sozinho todas as
// checagens e não lê o banco, que fica numa pasta que qualquer programa do
// usuário pode editar. Também não escreve em nenhum caminho que o processo
// normal indicar, além do destino da JDK, que ele mesmo valida.

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"

	"jdkm/internal/installer"
	"jdkm/internal/jdkinfo"
	"jdkm/internal/layout"
	"jdkm/internal/logx"
	"jdkm/internal/platform"
	"jdkm/internal/safety"
)

const adminCommand = "__admin"

// Códigos de saída do auxiliar.
const (
	adminOK       = 0
	adminFailed   = 1
	adminRefused  = 2
	adminChecksum = 5
	adminCancel   = 6
)

func runAdmin(ctx context.Context, p platform.Platform, args []string) int {
	l, err := layout.Resolve(p)
	if err != nil {
		return adminFailed
	}
	log := logx.Open(filepath.Join(l.AppDir, "logs"), nil, l.RedactUser)
	defer log.Close()
	if len(args) == 0 {
		return adminRefused
	}
	log.Printf("auxiliar de administrador: %s", args[0])
	switch args[0] {
	case "install":
		fs := flag.NewFlagSet("install", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		zip := fs.String("zip", "", "")
		sha := fs.String("sha256", "", "")
		dest := fs.String("dest", "", "")
		if err := fs.Parse(args[1:]); err != nil || *zip == "" || *sha == "" || *dest == "" {
			return adminRefused
		}
		err := installArchive(ctx, p, l, *zip, *sha, *dest, true)
		if err != nil {
			log.Printf("auxiliar: instalação falhou: %v", err)
		}
		return adminCode(err)

	case "remove":
		var paths []string
		rest := args[1:]
		for i := 0; i < len(rest); i++ {
			if rest[i] == "--path" && i+1 < len(rest) {
				paths = append(paths, rest[i+1])
				i++
				continue
			}
			return adminRefused
		}
		code := adminOK
		for _, path := range paths {
			if err := removeJDK(p, l, path, []string{l.AdminBase}); err != nil {
				log.Printf("auxiliar: não apaguei %s: %v", path, err)
				var ref *safety.ErrRefused
				if errors.As(err, &ref) {
					if code == adminOK {
						code = adminRefused
					}
				} else {
					code = adminFailed
				}
			} else {
				log.Printf("auxiliar: apagada %s", path)
			}
		}
		removeIfEmpty(p, l.AdminBase)
		removeIfEmpty(p, l.AdminRoot)
		return code
	}
	return adminRefused
}

func adminCode(err error) int {
	var ref *safety.ErrRefused
	switch {
	case err == nil:
		return adminOK
	case errors.Is(err, installer.ErrChecksum):
		return adminChecksum
	case errors.Is(err, context.Canceled):
		return adminCancel
	case errors.As(err, &ref), errors.Is(err, installer.ErrUnsafeZip):
		return adminRefused
	}
	return adminFailed
}

// removeIfEmpty apaga a pasta só se ela estiver vazia e não for atalho.
func removeIfEmpty(p platform.Platform, dir string) {
	if rp, err := p.IsReparsePoint(dir); err != nil || rp {
		return
	}
	_ = os.Remove(dir) // falha sozinho se não estiver vazia
}

// removeJDK confere as travas e apaga a pasta sem seguir atalhos.
func removeJDK(p platform.Platform, l *layout.Layout, path string, allowedBases []string) error {
	if err := safety.CheckJDKDeletable(p, l, path, allowedBases); err != nil {
		return err
	}
	return safety.RemoveTree(p, path)
}

// installArchive confere o arquivo baixado (.zip no Windows, .tar.gz no
// Linux) e extrai a JDK em dest.
//
// adminMode exige que dest seja filha direta de <pasta de programas>\jdkm\java.
// O arquivo é aberto sem permitir escrita de outros processos, e o SHA-256 é
// conferido no mesmo arquivo aberto que é extraído. A extração vai para
// dest.partial e só no fim vira dest, com o marcador .jdkm.
func installArchive(ctx context.Context, p platform.Platform, l *layout.Layout, zipPath, sha, dest string, adminMode bool) error {
	refuse := func(reason string) error { return &safety.ErrRefused{Path: dest, Reason: reason} }
	if !filepath.IsAbs(dest) || !filepath.IsAbs(zipPath) {
		return refuse("caminho incompleto")
	}
	dest = filepath.Clean(dest)
	if l.IsForbidden(dest) {
		return refuse("é uma pasta protegida")
	}
	parent := filepath.Dir(dest)
	if adminMode && !layout.SamePath(parent, l.AdminBase) {
		return refuse("o administrador só instala dentro de " + l.AdminBase)
	}
	name := filepath.Base(dest)
	if strings.TrimRight(name, ". ") != name || strings.ContainsAny(name, `<>:"|?*`) {
		return refuse("nome de pasta inválido")
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	// No modo administrador, as pastas jdkm e jdkm\java não podem ser atalhos.
	if adminMode {
		for _, d := range []string{l.AdminRoot, l.AdminBase} {
			if rp, err := p.IsReparsePoint(d); err != nil || rp {
				return refuse("a pasta " + d + " é um atalho ou não pôde ser conferida")
			}
		}
	}
	if fi, err := os.Lstat(dest); err == nil {
		if rp, _ := p.IsReparsePoint(dest); rp || !fi.IsDir() {
			return refuse("o destino já existe e não é uma pasta")
		}
		entries, _ := os.ReadDir(dest)
		if len(entries) > 0 {
			return refuse("a pasta de destino não está vazia")
		}
		if err := os.Remove(dest); err != nil {
			return err
		}
	}

	f, err := p.OpenDenyWrite(zipPath)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	got, err := installer.ReaderSHA256(f)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, strings.TrimSpace(sha)) {
		return installer.ErrChecksum
	}

	partial := dest + ".partial"
	if _, err := os.Lstat(partial); err == nil {
		if err := safety.RemoveTree(p, partial); err != nil {
			return err
		}
	}
	if p.Traits().Unix {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		err = installer.ExtractTarGz(ctx, f, partial, installer.DefaultLimits)
	} else {
		err = installer.ExtractZip(ctx, f, fi.Size(), partial, installer.DefaultLimits)
	}
	if err != nil {
		return err
	}
	rel, err := jdkinfo.ReadRelease(partial)
	if err != nil || !jdkinfo.HasJava(partial, p.Traits()) {
		_ = safety.RemoveTree(p, partial)
		return errors.New(textosFor(p.Traits()).notAJDK)
	}
	if err := rel.CheckSystem(p.Traits()); err != nil {
		_ = safety.RemoveTree(p, partial)
		return err
	}
	if err := os.Rename(partial, dest); err != nil {
		_ = safety.RemoveTree(p, partial)
		return err
	}
	if err := installer.WriteMarker(dest, rel.FullVersion, strings.ToLower(got)); err != nil {
		return err
	}
	return nil
}

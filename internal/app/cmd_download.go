package app

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"jdkm/internal/catalog"
	"jdkm/internal/installer"
	"jdkm/internal/jdkinfo"
	"jdkm/internal/layout"
	"jdkm/internal/netx"
	"jdkm/internal/platform"
	"jdkm/internal/safety"
	"jdkm/internal/store"
	"jdkm/internal/ui"
)

func (a *App) cmdDownload(args []string) error {
	var numArg, dirArg string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--dir":
			if i+1 >= len(args) {
				return fail(ExitUsage, "Falta a pasta depois de --dir.", "Exemplo: jdkm download 1 --dir "+a.tx.dirSample)
			}
			dirArg = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--dir="):
			dirArg = strings.TrimPrefix(args[i], "--dir=")
		case numArg == "" && !strings.HasPrefix(args[i], "-"):
			numArg = args[i]
		default:
			return fail(ExitUsage, fmt.Sprintf("Opção desconhecida: %s", args[i]), "Veja as opções com: jdkm download --help")
		}
	}

	a.header()
	unlock, err := a.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if a.p.Traits().Unix {
		// O banco não é seguro em pasta de rede.
		if local, err := a.p.IsLocalFixedDrive(a.l.AppDir); err == nil && !local {
			return fail(ExitError, "A pasta do jdkm fica numa pasta de rede, e nela ele não é seguro: "+a.l.AppDir,
				"Aponte a variável XDG_DATA_HOME para uma pasta desta máquina e tente de novo.")
		}
		a.cleanLeftovers()
	}
	if _, err := a.openStore(true); err != nil {
		return err
	}

	// 1. Catálogo.
	a.ui.Printf(" Consultando versões disponíveis ... ")
	cat := &catalog.Client{BaseURL: a.opt.CatalogURL, HTTP: a.opt.HTTP, Policy: a.opt.Policy, Arch: a.opt.Arch,
		OS: a.p.Traits().CatalogOS, Ext: a.p.Traits().ArchiveExt}
	releases, err := cat.List(a.ctx)
	if err != nil {
		a.ui.Println("falhou")
		a.log.Printf("catálogo: %v", err)
		if a.ctx.Err() != nil {
			return cancelled("Cancelado. Nada mudou.")
		}
		if errors.Is(err, netx.ErrHostNotAllowed) {
			return fail(ExitIntegrity, "O servidor mandou para um endereço fora da lista oficial. Nada foi baixado.", err.Error())
		}
		if a.p.Traits().Unix && isCertError(err) {
			return fail(ExitNetwork, "Este sistema não reconhece o certificado do servidor da Adoptium.",
				"Num contêiner ou sistema mínimo, falta o pacote ca-certificates. Instale com um destes:",
				"  apt install ca-certificates   (Ubuntu e Debian)",
				"  dnf install ca-certificates   (Fedora)",
				"  apk add ca-certificates       (Alpine)",
				"Em rede de empresa, pode faltar o certificado do proxy dela.")
		}
		return fail(ExitNetwork, "Não consegui falar com o servidor da Adoptium.",
			"Confira a internet ou o proxy (variável HTTPS_PROXY) e tente de novo.")
	}
	a.ui.Println("ok")
	if len(releases) == 0 {
		return fail(ExitNetwork, "O servidor não devolveu nenhuma versão para "+a.p.Traits().Label+" "+a.opt.Arch+".")
	}

	items, err := a.items()
	if err != nil {
		return err
	}
	installedN := func(r catalog.Release) int {
		for _, it := range items {
			if !it.Miss && strings.EqualFold(it.JDK.Vendor, r.Vendor) && it.Ver.SameRelease(r.Version) {
				return it.N
			}
		}
		return 0
	}

	a.ui.Printf(" Versões disponíveis (Eclipse Temurin, %s %s):\n", a.p.Traits().Label, a.opt.Arch)
	a.ui.Println("      Nº   Versão     Tipo")
	anyStar := false
	for i, r := range releases {
		star := " "
		if installedN(r) > 0 {
			star = "*"
			anyStar = true
		}
		typ := ""
		if r.IsLTS {
			typ = "LTS"
		}
		a.ui.Println(strings.TrimRight(fmt.Sprintf("    %s %2d   %-9s  %s", star, i+1, r.Version.String(), typ), " "))
	}
	if anyStar {
		a.ui.Println()
		a.ui.Println("  * = já instalada nesta máquina")
	}

	// 2. Escolha da versão.
	if numArg == "" {
		a.ui.Println()
		ans, ok := a.ask(" Digite o número da versão (Enter cancela): ")
		if !ok || ans == "" {
			return cancelled("Cancelado. Nada foi baixado.")
		}
		numArg = ans
	}
	n, err := strconv.Atoi(numArg)
	if err != nil || n < 1 || n > len(releases) {
		return fail(ExitUsage, fmt.Sprintf("Não existe versão número %s. A lista vai de 1 a %d.", numArg, len(releases)))
	}
	rel := releases[n-1]
	if in := installedN(rel); in > 0 {
		a.ui.Warn(fmt.Sprintf("A %s %s já está instalada (número %d no list). Nada foi baixado.", rel.Vendor, rel.Version.String(), in),
			fmt.Sprintf("Para usar: jdkm update %d", in))
		return nil
	}

	// 3. Pasta de destino.
	dest := filepath.Join(a.l.DefaultBase(), rel.FolderName())
	if dirArg == "" {
		a.ui.Println()
		ans, ok := a.ask(fmt.Sprintf(" Instalar em [%s]: ", dest))
		if ok && ans != "" {
			dirArg = ans
		}
	}
	if dirArg != "" {
		dest = dirArg
	}
	dest, err = a.validateDest(dest, rel)
	if err != nil {
		return err
	}
	a.log.Printf("download: %s %s em %s", rel.Vendor, rel.Version.Full(), dest)

	// 4. Download com checksum.
	if err := os.MkdirAll(a.l.Cache, 0o755); err != nil {
		return err
	}
	zipPath := filepath.Join(a.l.Cache, safeFileName(rel.FileName))
	a.ui.Println()
	err = installer.Download(a.ctx, a.opt.HTTP, a.opt.Policy, rel.Link, zipPath, rel.SHA256, rel.SizeBytes,
		func(done, total int64) { a.ui.Bar("Baixando", done, total) })
	a.ui.Println()
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		a.log.Printf("download cancelado")
		return cancelled("Download cancelado. O arquivo parcial foi apagado e nada foi registrado.")
	case errors.Is(err, installer.ErrChecksum):
		a.log.Printf("checksum não bate: %s", rel.FileName)
		return fail(ExitIntegrity, "O checksum SHA-256 não bate com o publicado pela Adoptium.",
			"O arquivo foi apagado e nada foi instalado. Tente de novo mais tarde.")
	case errors.Is(err, netx.ErrHostNotAllowed):
		return fail(ExitIntegrity, "O download foi mandado para um endereço fora da lista oficial. Nada foi instalado.", err.Error())
	default:
		a.log.Printf("download falhou: %v", err)
		return fail(ExitNetwork, "O download falhou: "+err.Error(), "Confira a internet e tente de novo.")
	}
	a.ui.Printf(" %-11s checksum SHA-256 ... ok\n", "Conferindo")

	// 5. Extração (com UAC se for na pasta de programas).
	if err := a.extract(zipPath, rel, dest); err != nil {
		return err
	}
	_ = os.Remove(zipPath)

	// 6. Registro.
	r, err := jdkinfo.ReadRelease(dest)
	if err != nil {
		return fail(ExitError, "A JDK foi extraída, mas não consegui ler o arquivo release: "+err.Error())
	}
	j := &store.JDK{
		Vendor: r.Vendor(), Version: r.Version.String(), FullVersion: r.Version.Full(), Major: r.Version.Major,
		Arch: r.Arch(), Path: dest, Source: "installed", IsLTS: rel.IsLTS, Checksum: rel.SHA256,
		SizeBytes: safety.DirSize(a.p, dest),
	}
	if _, err := a.st.AddJDK(j); err != nil {
		return err
	}
	a.log.Printf("JDK registrada: %s", dest)
	desc := fmt.Sprintf("%s %s", j.Vendor, j.Version)

	// 7. Primeira configuração (seção 7 do plano).
	configured, err := a.env.IsConfigured()
	if err != nil {
		return err
	}
	items, _ = a.items()
	num := 0
	for _, it := range items {
		if layout.SamePath(it.JDK.Path, dest) {
			num = it.N
		}
	}
	if err := a.checkRuns(dest); err != nil {
		return fail(ExitError, "A "+desc+" foi instalada, mas não roda neste sistema. A JDK padrão não mudou.",
			err.Error())
	}
	if configured {
		a.ui.OK(desc+" instalada.", fmt.Sprintf("Para usar: jdkm update %d", num))
		return nil
	}
	take, err := a.askTakeOver()
	if err != nil {
		return err
	}
	if !take {
		a.ui.OK(desc + " instalada.")
		a.ui.Warn("O JAVA_HOME e o PATH ficaram como estavam. Pergunto de novo no primeiro update.", a.pasteHint(num)...)
		return nil
	}
	if err := a.activate(dest); err != nil {
		return err
	}
	if err := a.configureEnv(); err != nil {
		return err
	}
	a.ui.OK(desc + " instalada e definida como JDK padrão.")
	a.newWindowHint()
	return nil
}

// isCertError diz se a conexão falhou porque o sistema não tem o certificado
// da autoridade que assina o do servidor.
func isCertError(err error) bool {
	var unknown x509.UnknownAuthorityError
	var roots x509.SystemRootsError
	return errors.As(err, &unknown) || errors.As(err, &roots)
}

// cleanLeftovers apaga o que um download interrompido à força deixou: o
// arquivo pela metade no cache e a pasta .partial. Roda com a trava, então
// nenhum outro jdkm está usando esses arquivos.
func (a *App) cleanLeftovers() {
	entries, _ := os.ReadDir(a.l.Cache)
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".part") {
			_ = os.Remove(filepath.Join(a.l.Cache, e.Name()))
		}
	}
	if rp, err := a.p.IsReparsePoint(a.l.UserBase); err != nil || rp {
		return
	}
	entries, _ = os.ReadDir(a.l.UserBase)
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".partial") {
			dir := filepath.Join(a.l.UserBase, e.Name())
			a.log.Printf("apagando sobra de um download interrompido: %s", dir)
			_ = safety.RemoveTree(a.p, dir)
		}
	}
}

func safeFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteRune('_')
			continue
		}
		b.WriteRune(r)
	}
	if b.Len() == 0 {
		return "download"
	}
	return b.String()
}

// validateDest confere a pasta escolhida antes de baixar.
func (a *App) validateDest(dest string, rel catalog.Release) (string, error) {
	dest = strings.Trim(strings.TrimSpace(dest), `"`)
	if a.p.Traits().Unix && (dest == "~" || strings.HasPrefix(dest, "~/")) {
		// O terminal troca o ~ no comando, mas não no que se digita na pergunta.
		dest = filepath.Join(a.l.Profile, dest[1:])
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		return "", fail(ExitUsage, "Pasta inválida: "+dest)
	}
	dest = filepath.Clean(abs)
	if a.l.IsForbidden(dest) {
		return "", fail(ExitUsage, "Essa pasta é protegida e não pode receber uma JDK: "+dest,
			"Escolha uma subpasta, por exemplo "+filepath.Join(a.l.DefaultBase(), rel.FolderName()))
	}
	if local, err := a.p.IsLocalFixedDrive(dest); err != nil || !local {
		return "", fail(ExitUsage, a.tx.localDisk+dest)
	}
	if fi, err := os.Lstat(dest); err == nil {
		if !fi.IsDir() {
			return "", fail(ExitUsage, "Já existe um arquivo com esse nome: "+dest)
		}
		if rp, _ := a.p.IsReparsePoint(dest); rp {
			return "", fail(ExitUsage, "Esse caminho é um atalho, não uma pasta: "+dest)
		}
		if entries, _ := os.ReadDir(dest); len(entries) > 0 {
			return "", fail(ExitUsage, "A pasta já existe e não está vazia: "+dest, "Escolha outra pasta.")
		}
	}
	need := rel.SizeBytes * 3
	if free, err := a.p.FreeSpace(existingAncestor(dest)); err == nil && need > 0 && free < uint64(need) {
		return "", fail(ExitError, fmt.Sprintf("Falta espaço no disco: precisa de uns %s e há %s livres.",
			ui.HumanBytes(need), ui.HumanBytes(int64(free))))
	}
	if !a.l.NeedsAdmin(dest) {
		if err := checkWritable(existingAncestor(dest)); err != nil {
			return "", fail(ExitUsage, "Sem permissão para gravar em "+dest, err.Error())
		}
	}
	if a.l.BaseOf(dest) == "" || !layout.SamePath(filepath.Dir(dest), a.l.BaseOf(dest)) {
		a.ui.Warn("Essa pasta fica fora das pastas do jdkm. O uninstall não vai apagar essa JDK;",
			"ele só vai avisar que ela ficou.")
	}
	return dest, nil
}

func existingAncestor(p string) string {
	for d := p; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return d
		}
	}
}

func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".jdkm-write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// extract instala o zip em dest. Na pasta de programas, sem admin, chama o
// auxiliar de administrador (uma confirmação do UAC).
func (a *App) extract(zipPath string, rel catalog.Release, dest string) error {
	adminRootExisted := exists(a.l.AdminRoot)
	adminBaseExisted := exists(a.l.AdminBase)
	userBaseExisted := exists(a.l.UserBase)

	useHelper := a.l.NeedsAdmin(dest) && !a.p.IsElevated()
	if useHelper {
		if a.l.BaseOf(dest) != a.l.AdminBase || !layout.SamePath(filepath.Dir(dest), a.l.AdminBase) {
			return fail(ExitUsage, "Dentro da pasta de programas, o jdkm só instala em "+a.l.AdminBase,
				"Use a pasta sugerida ou uma pasta fora da pasta de programas.")
		}
		a.ui.Printf(" %s", ui.Dots("Extraindo (pede permissão de administrador)"))
		code, err := a.p.RunElevated(a.opt.Exe, []string{adminCommand, "install",
			"--zip", zipPath, "--sha256", rel.SHA256, "--dest", dest})
		if errors.Is(err, platform.ErrElevationDenied) {
			a.ui.Println("negado")
			return fail(ExitAdminDenied, "A permissão de administrador foi negada. Nada foi instalado.",
				"Para instalar sem administrador, use uma pasta sua:",
				"jdkm download --dir "+filepath.Join(a.l.UserBase, rel.FolderName()))
		}
		if err != nil {
			a.ui.Println("falhou")
			return fail(ExitError, "Não consegui iniciar o processo de administrador: "+err.Error())
		}
		switch code {
		case adminOK:
		case adminChecksum:
			a.ui.Println("falhou")
			return fail(ExitIntegrity, "O arquivo mudou depois do download (checksum não bate). Nada foi instalado.")
		case adminRefused:
			a.ui.Println("recusado")
			return fail(ExitError, "A pasta de destino não passou nas travas de segurança. Nada foi instalado.",
				"Detalhes no log em "+a.l.Logs)
		default:
			a.ui.Println("falhou")
			return fail(ExitError, "A extração falhou. Nada foi instalado.", "Detalhes no log em "+a.l.Logs)
		}
	} else {
		a.ui.Printf(" %s", ui.Dots("Extraindo"))
		if err := installArchive(a.ctx, a.p, a.l, zipPath, rel.SHA256, dest, false); err != nil {
			a.ui.Println("falhou")
			a.log.Printf("extração falhou: %v", err)
			if errors.Is(err, context.Canceled) {
				return cancelled("Cancelado. A pasta parcial foi apagada e nada foi registrado.")
			}
			if errors.Is(err, installer.ErrChecksum) {
				return fail(ExitIntegrity, "O arquivo mudou depois do download (checksum não bate). Nada foi instalado.")
			}
			return fail(ExitError, "A extração falhou: "+err.Error())
		}
	}
	a.ui.Println("ok")

	if !adminRootExisted && exists(a.l.AdminRoot) {
		_ = a.st.RecordChange(store.Change{Kind: store.ChangeDirCreated, Target: a.l.AdminRoot})
	}
	if !adminBaseExisted && exists(a.l.AdminBase) {
		_ = a.st.RecordChange(store.Change{Kind: store.ChangeDirCreated, Target: a.l.AdminBase})
	}
	if !userBaseExisted && exists(a.l.UserBase) {
		_ = a.st.RecordChange(store.Change{Kind: store.ChangeDirCreated, Target: a.l.UserBase})
	}
	return a.st.RecordChange(store.Change{Kind: store.ChangeJDKInstalled, Target: dest, NewValue: rel.Name})
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

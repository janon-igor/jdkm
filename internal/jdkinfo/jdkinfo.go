// Package jdkinfo lê o arquivo release de uma JDK e compara versões.
package jdkinfo

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"jdkm/internal/platform"
)

// Version é a versão de uma JDK (major.minor.security.patch+build).
type Version struct {
	Major, Minor, Security, Patch, Build int
}

var (
	reModern = regexp.MustCompile(`^(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:\.(\d+))?(?:[+-](?:b)?(\d+))?`)
	reLegacy = regexp.MustCompile(`^1\.(\d+)\.0(?:_(\d+))?(?:-b(\d+))?`)
)

// ParseVersion entende "21.0.5", "21.0.5+11", "1.8.0_432", "8u432".
func ParseVersion(s string) (Version, error) {
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if m := reLegacy.FindStringSubmatch(s); m != nil {
		v := Version{Major: atoi(m[1]), Security: atoi(m[2]), Build: atoi(m[3])}
		return v, nil
	}
	if i := strings.Index(s, "u"); i > 0 && !strings.Contains(s, ".") {
		maj, err1 := strconv.Atoi(s[:i])
		rest := s[i+1:]
		build := 0
		if j := strings.IndexAny(rest, "-+"); j >= 0 {
			build = atoi(strings.TrimLeft(rest[j+1:], "b"))
			rest = rest[:j]
		}
		sec, err2 := strconv.Atoi(rest)
		if err1 == nil && err2 == nil {
			return Version{Major: maj, Security: sec, Build: build}, nil
		}
	}
	m := reModern.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("versão inválida: %q", s)
	}
	return Version{Major: atoi(m[1]), Minor: atoi(m[2]), Security: atoi(m[3]), Patch: atoi(m[4]), Build: atoi(m[5])}, nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// String mostra a versão como o usuário conhece: "25.0.1", "8u432".
func (v Version) String() string {
	if v.Major <= 8 {
		if v.Security > 0 {
			return fmt.Sprintf("%du%d", v.Major, v.Security)
		}
		return strconv.Itoa(v.Major)
	}
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Security)
	if v.Patch > 0 {
		s += fmt.Sprintf(".%d", v.Patch)
	}
	return s
}

// Full inclui o build: "25.0.1+8".
func (v Version) Full() string {
	if v.Build > 0 {
		return fmt.Sprintf("%s+%d", v.String(), v.Build)
	}
	return v.String()
}

// Compare devolve -1, 0 ou 1. O build entra na comparação.
func (v Version) Compare(o Version) int {
	a := []int{v.Major, v.Minor, v.Security, v.Patch, v.Build}
	b := []int{o.Major, o.Minor, o.Security, o.Patch, o.Build}
	for i := range a {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

// SameRelease compara sem o build (é a mesma versão para o usuário).
func (v Version) SameRelease(o Version) bool {
	return v.Major == o.Major && v.Minor == o.Minor && v.Security == o.Security && v.Patch == o.Patch
}

// Release é o conteúdo útil do arquivo "release" de uma JDK.
type Release struct {
	JavaVersion    string
	FullVersion    string
	Implementor    string
	ImplementorVer string
	OSArch         string
	OSName         string // "Linux", "Windows"; vazio nas JDKs antigas
	Libc           string // "musl" ou "gnu"/"default"; vazio nas JDKs antigas
	Version        Version
}

// ReadRelease lê <jdk>/release.
func ReadRelease(jdkDir string) (*Release, error) {
	f, err := os.Open(filepath.Join(jdkDir, "release"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	vals := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		vals[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	r := &Release{
		JavaVersion:    vals["JAVA_VERSION"],
		FullVersion:    vals["JAVA_RUNTIME_VERSION"],
		Implementor:    vals["IMPLEMENTOR"],
		ImplementorVer: vals["IMPLEMENTOR_VERSION"],
		OSArch:         vals["OS_ARCH"],
		OSName:         vals["OS_NAME"],
		Libc:           vals["LIBC"],
	}
	if r.JavaVersion == "" {
		return nil, fmt.Errorf("arquivo release sem JAVA_VERSION em %s", jdkDir)
	}
	src := r.FullVersion
	if src == "" {
		src = r.JavaVersion
	}
	v, err := ParseVersion(src)
	if err != nil {
		v, err = ParseVersion(r.JavaVersion)
		if err != nil {
			return nil, err
		}
	}
	r.Version = v
	return r, nil
}

// CheckSystem confere se a JDK foi feita para este Linux. Só recusa o que o
// arquivo release afirma: JDKs antigas não dizem o sistema nem a biblioteca.
func (r *Release) CheckSystem(t platform.Traits) error {
	if !t.Unix {
		return nil
	}
	if r.OSName != "" && !strings.EqualFold(r.OSName, "Linux") {
		return fmt.Errorf("esta JDK é para %s, não para Linux", r.OSName)
	}
	if r.Libc == "" {
		return nil
	}
	musl := strings.EqualFold(r.Libc, "musl")
	switch {
	case musl && !t.Musl:
		return fmt.Errorf("esta JDK é para o Alpine (musl) e não roda neste Linux")
	case !musl && t.Musl:
		return fmt.Errorf("esta JDK é para Linux comum (glibc) e não roda no Alpine")
	}
	return nil
}

// Vendor devolve o nome curto do fornecedor.
func (r *Release) Vendor() string { return VendorName(r.Implementor) }

// Arch devolve x64, aarch64 ou x86.
func (r *Release) Arch() string { return ArchName(r.OSArch) }

// VendorName converte o IMPLEMENTOR do release no nome curto.
func VendorName(implementor string) string {
	i := strings.ToLower(implementor)
	switch {
	case strings.Contains(i, "adoptium"), strings.Contains(i, "temurin"):
		return "Temurin"
	case strings.Contains(i, "amazon"):
		return "Corretto"
	case strings.Contains(i, "azul"):
		return "Zulu"
	case strings.Contains(i, "bellsoft"):
		return "Liberica"
	case strings.Contains(i, "microsoft"):
		return "Microsoft"
	case strings.Contains(i, "oracle"):
		return "Oracle"
	case implementor == "":
		return "Desconhecido"
	}
	return implementor
}

// ArchName normaliza a arquitetura.
func ArchName(osArch string) string {
	switch strings.ToLower(osArch) {
	case "x86_64", "amd64", "x64":
		return "x64"
	case "aarch64", "arm64":
		return "aarch64"
	case "x86", "i386", "i586", "i686":
		return "x86"
	case "":
		return "?"
	}
	return osArch
}

// HasJava diz se a pasta tem o programa do Java (bin\java.exe no Windows,
// bin/java com permissão de execução no Linux).
func HasJava(jdkDir string, t platform.Traits) bool {
	fi, err := os.Stat(filepath.Join(jdkDir, "bin", t.JavaExe))
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	return !t.Unix || fi.Mode().Perm()&0o111 != 0
}

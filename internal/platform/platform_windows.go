//go:build windows

package platform

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// New devolve a implementação real do Windows.
func New() Platform { return &winPlatform{} }

type winPlatform struct{}

func (p *winPlatform) Name() string { return "windows" }

func (p *winPlatform) Traits() Traits { return WindowsTraits }

// knownFolder pergunta ao Windows pela pasta. Se falhar, usa a variável de
// ambiente equivalente.
func knownFolder(id *windows.KNOWNFOLDERID, envName string) (string, error) {
	path, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
	if err == nil && path != "" {
		return filepath.Clean(path), nil
	}
	if v := os.Getenv(envName); v != "" {
		return filepath.Clean(v), nil
	}
	if err == nil {
		err = errors.New("caminho vazio")
	}
	return "", fmt.Errorf("não foi possível ler a pasta %s do Windows: %w", envName, err)
}

func (p *winPlatform) ProgramFilesDir() (string, error) {
	return knownFolder(windows.FOLDERID_ProgramFiles, "ProgramFiles")
}

func (p *winPlatform) LocalAppDataDir() (string, error) {
	return knownFolder(windows.FOLDERID_LocalAppData, "LOCALAPPDATA")
}

func (p *winPlatform) UserProfileDir() (string, error) {
	return knownFolder(windows.FOLDERID_Profile, "USERPROFILE")
}

func (p *winPlatform) WindowsDir() (string, error) {
	return knownFolder(windows.FOLDERID_Windows, "SystemRoot")
}

// ---------------------------------------------------------------------------
// Junctions

const (
	reparseTagMountPoint = 0xA0000003
	reparseTagSymlink    = 0xA000000C
)

func openReparse(path string, access uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(p, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
}

// CreateJunction cria uma junction (mount point do NTFS). Não precisa de
// administrador nem do Modo Desenvolvedor.
func (p *winPlatform) CreateJunction(link, target string) error {
	target, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if filepath.VolumeName(target) == "" || strings.HasPrefix(target, `\\`) {
		return fmt.Errorf("junction só aponta para disco local: %s", target)
	}
	if err := os.Mkdir(link, 0o755); err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			_ = windows.RemoveDirectory(windows.StringToUTF16Ptr(link))
		}
	}()

	h, err := openReparse(link, windows.GENERIC_WRITE)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)

	subst := utf16.Encode([]rune(`\??\` + target))
	print := utf16.Encode([]rune(target))
	sLen := len(subst) * 2
	pLen := len(print) * 2
	pathBufLen := sLen + 2 + pLen + 2
	dataLen := 8 + pathBufLen
	buf := make([]byte, 8+dataLen)
	binary.LittleEndian.PutUint32(buf[0:], reparseTagMountPoint)
	binary.LittleEndian.PutUint16(buf[4:], uint16(dataLen))
	binary.LittleEndian.PutUint16(buf[8:], 0)
	binary.LittleEndian.PutUint16(buf[10:], uint16(sLen))
	binary.LittleEndian.PutUint16(buf[12:], uint16(sLen+2))
	binary.LittleEndian.PutUint16(buf[14:], uint16(pLen))
	off := 16
	for _, c := range subst {
		binary.LittleEndian.PutUint16(buf[off:], c)
		off += 2
	}
	off += 2 // NUL
	for _, c := range print {
		binary.LittleEndian.PutUint16(buf[off:], c)
		off += 2
	}

	var ret uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT,
		&buf[0], uint32(len(buf)), nil, 0, &ret, nil); err != nil {
		return fmt.Errorf("criar junction %s: %w", link, err)
	}
	ok = true
	return nil
}

// ReadJunction devolve o destino da junction (ou symlink).
func (p *winPlatform) ReadJunction(link string) (string, error) {
	isRP, err := p.IsReparsePoint(link)
	if err != nil {
		return "", err
	}
	if !isRP {
		return "", ErrNotJunction
	}
	h, err := openReparse(link, windows.GENERIC_READ)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)

	buf := make([]byte, windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)
	var n uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_GET_REPARSE_POINT,
		nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil {
		return "", err
	}
	return parseReparseBuffer(buf[:n])
}

func parseReparseBuffer(b []byte) (string, error) {
	if len(b) < 16 {
		return "", ErrNotJunction
	}
	tag := binary.LittleEndian.Uint32(b[0:])
	substOff := int(binary.LittleEndian.Uint16(b[8:]))
	substLen := int(binary.LittleEndian.Uint16(b[10:]))
	printOff := int(binary.LittleEndian.Uint16(b[12:]))
	printLen := int(binary.LittleEndian.Uint16(b[14:]))
	var pathBuf []byte
	switch tag {
	case reparseTagMountPoint:
		pathBuf = b[16:]
	case reparseTagSymlink:
		if len(b) < 20 {
			return "", ErrNotJunction
		}
		pathBuf = b[20:]
	default:
		return "", ErrNotJunction
	}
	read := func(off, l int) string {
		if off < 0 || l <= 0 || off+l > len(pathBuf) {
			return ""
		}
		u := make([]uint16, l/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(pathBuf[off+2*i:])
		}
		return string(utf16.Decode(u))
	}
	if s := read(printOff, printLen); s != "" {
		return filepath.Clean(s), nil
	}
	s := read(substOff, substLen)
	s = strings.TrimPrefix(s, `\??\`)
	if s == "" {
		return "", ErrNotJunction
	}
	return filepath.Clean(s), nil
}

func (p *winPlatform) IsReparsePoint(path string) (bool, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	attrs, err := windows.GetFileAttributes(ptr)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return false, &os.PathError{Op: "stat", Path: path, Err: os.ErrNotExist}
		}
		return false, err
	}
	return attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
}

func (p *winPlatform) RemoveLink(path string) error {
	isRP, err := p.IsReparsePoint(path)
	if err != nil {
		return err
	}
	if !isRP {
		return ErrNotJunction
	}
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	attrs, _ := windows.GetFileAttributes(ptr)
	if attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		// RemoveDirectory numa junction apaga só a junction.
		return windows.RemoveDirectory(ptr)
	}
	return windows.DeleteFile(ptr)
}

// ---------------------------------------------------------------------------
// Variáveis de ambiente no registro

const systemEnvKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`

func envKey(scope Scope, access uint32) (registry.Key, error) {
	if scope == System {
		return registry.OpenKey(registry.LOCAL_MACHINE, systemEnvKey, access)
	}
	return registry.OpenKey(registry.CURRENT_USER, `Environment`, access)
}

func (p *winPlatform) GetEnv(scope Scope, name string) (EnvValue, error) {
	k, err := envKey(scope, registry.QUERY_VALUE)
	if err != nil {
		return EnvValue{}, err
	}
	defer k.Close()
	val, typ, err := k.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return EnvValue{}, nil
	}
	if err != nil {
		return EnvValue{}, err
	}
	return EnvValue{Exists: true, Value: val, Expand: typ == registry.EXPAND_SZ}, nil
}

func (p *winPlatform) SetEnv(scope Scope, name string, v EnvValue) error {
	k, err := envKey(scope, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if v.Expand {
		return k.SetExpandStringValue(name, v.Value)
	}
	return k.SetStringValue(name, v.Value)
}

func (p *winPlatform) DeleteEnv(scope Scope, name string) error {
	k, err := envKey(scope, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	err = k.DeleteValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeout = user32.NewProc("SendMessageTimeoutW")
	shell32                = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteEx     = shell32.NewProc("ShellExecuteExW")
)

// BroadcastEnvChange avisa o Explorer e os programas abertos que as
// variáveis mudaram (WM_SETTINGCHANGE), sem reiniciar.
func (p *winPlatform) BroadcastEnvChange() error {
	const (
		hwndBroadcast    = 0xffff
		wmSettingChange  = 0x001A
		smtoAbortIfHung  = 0x0002
		timeoutMillisecs = 5000
	)
	env, _ := windows.UTF16PtrFromString("Environment")
	var result uintptr
	r, _, err := procSendMessageTimeout.Call(hwndBroadcast, wmSettingChange, 0,
		uintptr(unsafe.Pointer(env)), smtoAbortIfHung, timeoutMillisecs,
		uintptr(unsafe.Pointer(&result)))
	if r == 0 {
		return fmt.Errorf("WM_SETTINGCHANGE: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Elevação

func (p *winPlatform) IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

type shellExecuteInfo struct {
	cbSize         uint32
	fMask          uint32
	hwnd           windows.Handle
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       windows.Handle
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      windows.Handle
	dwHotKey       uint32
	hIconOrMonitor windows.Handle
	hProcess       windows.Handle
}

// RunElevated pede o UAC e roda o executável (caminho completo) como
// administrador, escondido, esperando o fim.
func (p *winPlatform) RunElevated(exe string, args []string) (int, error) {
	if !filepath.IsAbs(exe) {
		return -1, fmt.Errorf("caminho do executável precisa ser completo: %s", exe)
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = syscall.EscapeArg(a)
	}
	const (
		seeMaskNoCloseProcess = 0x00000040
		seeMaskNoAsync        = 0x00000100
		swHide                = 0
	)
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return -1, err
	}
	params, err := windows.UTF16PtrFromString(strings.Join(quoted, " "))
	if err != nil {
		return -1, err
	}
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(exe))
	info := shellExecuteInfo{
		fMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: params,
		lpDirectory:  dir,
		nShow:        swHide,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, callErr := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return -1, ErrElevationDenied
		}
		return -1, fmt.Errorf("ShellExecuteEx: %w", callErr)
	}
	if info.hProcess == 0 {
		return -1, errors.New("o processo de administrador não iniciou")
	}
	defer windows.CloseHandle(info.hProcess)
	if _, err := windows.WaitForSingleObject(info.hProcess, windows.INFINITE); err != nil {
		return -1, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.hProcess, &code); err != nil {
		return -1, err
	}
	return int(code), nil
}

// ---------------------------------------------------------------------------
// Disco

func volumeRoot(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	vol := filepath.VolumeName(abs)
	if vol == "" {
		return "", fmt.Errorf("caminho sem disco: %s", path)
	}
	return vol + `\`, nil
}

func (p *winPlatform) IsLocalFixedDrive(path string) (bool, error) {
	root, err := volumeRoot(path)
	if err != nil {
		return false, err
	}
	if strings.HasPrefix(root, `\\`) {
		return false, nil // caminho de rede (UNC)
	}
	ptr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return false, err
	}
	return windows.GetDriveType(ptr) == windows.DRIVE_FIXED, nil
}

func (p *winPlatform) FreeSpace(path string) (uint64, error) {
	root, err := volumeRoot(path)
	if err != nil {
		return 0, err
	}
	ptr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, err
	}
	var free, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &free, &total, &totalFree); err != nil {
		return 0, err
	}
	return free, nil
}

// ---------------------------------------------------------------------------
// Arquivos

type handleCloser struct{ h windows.Handle }

func (c *handleCloser) Close() error {
	if c.h == 0 {
		return nil
	}
	err := windows.CloseHandle(c.h)
	c.h = 0
	return err
}

// LockFile abre o arquivo sem compartilhamento: enquanto ele estiver aberto,
// nenhum outro processo consegue abrir. O Windows libera sozinho se o
// processo morrer.
func (p *winPlatform) LockFile(path string) (io.Closer, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
		windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return &handleCloser{h: h}, nil
}

func (p *winPlatform) OpenDenyWrite(path string) (*os.File, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// ---------------------------------------------------------------------------
// Console

func (p *winPlatform) SetupConsole() bool {
	_ = windows.SetConsoleOutputCP(65001)
	_ = windows.SetConsoleCP(65001)
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	h := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return false // saída redirecionada para arquivo ou pipe
	}
	if err := windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return false
	}
	return true
}

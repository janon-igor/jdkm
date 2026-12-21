package installer

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"jdkm/internal/netx"
)

type entry struct {
	name    string
	body    string
	symlink bool
}

func makeZip(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.symlink {
			h.SetMode(os.ModeSymlink | 0o777)
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(e.body))
	}
	w.Close()
	return buf.Bytes()
}

func extract(t *testing.T, data []byte, lim Limits) (string, error) {
	dest := filepath.Join(t.TempDir(), "out")
	err := ExtractZip(context.Background(), bytes.NewReader(data), int64(len(data)), dest, lim)
	return dest, err
}

func TestExtractStripsTopDir(t *testing.T) {
	data := makeZip(t, []entry{
		{name: "jdk-21.0.5+11/"},
		{name: "jdk-21.0.5+11/release", body: "JAVA_VERSION=\"21.0.5\""},
		{name: "jdk-21.0.5+11/bin/java.exe", body: "x"},
	})
	dest, err := extract(t, data, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"release", filepath.Join("bin", "java.exe")} {
		if _, err := os.Stat(filepath.Join(dest, f)); err != nil {
			t.Errorf("faltou %s: %v", f, err)
		}
	}
}

func TestExtractRejectsZipSlip(t *testing.T) {
	bad := [][]entry{
		{{name: "../evil.txt", body: "x"}},
		{{name: "jdk/../../evil.txt", body: "x"}},
		{{name: `jdk\..\..\evil.txt`, body: "x"}},
		{{name: "/etc/evil", body: "x"}},
		{{name: `C:\Windows\evil.dll`, body: "x"}},
		{{name: "C:evil", body: "x"}},
		{{name: "jdk/link", body: "/etc/passwd", symlink: true}},
		{{name: "jdk/a.txt", body: "1"}, {name: "jdk/A.TXT", body: "2"}},
		{{name: "jdk/evil. ", body: "x"}},
	}
	for i, entries := range bad {
		dest, err := extract(t, makeZip(t, entries), DefaultLimits)
		if !errors.Is(err, ErrUnsafeZip) {
			t.Errorf("caso %d: esperava ErrUnsafeZip, veio %v", i, err)
		}
		if _, statErr := os.Stat(dest); statErr == nil {
			t.Errorf("caso %d: a pasta parcial ficou", i)
		}
	}
}

func TestExtractSizeLimits(t *testing.T) {
	big := bytes.Repeat([]byte("a"), 4096)
	data := makeZip(t, []entry{{name: "jdk/a", body: string(big)}, {name: "jdk/b", body: string(big)}})
	if _, err := extract(t, data, Limits{MaxTotalBytes: 5000, MaxEntries: 10}); !errors.Is(err, ErrUnsafeZip) {
		t.Errorf("limite de tamanho: %v", err)
	}
	if _, err := extract(t, data, Limits{MaxTotalBytes: 1 << 20, MaxEntries: 1}); !errors.Is(err, ErrUnsafeZip) {
		t.Errorf("limite de entradas: %v", err)
	}
}

func TestExtractRefusesExistingDest(t *testing.T) {
	data := makeZip(t, []entry{{name: "jdk/a", body: "x"}})
	dest := t.TempDir()
	if err := ExtractZip(context.Background(), bytes.NewReader(data), int64(len(data)), dest, DefaultLimits); err == nil {
		t.Error("deveria recusar destino existente")
	}
}

func testPolicy(srv *httptest.Server) netx.Policy {
	u, _ := url.Parse(srv.URL)
	return netx.Policy{AllowedHosts: []string{u.Hostname()}, AllowHTTP: true}
}

func TestDownloadChecksum(t *testing.T) {
	body := []byte("conteudo do zip")
	sum := sha256.Sum256(body)
	good := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	pol := testPolicy(srv)
	client := netx.Client(pol, nil)
	dir := t.TempDir()

	dest := filepath.Join(dir, "a.zip")
	if err := Download(context.Background(), client, pol, srv.URL+"/a.zip", dest, good, int64(len(body)), nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); !bytes.Equal(b, body) {
		t.Error("conteúdo errado")
	}

	bad := filepath.Join(dir, "b.zip")
	wrong := hex.EncodeToString(make([]byte, 32))
	err := Download(context.Background(), client, pol, srv.URL+"/b.zip", bad, wrong, int64(len(body)), nil)
	if !errors.Is(err, ErrChecksum) {
		t.Fatalf("esperava ErrChecksum, veio %v", err)
	}
	for _, f := range []string{bad, bad + ".part"} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("ficou arquivo depois do checksum errado: %s", f)
		}
	}
}

func TestDownloadCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		w.Write(make([]byte, 1000))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	pol := testPolicy(srv)
	ctx, cancel := context.WithCancel(context.Background())
	dest := filepath.Join(t.TempDir(), "c.zip")
	err := Download(ctx, netx.Client(pol, nil), pol, srv.URL+"/c.zip", dest, hex.EncodeToString(make([]byte, 32)), 1000000,
		func(done, total int64) {
			if done >= 1000 {
				cancel()
			}
		})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("esperava cancelamento, veio %v", err)
	}
	if _, err := os.Stat(dest + ".part"); err == nil {
		t.Error("arquivo parcial ficou depois do Ctrl+C")
	}
}

func TestRedirectToOtherDomainRefused(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Redireciona para "localhost", que não está na lista (só 127.0.0.1).
		u, _ := url.Parse(other.URL)
		http.Redirect(w, r, "http://localhost:"+u.Port()+"/x", http.StatusFound)
	}))
	defer srv.Close()
	pol := testPolicy(srv)
	err := Download(context.Background(), netx.Client(pol, nil), pol, srv.URL+"/a", filepath.Join(t.TempDir(), "a"),
		hex.EncodeToString(make([]byte, 32)), 1, nil)
	if !errors.Is(err, netx.ErrHostNotAllowed) {
		t.Fatalf("esperava recusa do redirecionamento, veio %v", err)
	}
}

func TestPolicy(t *testing.T) {
	p := netx.Policy{AllowedHosts: netx.DefaultAllowedHosts}
	ok := []string{"https://api.adoptium.net/v3/x", "https://github.com/adoptium/x.zip", "https://objects.githubusercontent.com/a"}
	bad := []string{"http://api.adoptium.net/v3", "https://evil.com/x", "https://api.adoptium.net.evil.com/x",
		"https://user:pw@github.com/x", "ftp://github.com/x"}
	for _, u := range ok {
		if err := p.Check(u); err != nil {
			t.Errorf("%s deveria passar: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := p.Check(u); err == nil {
			t.Errorf("%s deveria ser recusado", u)
		}
	}
}

func TestMarker(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadMarker(dir); err == nil {
		t.Error("sem marcador deveria falhar")
	}
	if err := WriteMarker(dir, "21.0.5+11", "abc"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadMarker(dir); err != nil {
		t.Error(err)
	}
	if err := WriteMarker(dir, "x", "y"); err == nil {
		t.Error("não deveria sobrescrever o marcador")
	}
	os.WriteFile(filepath.Join(t.TempDir(), ".jdkm"), []byte(`{"installed_by":"outro"}`), 0o644)
}

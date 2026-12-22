package installer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type tarEntry struct {
	name, body, link string
	typ              byte
	mode             int64
}

func makeTarGz(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := tar.NewWriter(gz)
	for _, e := range entries {
		if e.typ == 0 {
			e.typ = tar.TypeReg
		}
		if e.mode == 0 {
			e.mode = 0o644
		}
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Linkname: e.link, Mode: e.mode}
		if e.typ == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			w.Write([]byte(e.body))
		}
	}
	w.Close()
	gz.Close()
	return buf.Bytes()
}

func extractTar(t *testing.T, data []byte, lim Limits) (string, error) {
	dest := filepath.Join(t.TempDir(), "out")
	return dest, ExtractTarGz(context.Background(), bytes.NewReader(data), dest, lim)
}

func TestTarGzKeepsExecAndLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissão de execução e links simbólicos são do Linux")
	}
	data := makeTarGz(t, []tarEntry{
		{name: "./jdk-21.0.5+11/", typ: tar.TypeDir, mode: 0o755},
		{name: "jdk-21.0.5+11/release", body: "x"},
		{name: "jdk-21.0.5+11/bin/java", body: "x", mode: 0o755},
		{name: "jdk-21.0.5+11/lib/jspawnhelper", body: "x", mode: 0o4777},
		{name: "jdk-21.0.5+11/legal/java.sql/LICENSE", typ: tar.TypeSymlink, link: "../java.base/LICENSE"},
		{name: "jdk-21.0.5+11/legal/java.base/LICENSE", body: "licença"},
	})
	dest, err := extractTar(t, data, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{"release": 0o644, "bin/java": 0o755, "lib/jspawnhelper": 0o755} {
		fi, err := os.Stat(filepath.Join(dest, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode() & (os.ModePerm | os.ModeSetuid); got&^0o022 != want&^0o022 || got&0o022 != 0 {
			t.Errorf("%s: modo %v, quer %v", name, got, want)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dest, "legal/java.sql/LICENSE")); err != nil || string(b) != "licença" {
		t.Errorf("link não funciona: %q %v", b, err)
	}
}

func TestTarGzRejects(t *testing.T) {
	link := func(name, to string) tarEntry { return tarEntry{name: name, typ: tar.TypeSymlink, link: to} }
	ok := tarEntry{name: "jdk/bin/java", body: "x", mode: 0o755}
	bad := map[string][]tarEntry{
		"sai com ..":              {{name: "../evil", body: "x"}},
		".. no meio":              {{name: "jdk/../../evil", body: "x"}},
		"caminho absoluto":        {{name: "/etc/evil", body: "x"}},
		"barra invertida":         {{name: `jdk\evil`, body: "x"}},
		"duas pastas de topo":     {ok, {name: "outra/a", body: "x"}},
		"arquivo no topo":         {{name: "solto", body: "x"}},
		"entrada repetida":        {ok, ok},
		"link absoluto":           {ok, link("jdk/l", "/etc/passwd")},
		"link para fora":          {ok, link("jdk/l", "../../etc/passwd")},
		"link para a pasta acima": {ok, link("jdk/l", "..")},
		"link vazio":              {ok, link("jdk/l", "nao-existe")},
		"link para si mesmo":      {ok, link("jdk/l", "l")},
		"corrente que sai": {{name: "jdk/p/q/a", body: "x"},
			link("jdk/p/q/up", "../.."), link("jdk/z", "p/q/up/../../x")},
		"arquivo através de link": {ok, link("jdk/d", "bin"), {name: "jdk/d/java2", body: "x"}},
		"arquivo e depois link":   {ok, {name: "jdk/d/a", body: "x"}, link("jdk/d", "bin")},
		"link físico":             {ok, {name: "jdk/h", typ: tar.TypeLink, link: "jdk/bin/java"}},
		"dispositivo":             {ok, {name: "jdk/dev", typ: tar.TypeChar}},
		"fifo":                    {ok, {name: "jdk/fifo", typ: tar.TypeFifo}},
		"vazio":                   {},
	}
	for name, entries := range bad {
		dest, err := extractTar(t, makeTarGz(t, entries), DefaultLimits)
		if !errors.Is(err, ErrUnsafeTar) {
			t.Errorf("%s: esperava ErrUnsafeTar, veio %v", name, err)
		}
		if _, statErr := os.Lstat(dest); statErr == nil {
			t.Errorf("%s: a pasta parcial ficou", name)
		}
	}
	if _, err := extractTar(t, []byte("isto não é gzip"), DefaultLimits); !errors.Is(err, ErrUnsafeTar) {
		t.Errorf("arquivo que não é gzip: %v", err)
	}
	full := makeTarGz(t, []tarEntry{{name: "jdk/a", body: strings.Repeat("a", 1<<16)}})
	if _, err := extractTar(t, full[:len(full)/2], DefaultLimits); !errors.Is(err, ErrUnsafeTar) {
		t.Errorf("arquivo cortado: %v", err)
	}
}

func TestTarGzLimits(t *testing.T) {
	big := strings.Repeat("a", 4096)
	data := makeTarGz(t, []tarEntry{{name: "jdk/a", body: big}, {name: "jdk/b", body: big}})
	if _, err := extractTar(t, data, Limits{MaxTotalBytes: 5000, MaxEntries: 10}); !errors.Is(err, ErrUnsafeTar) {
		t.Errorf("limite de tamanho: %v", err)
	}
	if _, err := extractTar(t, data, Limits{MaxTotalBytes: 1 << 20, MaxEntries: 1}); !errors.Is(err, ErrUnsafeTar) {
		t.Errorf("limite de entradas: %v", err)
	}
	if _, err := extractTar(t, data, Limits{MaxTotalBytes: 8192, MaxEntries: 2}); err != nil {
		t.Errorf("exatamente no limite deveria passar: %v", err)
	}
}

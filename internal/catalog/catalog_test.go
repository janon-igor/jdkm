package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"jdkm/internal/netx"
)

func TestListParsesAndSorts(t *testing.T) {
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v3/info/available_releases":
			w.Write([]byte(`{"available_releases":[8,17,21,22],"available_lts_releases":[8,17,21]}`))
		case strings.HasPrefix(r.URL.Path, "/v3/assets/latest/"):
			if r.URL.Query().Get("os") != "windows" || r.URL.Query().Get("image_type") != "jdk" {
				t.Errorf("consulta errada: %s", r.URL.RawQuery)
			}
			major := strings.Split(strings.TrimPrefix(r.URL.Path, "/v3/assets/latest/"), "/")[0]
			link := srvURL + "/dl/" + major + ".zip"
			name := "OpenJDK" + major + ".zip"
			if major == "22" {
				// Só .msi: deve ser ignorada.
				name = "OpenJDK22.msi"
			}
			minor, sec := 0, 5
			if major == "8" {
				sec = 432
			}
			json.NewEncoder(w).Encode([]any{map[string]any{
				"binary": map[string]any{"architecture": "x64", "image_type": "jdk", "os": "windows",
					"package": map[string]any{"checksum": strings.Repeat("a", 64), "link": link, "name": name, "size": 10}},
				"release_name": "jdk-" + major,
				"version":      map[string]any{"major": atoi(major), "minor": minor, "security": sec, "build": 1},
			}})
		}
	}))
	defer srv.Close()
	srvURL = srv.URL
	u, _ := url.Parse(srv.URL)
	pol := netx.Policy{AllowedHosts: []string{u.Hostname()}, AllowHTTP: true}
	c := &Client{BaseURL: srv.URL + "/v3", HTTP: netx.Client(pol, nil), Policy: pol, Arch: "x64", OS: "windows", Ext: ".zip"}
	rels, err := c.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rels {
		got = append(got, r.Version.String())
	}
	if strings.Join(got, ",") != "21.0.5,17.0.5,8u432" {
		t.Errorf("ordem errada: %v", got)
	}
	if !rels[0].IsLTS || rels[0].FolderName() != "temurin-21.0.5" {
		t.Errorf("release errada: %+v", rels[0])
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func TestListNetworkError(t *testing.T) {
	pol := netx.Policy{AllowedHosts: []string{"127.0.0.1"}, AllowHTTP: true}
	c := &Client{BaseURL: "http://127.0.0.1:1/v3", HTTP: netx.Client(pol, nil), Policy: pol, Arch: "x64", OS: "windows", Ext: ".zip"}
	if _, err := c.List(context.Background()); !errors.Is(err, ErrNetwork) {
		t.Errorf("esperava ErrNetwork, veio %v", err)
	}
	c.BaseURL = "https://evil.example/v3"
	if _, err := c.List(context.Background()); !errors.Is(err, netx.ErrHostNotAllowed) {
		t.Errorf("esperava recusa do domínio, veio %v", err)
	}
}

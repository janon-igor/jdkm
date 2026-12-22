// Package catalog consulta as versões da Eclipse Temurin na API da
// Adoptium (versão 1: só Temurin).
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"

	"jdkm/internal/jdkinfo"
	"jdkm/internal/netx"
)

// DefaultBaseURL é a API oficial da Adoptium.
const DefaultBaseURL = "https://api.adoptium.net/v3"

// Release é uma versão disponível para baixar.
type Release struct {
	Vendor    string
	Version   jdkinfo.Version
	Name      string // ex.: jdk-21.0.5+11
	IsLTS     bool
	Arch      string
	FileName  string
	Link      string
	SHA256    string
	SigLink   string
	SizeBytes int64
}

// FolderName é o nome da subpasta da JDK: temurin-21.0.5.
func (r Release) FolderName() string {
	return strings.ToLower(r.Vendor) + "-" + r.Version.String()
}

// Client consulta a API.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Policy  netx.Policy
	Arch    string // x64 ou aarch64
	OS      string // nome do sistema na API: windows, linux ou alpine-linux
	Ext     string // final do arquivo escolhido: .zip ou .tar.gz
}

// ErrNetwork marca falhas de conexão ou servidor fora do ar.
var ErrNetwork = errors.New("sem conexão com o servidor")

type availableReleases struct {
	AvailableLTS []int `json:"available_lts_releases"`
	Available    []int `json:"available_releases"`
}

type asset struct {
	Binary struct {
		Architecture string `json:"architecture"`
		ImageType    string `json:"image_type"`
		OS           string `json:"os"`
		Package      struct {
			Checksum      string `json:"checksum"`
			Link          string `json:"link"`
			Name          string `json:"name"`
			SignatureLink string `json:"signature_link"`
			Size          int64  `json:"size"`
		} `json:"package"`
	} `json:"binary"`
	ReleaseName string `json:"release_name"`
	Version     struct {
		Build    int `json:"build"`
		Major    int `json:"major"`
		Minor    int `json:"minor"`
		Security int `json:"security"`
		Patch    int `json:"patch"`
	} `json:"version"`
}

func (c *Client) getJSON(ctx context.Context, u string, v any) error {
	if err := c.Policy.Check(u); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, netx.APITimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "jdkm")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, netx.ErrHostNotAllowed) || ctx.Err() == context.Canceled {
			return err
		}
		return fmt.Errorf("%w: %w", ErrNetwork, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: a API respondeu %s", ErrNetwork, resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(v)
}

var errNotFound = errors.New("não encontrado")

// List devolve a versão mais recente de cada linha (25, 24, ... 8) para
// o sistema e a arquitetura do cliente, da mais nova para a mais velha.
func (c *Client) List(ctx context.Context) ([]Release, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	var av availableReleases
	if err := c.getJSON(ctx, base+"/info/available_releases", &av); err != nil {
		return nil, err
	}
	lts := map[int]bool{}
	for _, v := range av.AvailableLTS {
		lts[v] = true
	}

	type result struct {
		rel *Release
		err error
	}
	results := make([]result, len(av.Available))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, major := range av.Available {
		wg.Add(1)
		go func(i, major int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			r, err := c.latest(ctx, base, major, lts[major])
			results[i] = result{r, err}
		}(i, major)
	}
	wg.Wait()

	var out []Release
	for _, r := range results {
		if r.err != nil {
			if errors.Is(r.err, errNotFound) {
				continue
			}
			return nil, r.err
		}
		if r.rel != nil {
			out = append(out, *r.rel)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version.Compare(out[j].Version) > 0 })
	return out, nil
}

func (c *Client) latest(ctx context.Context, base string, major int, isLTS bool) (*Release, error) {
	q := url.Values{}
	q.Set("architecture", c.Arch)
	q.Set("image_type", "jdk")
	q.Set("os", c.OS)
	q.Set("vendor", "eclipse")
	u := fmt.Sprintf("%s/assets/latest/%d/hotspot?%s", base, major, q.Encode())
	var assets []asset
	if err := c.getJSON(ctx, u, &assets); err != nil {
		return nil, err
	}
	for _, a := range assets {
		p := a.Binary.Package
		if a.Binary.ImageType != "jdk" || a.Binary.OS != c.OS || !strings.HasSuffix(strings.ToLower(p.Name), c.Ext) {
			continue
		}
		if len(p.Checksum) != 64 || p.Link == "" {
			continue
		}
		if err := c.Policy.Check(p.Link); err != nil {
			continue
		}
		v := jdkinfo.Version{Major: a.Version.Major, Minor: a.Version.Minor, Security: a.Version.Security,
			Patch: a.Version.Patch, Build: a.Version.Build}
		return &Release{
			Vendor:    "Temurin",
			Version:   v,
			Name:      a.ReleaseName,
			IsLTS:     isLTS,
			Arch:      jdkinfo.ArchName(a.Binary.Architecture),
			FileName:  p.Name,
			Link:      p.Link,
			SHA256:    strings.ToLower(p.Checksum),
			SigLink:   p.SignatureLink,
			SizeBytes: p.Size,
		}, nil
	}
	return nil, errNotFound
}

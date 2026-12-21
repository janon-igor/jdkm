// Package netx cria o cliente HTTP do jdkm: só HTTPS, certificado sempre
// conferido e redirecionamento só para domínios da lista.
package netx

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultAllowedHosts são os endereços oficiais da Adoptium e do GitHub,
// para onde a Adoptium manda os downloads.
var DefaultAllowedHosts = []string{
	"api.adoptium.net",
	"github.com",
	"objects.githubusercontent.com",
	"release-assets.githubusercontent.com",
}

// ErrHostNotAllowed é devolvido quando um endereço está fora da lista.
var ErrHostNotAllowed = errors.New("endereço fora da lista de servidores oficiais")

// Policy define o que o cliente aceita.
type Policy struct {
	AllowedHosts []string
	// AllowHTTP só existe para testes com servidor local.
	AllowHTTP bool
}

// Check confere se a URL é permitida.
func (p Policy) Check(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "https" && !(p.AllowHTTP && u.Scheme == "http") {
		return fmt.Errorf("%w: só HTTPS é aceito (%s)", ErrHostNotAllowed, u.Redacted())
	}
	if u.User != nil {
		return fmt.Errorf("%w: endereço com usuário", ErrHostNotAllowed)
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range p.AllowedHosts {
		if host == strings.ToLower(h) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrHostNotAllowed, host)
}

// Client cria um cliente HTTP com a política. A verificação de
// certificado fica ligada (é o padrão do Go e nunca é desligada aqui).
// Usa o proxy das variáveis HTTPS_PROXY / HTTP_PROXY, se existirem.
func Client(p Policy, base http.RoundTripper) *http.Client {
	if base == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = http.ProxyFromEnvironment
		base = t
	}
	return &http.Client{
		Transport: base,
		Timeout:   0, // downloads grandes; o contexto controla o cancelamento
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("redirecionamentos demais")
			}
			return p.Check(req.URL.String())
		},
	}
}

// APITimeout é o tempo máximo das consultas pequenas à API.
const APITimeout = 30 * time.Second

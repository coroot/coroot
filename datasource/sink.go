package datasource

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coroot/coroot/utils"
)

const ApiKeyHeader = "X-Api-Key" //nolint:gosec

var (
	secureClient = &http.Client{Transport: &http.Transport{
		TLSHandshakeTimeout: 10 * time.Second,
	}}
	insecureClient = &http.Client{Transport: &http.Transport{
		TLSHandshakeTimeout: 10 * time.Second,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
	}}
	strippedHeaders = []string{ApiKeyHeader}
)

type Endpoint struct {
	Url           string
	BasicAuth     *utils.BasicAuth
	TlsSkipVerify bool
	Headers       []utils.Header
	ExtraLabels   map[string]string
}

func (e *Endpoint) Post(ctx context.Context, path, rawQuery string, agentHeader http.Header, body io.Reader) (*http.Response, error) {
	u, err := url.Parse(e.Url)
	if err != nil {
		return nil, err
	}
	if path != "" {
		u = u.JoinPath(path)
	}
	if rawQuery != "" {
		u.RawQuery = strings.TrimPrefix(u.RawQuery+"&"+rawQuery, "&")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header = agentHeader.Clone()
	if req.Header == nil {
		req.Header = http.Header{}
	}
	for _, h := range strippedHeaders {
		req.Header.Del(h)
	}
	for _, h := range e.Headers {
		req.Header.Del(h.Key)
	}
	for _, h := range e.Headers {
		req.Header.Add(h.Key, h.Value)
	}
	if e.BasicAuth != nil {
		req.SetBasicAuth(e.BasicAuth.User, e.BasicAuth.Password)
	}
	res, err := httpClient(e.TlsSkipVerify).Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", u.Redacted(), err)
	}
	return res, nil
}

func httpClient(tlsSkipVerify bool) *http.Client {
	if tlsSkipVerify {
		return insecureClient
	}
	return secureClient
}

func joinUrl(base, path string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	return u.JoinPath(path).String()
}

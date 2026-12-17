package datasource

import (
	"net"
	"net/url"

	"github.com/coroot/coroot/ch"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/prom"
	"github.com/coroot/coroot/utils"
)

type remoteCoroot struct {
	project *db.Project
	cfg     *db.RemoteCoroot
}

func (ds *remoteCoroot) Info() Info {
	return Info{Project: ds.project.Name, Type: db.DataSourceRemoteCoroot, Global: true, Remote: ds.cfg.Url, Configured: true, RefreshInterval: ds.cfg.MetricResolution, RefreshIntervalGlobal: true}
}

func (ds *remoteCoroot) headers() []utils.Header {
	return []utils.Header{{Key: ApiKeyHeader, Value: ds.cfg.ApiKey}}
}

func (ds *remoteCoroot) Metrics() (prom.Client, error) {
	return prom.NewClient(&db.IntegrationPrometheus{
		Global:          true,
		Url:             ds.cfg.Url,
		RefreshInterval: ds.cfg.MetricResolution,
		TlsSkipVerify:   ds.cfg.TlsSkipVerify,
		CustomHeaders:   ds.headers(),
	})
}

func (ds *remoteCoroot) Reader() (Reader, error) {
	return clickHouseReader(remoteClickHouseConfig(ds.cfg), ds.project)
}

func (ds *remoteCoroot) Sink() Sink            { return Sink{} }
func (ds *remoteCoroot) Members() []DataSource { return nil }

func remoteClickHouseConfig(rc *db.RemoteCoroot) *db.IntegrationClickhouse {
	u, _ := url.Parse(rc.Url)
	host, port, _ := net.SplitHostPort(u.Host)
	if host == "" {
		host = u.Host
	}
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return &db.IntegrationClickhouse{
		Global:        true,
		Protocol:      ch.ProtocolCoroot,
		Addr:          net.JoinHostPort(host, port),
		Auth:          utils.BasicAuth{User: "default", Password: rc.ApiKey},
		Database:      "default",
		TlsEnable:     u.Scheme == "https",
		TlsSkipVerify: rc.TlsSkipVerify,
	}
}

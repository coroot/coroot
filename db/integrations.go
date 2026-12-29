package db

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/coroot/utils"
)

func boolValue(b *bool) bool {
	return b != nil && *b
}

type IntegrationType string

const (
	IntegrationTypePrometheus  IntegrationType = "prometheus"
	IntegrationTypeClickhouse  IntegrationType = "clickhouse"
	IntegrationTypeDataSource  IntegrationType = "data_source"
	IntegrationTypeAWS         IntegrationType = "aws"
	IntegrationTypeGCP         IntegrationType = "gcp"
	IntegrationTypeOCI         IntegrationType = "oci"
	IntegrationTypeSlack       IntegrationType = "slack"
	IntegrationTypePagerduty   IntegrationType = "pagerduty"
	IntegrationTypeTeams       IntegrationType = "teams"
	IntegrationTypeOpsgenie    IntegrationType = "opsgenie"
	IntegrationTypeWebhook     IntegrationType = "webhook"
	IntegrationTypeAWSOpsAgent IntegrationType = "aws-ops-agent"
)

type Integrations struct {
	Clickhouse *IntegrationClickhouse `json:"clickhouse,omitempty"`

	AWS *IntegrationAWS `json:"aws"`

	NotificationIntegrations
}

type NotificationIntegrations struct {
	Readonly bool   `json:"readonly" yaml:"-"`
	BaseUrl  string `json:"base_url" yaml:"baseURL"`

	Slack       *IntegrationSlack       `json:"slack,omitempty" yaml:"slack,omitempty"`
	Teams       *IntegrationTeams       `json:"teams,omitempty" yaml:"teams,omitempty"`
	Pagerduty   *IntegrationPagerduty   `json:"pagerduty,omitempty" yaml:"pagerduty,omitempty"`
	Opsgenie    *IntegrationOpsgenie    `json:"opsgenie,omitempty" yaml:"opsgenie,omitempty"`
	Webhook     *IntegrationWebhook     `json:"webhook,omitempty" yaml:"webhook,omitempty"`
	AWSOpsAgent *IntegrationAWSOpsAgent `json:"aws_ops_agent,omitempty" yaml:"awsOpsAgent,omitempty"`
}

func (i *NotificationIntegrations) Validate() error {
	if i.BaseUrl == "" {
		return errors.New("base url is required")
	}
	if _, err := url.Parse(i.BaseUrl); err != nil {
		return errors.New("invalid base url")
	}
	i.BaseUrl = strings.TrimRight(i.BaseUrl, "/")

	if i.Slack != nil {
		if err := i.Slack.Validate(); err != nil {
			return fmt.Errorf("invalid slack configuration: %w", err)
		}
	}
	if i.Teams != nil {
		if err := i.Teams.Validate(); err != nil {
			return fmt.Errorf("invalid teams configuration: %w", err)
		}
	}
	if i.Pagerduty != nil {
		if err := i.Pagerduty.Validate(); err != nil {
			return fmt.Errorf("invalid pagerduty configuration: %w", err)
		}
	}
	if i.Opsgenie != nil {
		if err := i.Opsgenie.Validate(); err != nil {
			return fmt.Errorf("invalid opsgenie configuration: %w", err)
		}
	}
	if i.Webhook != nil {
		if err := i.Webhook.Validate(); err != nil {
			return fmt.Errorf("invalid webhook configuration: %w", err)
		}
	}
	if i.AWSOpsAgent != nil {
		if err := i.AWSOpsAgent.Validate(); err != nil {
			return fmt.Errorf("invalid aws ops agent configuration: %w", err)
		}
	}

	return nil

}

type IntegrationInfo struct {
	Type        IntegrationType `json:"type"`
	Configured  bool            `json:"configured"`
	Incidents   bool            `json:"incidents"`
	Deployments bool            `json:"deployments"`
	Alerts      bool            `json:"alerts"`
	Title       string          `json:"title"`
	Details     string          `json:"details"`
}

func (integrations Integrations) GetInfo() []IntegrationInfo {
	var res []IntegrationInfo

	i := IntegrationInfo{Type: IntegrationTypeSlack, Title: "Slack"}
	if cfg := integrations.Slack; cfg != nil {
		i.Configured = true
		i.Incidents = cfg.Incidents
		i.Deployments = cfg.Deployments
		i.Alerts = boolValue(cfg.Alerts)
		i.Details = "default channel: #" + cfg.DefaultChannel
	}
	res = append(res, i)

	i = IntegrationInfo{Type: IntegrationTypeTeams, Title: "MS Teams"}
	if cfg := integrations.Teams; cfg != nil {
		i.Configured = true
		i.Incidents = cfg.Incidents
		i.Deployments = cfg.Deployments
		i.Alerts = boolValue(cfg.Alerts)
		i.Details = "default channel: " + cfg.GetDefaultChannel()
	}
	res = append(res, i)

	i = IntegrationInfo{Type: IntegrationTypePagerduty, Title: "Pagerduty"}
	if cfg := integrations.Pagerduty; cfg != nil {
		i.Configured = true
		i.Incidents = cfg.Incidents
		i.Alerts = boolValue(cfg.Alerts)
	}
	res = append(res, i)

	i = IntegrationInfo{Type: IntegrationTypeOpsgenie, Title: "Opsgenie"}
	if cfg := integrations.Opsgenie; cfg != nil {
		i.Configured = true
		i.Incidents = cfg.Incidents
		i.Alerts = boolValue(cfg.Alerts)
		region := "US"
		if cfg.EUInstance {
			region = "EU"
		}
		i.Details = "region: " + region
	}
	res = append(res, i)

	i = IntegrationInfo{Type: IntegrationTypeWebhook, Title: "Webhook"}
	if cfg := integrations.Webhook; cfg != nil {
		i.Configured = true
		i.Incidents = cfg.Incidents
		i.Deployments = cfg.Deployments
		i.Alerts = boolValue(cfg.Alerts)
	}
	res = append(res, i)

	i = IntegrationInfo{Type: IntegrationTypeAWSOpsAgent, Title: "AWS Ops Agent"}
	if cfg := integrations.AWSOpsAgent; cfg != nil {
		i.Configured = true
		i.Incidents = cfg.Incidents
		i.Alerts = boolValue(cfg.Alerts)
		i.Details = "default agent: " + cfg.GetDefaultAgent()
	}
	res = append(res, i)

	return res
}

type IntegrationPrometheus struct {
	Global          bool                `json:"global"`
	Url             string              `json:"url"`
	RefreshInterval timeseries.Duration `json:"refresh_interval"`
	TlsSkipVerify   bool                `json:"tls_skip_verify"`
	BasicAuth       *utils.BasicAuth    `json:"basic_auth"`
	ExtraSelector   string              `json:"extra_selector"`
	CustomHeaders   []utils.Header      `json:"custom_headers"`
	RemoteWriteUrl  string              `json:"remote_write_url"`
	ExtraLabels     map[string]string   `json:"-"`
	UseClickHouse   bool                `json:"use_clickhouse"`
}

type IntegrationClickhouse struct {
	Global          bool            `json:"global"`
	Protocol        string          `json:"protocol"`
	Addr            string          `json:"addr"`
	Auth            utils.BasicAuth `json:"auth"`
	Database        string          `json:"database"`
	InitialDatabase string          `json:"-"`
	TlsEnable       bool            `json:"tls_enable"`
	TlsSkipVerify   bool            `json:"tls_skip_verify"`
	TlsCAFile       string          `json:"tls_ca_file"`
}

type DataSourceType string

const (
	DataSourcePrometheusClickHouse DataSourceType = "prometheus_clickhouse"
	DataSourceClickHouse           DataSourceType = "clickhouse"
	DataSourceRemoteCoroot         DataSourceType = "remote_coroot"
	DataSourceMemberProjects       DataSourceType = "member_projects"
)

type RemoteCoroot struct {
	Url              string              `json:"url"`
	TlsSkipVerify    bool                `json:"tls_skip_verify"`
	ApiKey           string              `json:"api_key"`
	MetricResolution timeseries.Duration `json:"metric_resolution"`
}

type IntegrationSlack struct {
	Token          string `json:"token" yaml:"token"`
	DefaultChannel string `json:"default_channel" yaml:"defaultChannel"`
	Incidents      bool   `json:"incidents" yaml:"incidents"`
	Deployments    bool   `json:"deployments" yaml:"deployments"`
	Alerts         *bool  `json:"alerts,omitempty" yaml:"alerts,omitempty"`
}

func (i *IntegrationSlack) Validate() error {
	if i.Token == "" {
		return errors.New("token is required")
	}
	if i.DefaultChannel == "" {
		return errors.New("default channel is required")
	}
	return nil
}

const TeamsDefaultChannelName = "default"

type IntegrationTeams struct {
	// Deprecated: use Channels; kept for config compatibility (treated as the "default" channel)
	WebhookUrl     string                    `json:"webhook_url,omitempty" yaml:"webhookURL,omitempty"`
	Channels       []IntegrationTeamsChannel `json:"channels,omitempty" yaml:"channels,omitempty"`
	DefaultChannel string                    `json:"default_channel,omitempty" yaml:"defaultChannel,omitempty"`
	Incidents      bool                      `json:"incidents" yaml:"incidents"`
	Deployments    bool                      `json:"deployments" yaml:"deployments"`
	Alerts         *bool                     `json:"alerts,omitempty" yaml:"alerts,omitempty"`
}

type IntegrationTeamsChannel struct {
	Name       string `json:"name" yaml:"name"`
	WebhookUrl string `json:"webhook_url" yaml:"webhookURL"`
}

func (i *IntegrationTeams) Validate() error {
	if i.WebhookUrl != "" && len(i.Channels) > 0 {
		return errors.New("webhookURL is deprecated and cannot be used together with channels")
	}
	channels := i.GetChannels()
	if len(channels) == 0 {
		return errors.New("at least one channel is required")
	}
	names := map[string]bool{}
	for _, ch := range channels {
		if ch.Name == "" {
			return errors.New("channel name is required")
		}
		if strings.Contains(ch.Name, ":") {
			return errors.New("channel name must not contain ':'")
		}
		if ch.WebhookUrl == "" {
			return fmt.Errorf("webhook url is required for channel %s", ch.Name)
		}
		if u, err := url.Parse(ch.WebhookUrl); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("invalid webhook url for channel %s", ch.Name)
		}
		if names[ch.Name] {
			return fmt.Errorf("duplicate channel name: %s", ch.Name)
		}
		names[ch.Name] = true
	}
	if !names[i.GetDefaultChannel()] {
		return errors.New("default channel must be one of the configured channels")
	}
	return nil
}

func (i *IntegrationTeams) GetDefaultChannel() string {
	if i.DefaultChannel != "" {
		return i.DefaultChannel
	}
	return TeamsDefaultChannelName
}

func (i *IntegrationTeams) GetChannels() []IntegrationTeamsChannel {
	if len(i.Channels) > 0 {
		return i.Channels
	}
	if i.WebhookUrl != "" {
		return []IntegrationTeamsChannel{{Name: TeamsDefaultChannelName, WebhookUrl: i.WebhookUrl}}
	}
	return nil
}

func (i *IntegrationTeams) GetWebhookUrl(channel string) string {
	if channel == "" {
		channel = i.GetDefaultChannel()
	}
	for _, ch := range i.GetChannels() {
		if ch.Name == channel {
			return ch.WebhookUrl
		}
	}
	return ""
}

type IntegrationPagerduty struct {
	IntegrationKey string `json:"integration_key" yaml:"integrationKey"`
	Incidents      bool   `json:"incidents" yaml:"incidents"`
	Alerts         *bool  `json:"alerts,omitempty" yaml:"alerts,omitempty"`
}

func (i *IntegrationPagerduty) Validate() error {
	if i.IntegrationKey == "" {
		return errors.New("integration key is required")
	}
	return nil
}

type IntegrationOpsgenie struct {
	ApiKey     string `json:"api_key" yaml:"apiKey"`
	EUInstance bool   `json:"eu_instance" yaml:"euInstance"`
	Incidents  bool   `json:"incidents" yaml:"incidents"`
	Alerts     *bool  `json:"alerts,omitempty" yaml:"alerts,omitempty"`
}

func (i *IntegrationOpsgenie) Validate() error {
	if i.ApiKey == "" {
		return errors.New("api key is required")
	}
	return nil
}

type IntegrationWebhook struct {
	Url                string            `json:"url" yaml:"url"`
	TlsSkipVerify      bool              `json:"tls_skip_verify" yaml:"tlsSkipVerify"`
	BasicAuth          *utils.BasicAuth  `json:"basic_auth" yaml:"basicAuth"`
	CustomHeaders      []utils.Header    `json:"custom_headers" yaml:"customHeaders"`
	CustomFields       map[string]string `json:"custom_fields" yaml:"customFields"`
	Incidents          bool              `json:"incidents" yaml:"incidents"`
	Deployments        bool              `json:"deployments" yaml:"deployments"`
	Alerts             *bool             `json:"alerts,omitempty" yaml:"alerts,omitempty"`
	IncidentTemplate   string            `json:"incident_template" yaml:"incidentTemplate"`
	DeploymentTemplate string            `json:"deployment_template" yaml:"deploymentTemplate"`
	AlertTemplate      string            `json:"alert_template" yaml:"alertTemplate"`
}

var webhookCustomFieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func (i *IntegrationWebhook) Validate() error {
	if i.Url == "" {
		return errors.New("url is required")
	}
	if i.Incidents && i.IncidentTemplate == "" {
		return errors.New("incident template is required")
	}
	if i.Deployments && i.DeploymentTemplate == "" {
		return errors.New("deployment template is required")
	}
	if i.Alerts != nil && *i.Alerts && i.AlertTemplate == "" {
		return errors.New("alert template is required")
	}
	return nil
}

type AWSOpsAgentAuthType string

const (
	AWSOpsAgentAuthTypeHMAC   AWSOpsAgentAuthType = "hmac"
	AWSOpsAgentAuthTypeApiKey AWSOpsAgentAuthType = "apiKey"
)

const AWSOpsAgentDefaultAgentName = "default"

type IntegrationAWSOpsAgent struct {
	Agents       []IntegrationAWSOpsAgentAgent `json:"agents" yaml:"agents"`
	DefaultAgent string                        `json:"default_agent,omitempty" yaml:"defaultAgent,omitempty"`
	Incidents    bool                          `json:"incidents" yaml:"incidents"`
	Alerts       *bool                         `json:"alerts,omitempty" yaml:"alerts,omitempty"`
}

type IntegrationAWSOpsAgentAgent struct {
	Name       string              `json:"name" yaml:"name"`
	WebhookUrl string              `json:"webhook_url" yaml:"webhookURL"`
	AuthType   AWSOpsAgentAuthType `json:"auth_type" yaml:"authType"`
	Secret     string              `json:"secret" yaml:"secret"`
}

func (i *IntegrationAWSOpsAgent) Validate() error {
	if len(i.Agents) == 0 {
		return errors.New("at least one agent is required")
	}
	names := map[string]bool{}
	for idx := range i.Agents {
		a := &i.Agents[idx]
		if a.Name == "" {
			return errors.New("agent name is required")
		}
		if strings.Contains(a.Name, ":") {
			return errors.New("agent name must not contain ':'")
		}
		if names[a.Name] {
			return fmt.Errorf("duplicate agent name: %s", a.Name)
		}
		names[a.Name] = true
		if a.WebhookUrl == "" {
			return fmt.Errorf("webhook url is required for agent %s", a.Name)
		}
		if u, err := url.Parse(a.WebhookUrl); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("invalid webhook url for agent %s", a.Name)
		}
		switch a.AuthType {
		case "":
			a.AuthType = AWSOpsAgentAuthTypeHMAC
		case AWSOpsAgentAuthTypeHMAC, AWSOpsAgentAuthTypeApiKey:
		default:
			return fmt.Errorf("auth type must be hmac or apiKey for agent %s", a.Name)
		}
		if a.Secret == "" {
			return fmt.Errorf("secret is required for agent %s", a.Name)
		}
	}
	if !names[i.GetDefaultAgent()] {
		return errors.New("default agent must be one of the configured agents")
	}
	return nil
}

func (i *IntegrationAWSOpsAgent) GetDefaultAgent() string {
	if i.DefaultAgent != "" {
		return i.DefaultAgent
	}
	return AWSOpsAgentDefaultAgentName
}

func (i *IntegrationAWSOpsAgent) GetAgent(name string) *IntegrationAWSOpsAgentAgent {
	if name == "" {
		name = i.GetDefaultAgent()
	}
	for idx := range i.Agents {
		if i.Agents[idx].Name == name {
			return &i.Agents[idx]
		}
	}
	fields := make(map[string]bool, len(i.CustomFields))
	for name := range i.CustomFields {
		if !webhookCustomFieldName.MatchString(name) {
			return fmt.Errorf("invalid custom field name %q: use letters, digits and underscores, starting with a letter", name)
		}
		field := strings.ToUpper(name[:1]) + name[1:]
		if fields[field] {
			return fmt.Errorf("duplicate custom field name %q", name)
		}
		fields[field] = true
	}
	return nil
}

type IntegrationAWS struct {
	Region          string `json:"region"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`

	RDSTagFilters         map[string]string `json:"rds_tag_filters"`
	ElasticacheTagFilters map[string]string `json:"elasticache_tag_filters"`
}

func (db *DB) SaveIntegrationsBaseUrl(id ProjectId, baseUrl string) error {
	p, err := db.GetProject(id)
	if err != nil {
		return err
	}
	p.Settings.Integrations.BaseUrl = baseUrl
	return db.SaveProjectSettings(p)
}

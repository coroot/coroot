package notifications

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/utils"
)

const awsOpsAgentMaxDescriptionLength = 9500

var awsOpsAgentHttpClient = &http.Client{Timeout: sendTimeout}

type AWSOpsAgent struct {
	cfg *db.IntegrationAWSOpsAgentAgent
}

type awsOpsAgentEvent struct {
	EventType   string `json:"eventType"`
	IncidentId  string `json:"incidentId"`
	Action      string `json:"action"`
	Priority    string `json:"priority"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Timestamp   string `json:"timestamp"`
	Service     string `json:"service,omitempty"`
}

func NewAWSOpsAgent(cfg *db.IntegrationAWSOpsAgentAgent) *AWSOpsAgent {
	return &AWSOpsAgent{cfg: cfg}
}

func (a *AWSOpsAgent) SendIncident(ctx context.Context, baseUrl string, n *db.IncidentNotification) error {
	if n.Status == model.OK {
		return nil
	}
	e := awsOpsAgentEvent{
		IncidentId: n.ExternalKey,
		Title:      fmt.Sprintf("[%s] %s is not meeting its SLOs", strings.ToUpper(n.Status.String()), n.ApplicationId.Name),
		Service:    n.ApplicationId.Name,
	}
	sections := []string{
		"Application: " + n.ApplicationId.String(),
		fmt.Sprintf("Full incident details are available via the Coroot MCP server: get_incident_details(project_id=%q, key=%q)", n.ProjectId, n.IncidentKey),
	}
	if n.Details != nil {
		if len(n.Details.Reports) > 0 {
			var issues strings.Builder
			issues.WriteString("Detected issues:")
			for _, r := range n.Details.Reports {
				fmt.Fprintf(&issues, "\n- %s / %s: %s", r.Name, r.Check, r.Message)
			}
			sections = append(sections, issues.String())
		}
		if n.Details.RCASummary != "" {
			sections = append(sections, "Coroot Root Cause Analysis summary: "+n.Details.RCASummary)
			if n.Details.RCARootCause != "" {
				sections = append(sections, "Root cause:", n.Details.RCARootCause)
			}
			if n.Details.RCARemediations != "" {
				sections = append(sections, "Immediate fixes:", n.Details.RCARemediations)
			}
			if n.Details.RCADetails != "" {
				sections = append(sections, "Detailed analysis:", n.Details.RCADetails)
			}
		}
	}
	e.Description = strings.Join(sections, "\n\n")
	return a.send(ctx, e, n.Status)
}

func (a *AWSOpsAgent) SendAlert(ctx context.Context, baseUrl string, n *db.AlertNotification) error {
	if n.Status == model.OK {
		return nil
	}
	summary := ""
	if n.Details != nil {
		summary = n.Details.Summary
	}
	e := awsOpsAgentEvent{
		IncidentId: n.ExternalKey,
		Title:      fmt.Sprintf("[%s] %s: %s", strings.ToUpper(n.Status.String()), alertDisplayName(n), summary),
		Service:    n.ApplicationId.Name,
	}
	var sections []string
	if !n.ApplicationId.IsZero() {
		sections = append(sections, "Application: "+n.ApplicationId.String())
	}
	if n.Details != nil {
		if n.Details.ProjectName != "" {
			sections = append(sections, "Project: "+n.Details.ProjectName)
		}
		if n.Details.RuleName != "" {
			sections = append(sections, "Alerting rule: "+n.Details.RuleName)
		}
		for _, d := range n.Details.Details {
			sections = append(sections, d.Name+": "+d.Value)
		}
	}
	e.Description = strings.Join(sections, "\n\n")
	return a.send(ctx, e, n.Status)
}

func (a *AWSOpsAgent) SendDeployment(ctx context.Context, project *db.Project, ds model.ApplicationDeploymentStatus) error {
	return errors.New("not supported")
}

func (a *AWSOpsAgent) send(ctx context.Context, e awsOpsAgentEvent, status model.Status) error {
	timestamp := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	e.EventType = "incident"
	e.Description = utils.Truncate(e.Description, awsOpsAgentMaxDescriptionLength)
	e.Timestamp = timestamp
	e.Action = "created"
	switch status {
	case model.CRITICAL:
		e.Priority = "HIGH"
	case model.WARNING:
		e.Priority = "MEDIUM"
	default:
		e.Priority = "LOW"
	}
	if e.IncidentId == "" {
		e.IncidentId = "coroot-test-" + timestamp
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.WebhookUrl, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-amzn-event-timestamp", timestamp)
	switch a.cfg.AuthType {
	case db.AWSOpsAgentAuthTypeApiKey:
		req.Header.Set("Authorization", "Bearer "+a.cfg.Secret)
	default:
		mac := hmac.New(sha256.New, []byte(a.cfg.Secret))
		mac.Write([]byte(timestamp + ":"))
		mac.Write(payload)
		req.Header.Set("x-amzn-event-signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	}
	resp, err := awsOpsAgentHttpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("%s: %s", resp.Status, string(body))
	}
	return nil
}

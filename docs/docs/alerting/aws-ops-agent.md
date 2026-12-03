---
sidebar_position: 8
---

# AWS Ops Agent

Coroot can send incidents and alerts to [AWS Ops Agent](https://aws.amazon.com/devops-agent/) (formerly AWS DevOps Agent).
Every notification starts an investigation in your Agent Space, so the agent begins working on the issue as soon as Coroot detects it.

## Configure AWS Ops Agent

To create a webhook in your Agent Space:
* Open the **AWS Ops Agent** console and select your **Agent Space**
* Go to the **Capabilities** tab and find the **Agent Space Webhook** table
* Choose **Add webhook**
* Select the **Webhook authentication type**:
  * **HMAC**: AWS generates a signing secret, and Coroot signs every request with it
  * **API key**: AWS generates an API key, and Coroot sends it as a bearer token
* Copy the generated secret or API key. It is shown only once
* Copy the webhook URL (e.g. `https://event-ai.us-east-1.api.aws/webhook/generic/<webhook-id>`)

An Agent Space can have one HMAC webhook and one API key webhook. If the secret is lost, rotate the webhook
(**Actions** → **Edit** → **Rotate webhook**) and update the integration in Coroot. The URL stays the same.

## Configure Coroot

* Go to the **Project Settings** → **Integrations**
* Create an AWS Ops Agent integration
* Add an agent: give it a name, paste the webhook URL, select the authentication type, and paste the secret or API key
* Choose what Coroot should notify the agent of: incidents, alerts, or both
* Send a test alert to check the integration. It starts a test investigation in the Agent Space of the default agent

### Multiple agents

If your teams use separate Agent Spaces, add an agent for each of them. Every agent has its own name, webhook URL, and secret.
Notifications go to the **default agent** unless an [application category](/configuration/application-categories) specifies another one:
open the category, enable **AWS Ops Agent** under incidents or alerts, and enter the agent name.

The integration can also be defined in the [configuration file](/configuration/configuration):

```yaml
projects:
  - name: production
    notificationIntegrations:
      baseURL: https://coroot.example.com
      awsOpsAgent:
        agents:
          - name: default
            webhookURL: https://event-ai.us-east-1.api.aws/webhook/generic/<webhook-id>
            authType: hmac   # hmac or apiKey
            secret: <signing secret or API key>
          - name: payments
            webhookURL: https://event-ai.us-east-1.api.aws/webhook/generic/<another-webhook-id>
            authType: apiKey
            secret: <signing secret or API key>
        defaultAgent: default
        incidents: true
        alerts: true
    applicationCategories:
      - name: payments
        customPatterns:
          - payments/*
        notificationSettings:
          incidents:
            enabled: true
            awsOpsAgent:
              enabled: true
              agent: payments
```

## How it works

Coroot sends one event when an incident or an alert is opened, so each Coroot incident or alert corresponds to a single investigation.
Severity changes of an open incident do not start new investigations. Coroot does not notify the agent when an incident or an alert
is resolved, so an investigation that has started always runs to completion.

| Coroot event                 | `action`   | `priority` |
|------------------------------|------------|------------|
| Critical incident or alert   | `created`  | `HIGH`     |
| Warning incident or alert    | `created`  | `MEDIUM`   |
| Info alert                   | `created`  | `LOW`      |

The event description is the context the agent starts its investigation with. For an alert, it contains the application, the project, the alerting rule, and the alert details.
For an incident, it contains the application, the failed inspections, and the [Coroot MCP server](/mcp/overview) call that returns
the full incident details: `get_incident_details` with the project ID and the incident key. To let the agent use it, add the Coroot MCP server
to your Agent Space. If Coroot's [AI-powered Root Cause Analysis](/ai/overview) is available for the incident,
the description also includes its full report: the summary, the root cause, the immediate fixes, and the detailed analysis.
AWS Ops Agent keeps about 10,000 characters of the description, so Coroot truncates longer ones.

Example payload:

```json
{
  "eventType": "incident",
  "incidentId": "coroot:production:incident:123ab456",
  "action": "created",
  "priority": "HIGH",
  "title": "[CRITICAL] checkout is not meeting its SLOs",
  "description": "Application: production:default:Deployment:checkout\n\nFull incident details are available via the Coroot MCP server: get_incident_details(project_id=\"production\", key=\"123ab456\")\n\nDetected issues:\n- Net / Network round-trip time (RTT): high network latency to 2 upstream services",
  "timestamp": "2026-12-03T10:15:00.000Z",
  "service": "checkout"
}
```

Requests are authenticated according to the webhook type:
* **HMAC**: the `x-amzn-event-signature` header contains the Base64-encoded HMAC-SHA256 of `<timestamp>:<body>`,
  where the timestamp is the value of the `x-amzn-event-timestamp` header
* **API key**: the key is sent in the `Authorization: Bearer <key>` header

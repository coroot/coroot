---
sidebar_position: 6.1
---

# Multi-cluster

Coroot multi-cluster projects let you combine several existing projects into a single, aggregated view. Use them to monitor the same application that runs across multiple Kubernetes clusters, regions, or data centers without duplicating ingestion pipelines.

<img alt="Multi-cluster project settings" src="/img/docs/multi-cluster-settings.png" class="card w-1200"/>

## How multi-cluster projects work

- A multi-cluster project references one or more member projects and reads their metrics, logs, traces, and profiles on demand. It never ingests telemetry directly.
- Data sources (Prometheus and ClickHouse), as well as API keys, live on the member projects. For a multi-cluster project, the **Data sources** tab only lists the member projects, and API keys are not shown.
- Members must be regular projects. You cannot nest one multi-cluster project inside another.

## Configure from the UI

1. Open `Settings → Project` and create a new project (or edit an existing one).
2. Enter a unique project name that will represent the aggregated view, for example `prod-global`.
3. In **Member projects**, select the projects you want to aggregate.
4. Save the changes. The new multi-cluster project appears in the project selector and renders a combined view of its members.

When you return to the configuration screen, Coroot shows a banner confirming that the project aggregates telemetry from its members. Because the project no longer receives data directly, the **Project API keys** section is hidden, and the **Data sources** tab shows the member projects whose data sources are used:

<img alt="Multi-cluster project data sources" src="/img/docs/multi-cluster-data-sources.png" class="card w-1200"/>

## Configure via `configuration.yaml`

```yaml
projects:
  - name: prod-eu
    # regular project definition omitted for brevity

  - name: prod-us
    # regular project definition omitted for brevity

  - name: prod-global
    memberProjects:
      - prod-eu
      - prod-us
```

During startup Coroot creates (or updates) the `prod-global` project and links it to the `prod-eu` and `prod-us` projects. Each member must already exist either in the database or earlier in the same configuration file.

## Configure via Coroot Operator

When you manage Coroot with the Coroot Operator, declare multi-cluster projects in the `spec.projects` section of the `Coroot` custom resource. Set `memberProjects` on the project and omit API keys—the operator recognises it as an aggregated project.

```yaml
apiVersion: coroot.com/v1
kind: Coroot
metadata:
  name: coroot
spec:
  projects:
    - name: prod-eu
      apiKeys:
        - key: ${PROD_EU_API_KEY}
    - name: prod-us
      apiKeys:
        - key: ${PROD_US_API_KEY}
    - name: prod-global
      memberProjects:
        - prod-eu
        - prod-us
```

When the configuration is applied, Coroot automatically creates the multi-cluster view on startup.

## Unavailable member projects

By default, a multi-cluster project keeps its model consistent: it only shows the time range covered by all of its members.
If the metrics of one member fall behind (for example, a remote Coroot instance is unreachable), the aggregated view falls behind as well and eventually becomes empty.

To keep the aggregated view working with the remaining clusters, enable partial data for the project:

- in the UI: select the **Show data from the remaining clusters when some member projects are unavailable** checkbox in `Settings → Project`;
- in `configuration.yaml` or in `spec.projects` of the `Coroot` custom resource: set `allowPartial: true`.

```yaml
projects:
  - name: prod-global
    memberProjects:
      - prod-eu
      - prod-us
    allowPartial: true
```

When partial data is allowed, a member is excluded from the aggregated view if it has no metrics for the selected time range,
or if Coroot fails to fetch its metrics and they are more than 5 minutes behind.
Coroot shows a notification listing the excluded clusters and the reason for each of them, and adds the member back automatically once it catches up.
Logs, traces, and profiles of a member whose ClickHouse is unreachable are skipped in the same way.

Incidents and alerts of the multi-cluster project are evaluated on the remaining clusters as well.
Open incidents and alerts of the applications from an excluded cluster are kept as they are until the member is back.

Regardless of this setting, the built-in **Data source unavailable** [alerting rule](/alerting/alerts) fires in a multi-cluster project
when Prometheus or ClickHouse of one of its members cannot be reached.

## Limitations

- Multi-cluster projects are read-only from a data-ingestion standpoint: they cannot issue API keys or receive telemetry.
- Only non multi-cluster projects can be selected as members.

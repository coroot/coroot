---
sidebar_position: 4
---

# Prometheus

Coroot uses Prometheus to store metrics. Alternatively, you can configure ClickHouse as your metrics storage backend instead of Prometheus. 

To integrate Coroot with Prometheus, go to the **Project Settings**, click on **Data sources**, 
select **Prometheus + ClickHouse** as the data source, and define the Prometheus address and credentials as shown in the following example:

<img alt="Prometheus Configuration" src="/img/docs/prometheus_configuration.png" class="card w-1200"/>

Logs, traces, and profiles are stored in [ClickHouse](/configuration/clickhouse), configured on the same page.

## Refresh interval

The **Refresh interval** on the **Data sources** page defines how often Coroot queries the metrics of the project, 
whether they are stored in Prometheus or in ClickHouse. It must not be shorter than the scrape interval of the agents (or the `scrape_interval` of Prometheus).

Projects that use the global Prometheus take its refresh interval (`--global-refresh-interval` or the `refresh_interval` of `global_prometheus`), 
and the field can't be changed through the UI. Projects that use a [remote Coroot](/configuration/configuration) instance as the data source 
use its `metricResolution` instead.

## Global configuration

If Prometheus is configured for all projects using the `--global-prometheus-url` or `--global-prometheus-use-clickhouse` flags
(or the `global_prometheus` section of the [configuration file](/configuration/configuration)), the data source type 
(**Prometheus + ClickHouse** or **ClickHouse only**) is set by the configuration and is shown on the **Data sources** page as read-only. 
The same applies to the Prometheus and ClickHouse settings configured globally (`--global-prometheus-*`, `--global-clickhouse-*`):

<img alt="Global data source configuration" src="/img/docs/data_sources_global.png" class="card w-1200"/>

## VictoriaMetrics

Coroot fully supports VictoriaMetrics as a drop-in replacement for Prometheus. In clustered mode, you may need separate 
URLs for metric ingestion and queries. To configure this, set [GLOBAL_PROMETHEUS_REMOTE_WRITE_URL](/configuration/configuration) to point to `vminsert` for ingestion, 
while keeping [GLOBAL_PROMETHEUS_URL](/configuration/configuration) directed to `vmselect` for queries.

## ClickHouse as metrics storage

Coroot can store metrics directly in ClickHouse instead of Prometheus.
When enabled, ClickHouse becomes the primary metrics backend, while PromQL remains available for dashboard configuration.

To enable this option, select **ClickHouse only** as the data source on the **Data sources** page of the project settings, 
or set the flag `--global-prometheus-use-clickhouse` (or environment variable `GLOBAL_PROMETHEUS_USE_CLICKHOUSE`) to use it for all projects.
Existing projects that had "Use ClickHouse for metrics storage" enabled are switched to **ClickHouse only** automatically.


## Multi-tenancy mode

Coroot supports a multi-tenancy mode, allowing a single Prometheus server to store metrics for multiple projects (or clusters).

In this mode, all Coroot agents (both `coroot-node-agent` and `coroot-cluster-agent`) are configured to push metrics 
to Coroot using the Prometheus Remote Write Protocol. 
Coroot automatically adds the `coroot_project_id` label to each metric and uses `{coroot_project_id="XXXX"}` as an additional 
selector when querying metrics for a specific project.


## Metric cache
For faster access, Coroot maintains its own on-disk metric cache, continuously retrieving metrics from Prometheus. 
As a result, Coroot treats the time series database as a source for updating its cache. 
This allows you to configure Prometheus with a shorter retention period, such as a few hours.

The retention of Coroot's metric cache can be configured using the `--cache-ttl` CLI argument or the `CACHE_TTL` environment variable. 
Check the [Configuration](/configuration/configuration) section for more details.


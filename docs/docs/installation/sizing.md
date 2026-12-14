---
sidebar_position: 1.5
---

# Sizing

The resources Coroot needs depend mostly on the number of nodes and containers it monitors
and on how much logs and traces your applications produce.
The recommendations below are based on the resource usage reported by about 1,600 Coroot installations
through [anonymous usage statistics](/misc/anonymous-usage-statistics) over 30 days.

## Recommendations

The table shows the CPU, memory, and disk to reserve for each component, with headroom for spikes.
Most installations of each size use less: half of them use 2-5 times less.

| Nodes | Containers | Coroot (per replica) | ClickHouse (total) | Prometheus | Cluster-agent |
|-------|------------|----------------------|--------------------|------------|---------------|
| 20    | ~500       | 0.5 CPU, 2 GiB, 20 GiB disk  | 3 CPU, 6 GiB, 200 GiB disk   | 1 CPU, 3 GiB, 25 GiB disk    | 0.2 CPU, 1 GiB |
| 50    | ~1,000     | 1 CPU, 4 GiB, 50 GiB disk    | 4 CPU, 8 GiB, 400 GiB disk   | 1.5 CPU, 6 GiB, 50 GiB disk  | 0.25 CPU, 2 GiB |
| 100   | ~2,000     | 2 CPU, 8 GiB, 100 GiB disk   | 8 CPU, 16 GiB, 1 TiB disk    | 3 CPU, 16 GiB, 100 GiB disk  | 0.5 CPU, 3 GiB |
| 500   | ~8,000     | 6 CPU, 24 GiB, 100 GiB disk  | 32 CPU, 128 GiB, 5 TiB disk  | 4 CPU, 24 GiB, 250 GiB disk  | 1 CPU, 4 GiB |
| 1000  | ~13,000    | 8 CPU, 32 GiB, 100 GiB disk  | 48 CPU, 192 GiB, 8 TiB disk  | 8 CPU, 32 GiB, 500 GiB disk  | 1 CPU, 6 GiB |

* **Containers** is the typical number of application containers (pods) at that size.
  If you run many more containers per node than that, use the recommendations for the next size up for Coroot and Prometheus.
* **Prometheus** is only needed if metrics are not stored in ClickHouse (see `storeMetricsInClickhouse` in the [operator configuration](/installation/k8s-operator)).
  If you store metrics in ClickHouse, you don't need Prometheus, and the ClickHouse numbers above already include metrics.
* **Disk** sizes assume the default retention: 7 days for logs, traces, profiles, and metrics in ClickHouse,
  2 days for Prometheus, and 30 days for the Coroot metric cache.

The data for 500 and 1000 nodes comes from a small number of installations, so treat these numbers as a starting point
and adjust them using the resource usage Coroot shows for its own components.

## Coroot

Coroot's memory and CPU usage grows with the number of applications and containers, as it builds a model of the whole system for every page and alert check.
Its disk holds the [metric cache](/configuration/prometheus#metric-cache).

When running multiple replicas for [high availability](/configuration/high-availability), size each replica as shown above:
every replica maintains its own metric cache.

## ClickHouse

ClickHouse stores logs, traces, profiles, and optionally metrics. Its usage varies the most between installations of the same size,
because it is driven by the volume of logs and traces rather than by the number of nodes.
With the default 7-day retention, ClickHouse uses a median of about 2 GiB of disk per monitored node, but 10% of installations use more than 10 GiB per node.
Disk usage scales linearly with retention.
If the disk is too small, the [space manager](/configuration/clickhouse#space-manager) deletes the oldest data before its TTL expires.

For larger installations, split ClickHouse into shards instead of using a single large instance. The resources in the table are the cluster total:

| Nodes | Shards | Per shard |
|-------|--------|-----------|
| up to 100 | 1  | as in the table above |
| 500       | 4  | 8 CPU, 32 GiB, 1.25 TiB disk |
| 1000      | 6  | 8 CPU, 32 GiB, 1.5 TiB disk |

Replicas don't reduce the load: each replica stores a full copy of its shard and needs the same resources.
To reduce disk costs, you can move older data to [S3-compatible object storage](/configuration/clickhouse#s3-storage).

## Multi-cluster

In a [multi-cluster setup with decentralized storage](/guides/multi-cluster), each cluster runs its own Coroot, Prometheus, and ClickHouse,
and an aggregating Coroot reads them through `remoteCoroot`. The load splits as follows:

* **Prometheus and ClickHouse** in each cluster store only that cluster's telemetry. Size them by the cluster's own node count.
  The aggregating Coroot refreshes its metric cache by querying them through the cluster's Coroot,
  which adds some query load, but ingestion and storage don't change.
* **Coroot in each member cluster** keeps its own metric cache and serves the aggregating Coroot's queries. Size it by the cluster's own node count.
* **The aggregating Coroot** builds the model of all clusters and keeps a metric cache for every member project,
  so size its CPU, memory, and disk by the total number of nodes and containers across all clusters.
  It stores no logs, traces, or profiles: these are read from the member clusters on demand.
  Its own Prometheus and ClickHouse only need to be sized for its local cluster, if it monitors one.

For example, with four clusters of 100 nodes each, size every member cluster from the 100-node row,
and the aggregating Coroot for 400 nodes in total, using the 500-node row: 6 CPU, 24 GiB, 100 GiB disk.

## Agents

* **coroot-node-agent** runs on every node. A typical node agent uses about 0.05 CPU and 150 MiB of memory.
  Agents on the busiest nodes (many containers, high network traffic) use up to 0.5 CPU and 650 MiB.
  The defaults set by the operator (requests: 100m CPU, 200Mi memory; limits: 500m CPU, 1Gi memory) fit most nodes.
* **coroot-cluster-agent** runs once per cluster. Its usage grows with the number of Kubernetes objects and discovered databases.

## Example

Coroot custom resource for a cluster of about 100 nodes, with metrics stored in ClickHouse:

```yaml
apiVersion: coroot.com/v1
kind: Coroot
metadata:
  name: coroot
  namespace: coroot
spec:
  storeMetricsInClickhouse: true
  resources:
    requests:
      cpu: "2"
      memory: 8Gi
    limits:
      memory: 8Gi
  storage:
    size: 100Gi
  clusterAgent:
    resources:
      requests:
        cpu: 500m
        memory: 3Gi
      limits:
        memory: 3Gi
  clickhouse:
    shards: 1
    replicas: 1
    resources:
      requests:
        cpu: "8"
        memory: 16Gi
      limits:
        memory: 16Gi
    storage:
      size: 1Ti
```

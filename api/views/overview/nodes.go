package overview

import (
	"strconv"
	"strings"

	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/coroot/utils"
	"k8s.io/klog"
)

type NetworkBandWidth struct {
	Rx int `json:"rx"`
	Tx int `json:"tx"`
}

type Node struct {
	MachineID             string            `json:"machine_id"`
	SystemUUID            string            `json:"system_uuid"`
	Name                  string            `json:"name"`
	ClusterId             string            `json:"cluster_id"`
	ClusterName           string            `json:"cluster_name"`
	Status                model.Indicator   `json:"status"`
	UptimeMs              int64             `json:"uptime_ms"`
	OS                    string            `json:"os"`
	KernelVersion         string            `json:"kernel_version"`
	AvailabilityZone      string            `json:"availability_zone"`
	CloudProvider         string            `json:"cloud_provider"`
	InstanceType          string            `json:"instance_type"`
	Compute               string            `json:"compute"`
	IPs                   []string          `json:"ips"`
	CPUPercent            *int              `json:"cpu_percent"`
	MemoryPercent         *int              `json:"memory_percent"`
	GPUs                  int               `json:"gpus"`
	TotalNetworkBandWidth int               `json:"total_network_band_width"`
	NetworkBandwidth      *NetworkBandWidth `json:"network_bandwidth"`
}

func RenderNodes(w *model.World, project *db.Project) []Node {
	nodes := make([]Node, 0, len(w.Nodes))
	for _, n := range w.Nodes {
		name := n.GetName()
		if name == "" {
			klog.Warningln("empty node name for", n.Id)
			continue
		}
		node := Node{
			Name:          name,
			MachineID:     n.Id.MachineID,
			SystemUUID:    n.Id.SystemUUID,
			ClusterId:     n.ClusterId,
			ClusterName:   w.ClusterName(n.ClusterId),
			Status:        model.Indicator{Status: model.OK, Message: "up"},
			OS:            string(n.GetOS()),
			KernelVersion: n.GetKernelVersion(),
			InstanceType:  n.InstanceType.Value(),
			Compute:       compute(n),
			GPUs:          len(n.GPUs),
			CloudProvider: strings.ToLower(n.CloudProvider.Value()),
		}
		for _, i := range n.Instances {
			var t model.ApplicationType
			var version string
			switch {
			case i.Rds != nil:
				t, version = i.Rds.ApplicationType(), i.Rds.EngineVersion.Value()
			case i.Elasticache != nil:
				t, version = i.Elasticache.ApplicationType(), i.Elasticache.EngineVersion.Value()
			case i.CloudSQL != nil:
				t, version = i.CloudSQL.ApplicationType(), i.CloudSQL.EngineVersion.Value()
			case i.Memorystore != nil:
				t, version = i.Memorystore.ApplicationType(), i.Memorystore.EngineVersion.Value()
			case i.OCIDB != nil:
				t, version = i.OCIDB.ApplicationType(), i.OCIDB.EngineVersion.Value()
			case i.OCICache != nil:
				t, version = i.OCICache.ApplicationType(), i.OCICache.EngineVersion.Value()
			default:
				continue
			}
			if t != model.ApplicationTypeUnknown {
				node.OS = t.Icon()
			}
			node.KernelVersion = strings.TrimSpace(string(t) + " " + version)
			break
		}
		switch {
		case !n.IsAgentInstalled():
			node.Status = model.Indicator{Status: model.UNKNOWN, Message: "no agent installed"}
		case n.IsDown():
			node.Status = model.Indicator{Status: model.WARNING, Message: "down (no metrics)"}
		}
		if v := n.Uptime.Last(); !timeseries.IsNaN(v) {
			node.UptimeMs = int64(v) * 1000
		}

		if l := n.CpuUsagePercent.Last(); !timeseries.IsNaN(l) {
			v := int(l)
			node.CPUPercent = &v
		}
		if total := n.MemoryTotalBytes.Last(); !timeseries.IsNaN(total) {
			if avail := n.MemoryAvailableBytes.Last(); !timeseries.IsNaN(avail) {
				v := int(100 - avail/total*100)
				node.MemoryPercent = &v
			}
		}

		var rxTotalBytes, txTotalBytes float32
		ips := utils.NewStringSet()
		for _, iface := range n.NetInterfaces {
			if iface.Up.Last() != 1 {
				continue
			}
			for _, ip := range iface.Addresses {
				ips.Add(ip)
			}
			if iface.RxBytes.IsEmpty() || iface.TxBytes.IsEmpty() {
				continue
			}
			if rx := iface.RxBytes.Last(); !timeseries.IsNaN(rx) {
				rxTotalBytes += rx
			}
			if tx := iface.TxBytes.Last(); !timeseries.IsNaN(tx) {
				txTotalBytes += tx
			}
		}
		if rxTotalBytes > 0 || txTotalBytes > 0 {
			node.NetworkBandwidth = &NetworkBandWidth{
				Rx: int(rxTotalBytes * 8),
				Tx: int(txTotalBytes * 8),
			}
			node.TotalNetworkBandWidth = int((rxTotalBytes + txTotalBytes) * 8)
		}
		node.IPs = ips.Items()
		node.AvailabilityZone = n.AvailabilityZone.Value()
		if node.AvailabilityZone == "" {
			node.AvailabilityZone = n.Region.Value()
		}
		nodes = append(nodes, node)
	}
	return nodes
}

func compute(n *model.Node) string {
	var parts []string
	if c := n.CpuCapacity.Last(); !timeseries.IsNaN(c) {
		parts = append(parts, strconv.FormatFloat(float64(c), 'f', -1, 32)+" vCPU")
	}
	if m := n.MemoryTotalBytes.Last(); !timeseries.IsNaN(m) {
		v, u := utils.FormatBytes(m)
		parts = append(parts, v+u)
	}
	return strings.Join(parts, " / ")
}

func getNodeTags(n *model.Node) []string {
	var tags []string
	if t := n.InstanceType.Value(); t != "" {
		tags = append(tags, t)
	}
	if l := n.CpuCapacity.Last(); !timeseries.IsNaN(l) {
		tags = append(tags, strconv.Itoa(int(l))+" vCPU")
	}
	if l := n.MemoryTotalBytes.Last(); !timeseries.IsNaN(l) {
		v, u := utils.FormatBytes(l)
		tags = append(tags, v+u)
	}
	return tags
}

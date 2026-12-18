package auditor

import (
	"fmt"
	"sort"

	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/coroot/utils"
	"github.com/dustin/go-humanize"
)

func AuditNode(w *model.World, node *model.Node) *model.AuditReport {
	report := model.NewAuditReport(nil, w.Ctx, nil, model.AuditReportNode, true)

	if !node.IsAgentInstalled() {
		return report
	}

	report.Status = model.OK

	var infoHeader []string
	var infoRow []*model.TableCell
	if kv := node.GetKernelVersion(); kv != "" {
		infoHeader = append(infoHeader, "OS")
		infoRow = append(infoRow, model.NewTableCell(kv).SetTechIcon(string(node.GetOS())))
	}
	if cp := node.CloudProvider.Value(); cp != "" {
		infoHeader = append(infoHeader, "Cloud")
		infoRow = append(infoRow, model.NewTableCell(cp))
	}
	if r := node.Region.Value(); r != "" {
		infoHeader = append(infoHeader, "Region")
		infoRow = append(infoRow, model.NewTableCell(r))
	}
	if az := node.AvailabilityZone.Value(); az != "" {
		infoHeader = append(infoHeader, "AZ")
		infoRow = append(infoRow, model.NewTableCell(az))
	}
	if it := node.InstanceType.Value(); it != "" {
		infoHeader = append(infoHeader, "Instance Type")
		infoRow = append(infoRow, model.NewTableCell(it))
	}
	{
		infoHeader = append(infoHeader, "Coroot Agent")
		av := node.AgentVersion.Value()
		if av == "" {
			av = "unknown"
		}
		infoRow = append(infoRow, model.NewTableCell(av))
	}
	if len(infoRow) > 0 {
		info := report.GetOrCreateTable(infoHeader...)
		info.AddRow(infoRow...)
	}

	nodeCpuChart(report.GetOrCreateChart("CPU usage, %", model.NewDocLink("inspections", "cpu", "node-cpu-usage")).Group("CPU", 1), node)

	ncs := getNodeConsumers(node)
	report.GetOrCreateChart("CPU consumers, cores", model.NewDocLink("inspections", "cpu", "cpu-consumers")).
		Group("CPU", 1).
		Stacked().
		Sorted().
		SetThreshold("total", node.CpuCapacity).
		AddMany(ncs.cpu, 5, timeseries.Max)

	used := timeseries.Sub(
		node.MemoryTotalBytes,
		timeseries.Sum(node.MemoryCachedBytes, node.MemoryFreeBytes),
	)
	report.
		GetOrCreateChart("Memory usage, bytes", nil).
		Group("Memory", 2).
		Stacked().
		Sorted().
		AddSeries("free", node.MemoryFreeBytes, "light-blue").
		AddSeries("cache", node.MemoryCachedBytes, "amber").
		AddSeries("used", used, "red")

	report.GetOrCreateChart("Memory consumers, bytes", model.NewDocLink("inspections", "memory", "memory-consumers")).
		Group("Memory", 2).
		Stacked().
		Sorted().
		SetThreshold("total", node.MemoryTotalBytes).
		AddMany(ncs.memory, 5, timeseries.Max)

	for _, i := range node.NetInterfaces {
		report.
			GetOrCreateChartInGroup("Network bandwidth <selector>, bits/second", i.Name, nil).
			Group("Network", 3).
			AddSeries("in", i.RxBytes.Map(func(t timeseries.Time, v float32) float32 { return v * 8 }), "green").
			AddSeries("out", i.TxBytes.Map(func(t timeseries.Time, v float32) float32 { return v * 8 }), "blue")
	}

	type vInfo struct {
		MountPoints   *utils.StringSet
		PVCs          *utils.StringSet
		CapacityBytes *timeseries.TimeSeries
		UsedBytes     *timeseries.TimeSeries
		Instances     *utils.StringSet
	}

	volumes := map[string]*vInfo{}
	for _, i := range node.Instances {
		for _, v := range i.Volumes {
			dev := v.Device.Value()
			if dev == "" {
				continue
			}
			vol := volumes[dev]
			if vol == nil {
				vol = &vInfo{
					MountPoints:   utils.NewStringSet(),
					CapacityBytes: v.CapacityBytes,
					UsedBytes:     v.UsedBytes,
					Instances:     utils.NewStringSet(),
					PVCs:          utils.NewStringSet(),
				}
				volumes[dev] = vol
			}
			vol.MountPoints.Add(v.MountPoint)
			vol.Instances.Add(i.Name)
			vol.PVCs.Add(v.Name.Value())
		}
	}
	if len(volumes) > 0 {
		disks := report.GetOrCreateTable("Device", "Mount points", "Used by", "Latency", "I/O Load", "Space").Group("Disks", 4)
		ioLatencyChart := report.GetOrCreateChartGroup("Average I/O latency <selector>, seconds", nil).Group("Disks", 4)
		ioLoadChart := report.GetOrCreateChartGroup("I/O load (total latency) <selector>, seconds/second", nil).Group("Disks", 4)
		iopsChart := report.GetOrCreateChartGroup("IOPS <selector>", nil).Group("Disks", 4)
		bandwidthChart := report.GetOrCreateChartGroup("Bandwidth <selector>, bytes/second", nil).Group("Disks", 4)
		spaceChart := report.GetOrCreateChartGroup("Disk space <selector>, bytes", nil).Group("Disks", 4)
		for device, d := range node.Disks {
			vol := volumes[device]
			if vol == nil {
				continue
			}

			ioLoad := timeseries.NewAggregate(timeseries.NanSum).Add(d.ReadTime, d.WriteTime).Get()
			ioLoadCell := model.NewTableCell()
			if v := ioLoad.Get().Last(); !timeseries.IsNaN(v) {
				ioLoadCell.SetValue(utils.FormatFloat(v))
			}
			space := model.NewTableCell()
			capacity := vol.CapacityBytes.Last()
			usage := vol.UsedBytes.Last()
			if usage > 0 && capacity > 0 {
				percentage := usage / capacity * 100
				space.SetValue(fmt.Sprintf(
					"%.0f%% (%s / %s)",
					percentage,
					humanize.Bytes(uint64(usage)),
					humanize.Bytes(uint64(capacity))),
				)
			}
			disks.AddRow(
				model.NewTableCell("/dev/"+device),
				model.NewTableCell(vol.MountPoints.Items()...),
				model.NewTableCell(vol.Instances.Items()...),
				model.NewTableCell().SetUnit("ms").SetValue(utils.FormatFloat(d.Await.Last()*1000)),
				ioLoadCell,
				space,
			)
			ioLatencyChart.GetOrCreateChart("overview").Feature().AddSeries(device, d.Await)
			ioLatencyChart.
				GetOrCreateChart(device).
				AddSeries("read", timeseries.Div(d.ReadTime, d.ReadOps), "blue").
				AddSeries("write", timeseries.Div(d.WriteTime, d.WriteOps), "amber")

			ioLoadChart.GetOrCreateChart("overview").Feature().AddSeries(device, ioLoad)
			ioLoadChart.GetOrCreateChart(device).
				Stacked().
				AddSeries("read", d.ReadTime, "blue").
				AddSeries("write", d.WriteTime, "amber")

			iopsChart.GetOrCreateChart("overview").Feature().
				AddSeries(device, timeseries.NewAggregate(timeseries.NanSum).Add(d.ReadOps, d.WriteOps))
			iopsChart.GetOrCreateChart(device).Stacked().Sorted().
				AddSeries("read", d.ReadOps, "blue").
				AddSeries("write", d.WriteOps, "amber")

			bandwidthChart.GetOrCreateChart(device).Stacked().Sorted().
				AddSeries("read", d.ReadBytes, "blue").
				AddSeries("written", d.WrittenBytes, "amber")

			spaceChart.GetOrCreateChart(device).Stacked().
				AddSeries("used", vol.UsedBytes).
				SetThreshold("total", vol.CapacityBytes)
		}
	}

	for _, gpu := range node.GPUs {
		gpus := report.GetOrCreateTable("GPU UUID", "Name", "Driver", "vRAM").Group("GPUs", 5)
		mem := model.NewTableCell()
		if last := gpu.TotalMemory.Last(); last > 0 {
			mem.SetValue(humanize.Bytes(uint64(last)))
		}
		gpus.AddRow(model.NewTableCell(gpu.UUID), model.NewTableCell(gpu.Name.Value()), model.NewTableCell(gpu.DriverVersion.Value()), mem)
		report.
			GetOrCreateChartGroup("GPU utilization <selector>, %", nil).
			Group("GPUs", 5).
			GetOrCreateChart("average").
			AddSeries(gpu.UUID, gpu.UsageAverage).Feature()
		report.
			GetOrCreateChartGroup("GPU utilization <selector>, %", nil).
			GetOrCreateChart("peak").
			AddSeries(gpu.UUID, gpu.UsagePeak)
		report.
			GetOrCreateChartGroup("GPU Memory utilization <selector>, %", nil).
			Group("GPUs", 5).
			GetOrCreateChart("average").
			AddSeries(gpu.UUID, gpu.MemoryUsageAverage).Feature()
		report.
			GetOrCreateChartGroup("GPU Memory utilization <selector>, %", nil).
			GetOrCreateChart("peak").
			AddSeries(gpu.UUID, gpu.MemoryUsagePeak).Feature()
		coreChart := report.
			GetOrCreateChartGroup("GPU consumers <selector>, %", nil).
			Group("GPUs", 5).
			GetOrCreateChart(gpu.UUID).Stacked()
		memChart := report.
			GetOrCreateChartGroup("GPU memory consumers <selector>, %", nil).
			Group("GPUs", 5).
			GetOrCreateChart(gpu.UUID).Stacked()
		for _, ci := range gpu.Instances {
			if u := ci.GPUUsage[gpu.UUID]; u != nil {
				coreChart.AddSeries(ci.Name, u.UsageAverage)
				memChart.AddSeries(ci.Name, u.MemoryUsageAverage)
			}
		}
		report.
			GetOrCreateChart("GPU temperature, ℃", nil).
			Group("GPUs", 5).
			AddSeries(gpu.UUID, gpu.Temperature)
		report.
			GetOrCreateChart("GPU power, watts", nil).
			Group("GPUs", 5).
			AddSeries(gpu.UUID, gpu.PowerWatts)

	}

	nodeLogs(w, report, node)

	report.ArrangeWidgets()

	return report
}

func nodeLogs(w *model.World, report *model.AuditReport, node *model.Node) {
	var patterns []*model.LogPatternSummary
	var chart *model.Chart
	for source, bySeverity := range node.LogMessages {
		ps, _ := model.LogPatternSummaries(bySeverity, w.Ctx)
		for _, p := range ps {
			p.Source = source
		}
		patterns = append(patterns, ps...)

		sum := timeseries.NewAggregate(timeseries.NanSum)
		for severity, msgs := range bySeverity {
			if severity >= model.SeverityError {
				sum.Add(msgs.Messages)
			}
		}
		if errors := sum.Get(); errors.Reduce(timeseries.NanSum) > 0 {
			if chart == nil {
				chart = report.GetOrCreateChart("Errors in node logs, events", nil).Group("Logs", 6).Column()
			}
			chart.AddSeries(source, errors)
		}
	}
	if len(patterns) > 0 {
		sort.Slice(patterns, func(i, j int) bool { return patterns[i].Sum > patterns[j].Sum })
		report.AddWidget(&model.Widget{LogPatterns: patterns, Width: "100%"}).InGroup("Logs", 6)
	}
}

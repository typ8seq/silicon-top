// Package mactop decodes the NDJSON stream emitted by
// `mactop --headless --format json` (one JSON object per line) and runs the
// samplers (local process, ssh, replay) that produce it.
//
// The types here mirror mactop's HeadlessOutput struct one to one
// (github.com/metaspartan/mactop internal/app/headless.go, v2.1.x). Optional
// fields (`omitempty` on the mactop side) are pointers or slices so absence is
// observable. Unknown fields are ignored for forward compatibility.
package mactop

import "time"

// Sample is one line of mactop headless output.
type Sample struct {
	Timestamp string `json:"timestamp"`

	Soc     SocMetrics    `json:"soc_metrics"`
	Memory  MemoryMetrics `json:"memory"`
	NetDisk NetDisk       `json:"net_disk"`

	CPUUsage  float64   `json:"cpu_usage"`
	ECPUUsage []float64 `json:"ecpu_usage,omitempty"` // [freq_mhz, active_pct]
	PCPUUsage []float64 `json:"pcpu_usage"`           // [freq_mhz, active_pct]
	SCPUUsage []float64 `json:"scpu_usage,omitempty"` // [freq_mhz, active_pct]

	GPUUsage   float64    `json:"gpu_usage"`
	GPUMetrics GPUMetrics `json:"gpu_metrics"`
	TFLOPsFP32 float64    `json:"tflops_fp32"`
	TFLOPsFP16 float64    `json:"tflops_fp16"`

	DisplayFPS      uint32  `json:"display_fps,omitempty"`
	FrameIntervalMs float64 `json:"frame_interval_ms,omitempty"`

	CoreUsages   []float64  `json:"core_usages"`
	SystemInfo   SystemInfo `json:"system_info"`
	ThermalState string     `json:"thermal_state"`

	Processes    []Process     `json:"processes,omitempty"`
	Ports        []Port        `json:"ports,omitempty"`
	PortsSummary *PortsSummary `json:"ports_summary,omitempty"`
	NetworkLinks NetworkLinks  `json:"network_links"`
	Volumes      []Volume      `json:"volumes,omitempty"`

	Thunderbolt      *Thunderbolt `json:"thunderbolt_info"`
	TBNetBytesInSec  float64      `json:"tb_net_total_bytes_in_per_sec"`
	TBNetBytesOutSec float64      `json:"tb_net_total_bytes_out_per_sec"`
	RDMA             RDMAStatus   `json:"rdma_status"`

	Fans         []Fan        `json:"fans,omitempty"`
	Temperatures []TempGroup  `json:"temperatures,omitempty"`
	Battery      *Battery     `json:"battery,omitempty"`
	PowerSupply  *PowerSupply `json:"power_supply,omitempty"`

	// Extra is not part of mactop's output. Demo fixtures embed it so replays
	// can show what silicon-top otherwise collects itself.
	Extra *Extra `json:"silicon_top_extra,omitempty"`

	// Received is when silicon-top decoded the line. It is not part of the
	// wire format and is set by the decoder.
	Received time.Time `json:"-"`
}

// SocMetrics is mactop's IOReport-derived block (soc_metrics).
type SocMetrics struct {
	CPUPower     float64 `json:"cpu_power"`
	GPUPower     float64 `json:"gpu_power"`
	ANEPower     float64 `json:"ane_power"`
	DRAMPower    float64 `json:"dram_power"`
	GPUSRAMPower float64 `json:"gpu_sram_power"`
	SystemPower  float64 `json:"system_power"`
	TotalPower   float64 `json:"total_power"`

	GPUFreqMHz int32   `json:"gpu_freq_mhz"`
	GPUActive  float64 `json:"gpu_active"`

	EClusterActive  float64 `json:"e_cluster_active"`
	PClusterActive  float64 `json:"p_cluster_active"`
	SClusterActive  float64 `json:"s_cluster_active,omitempty"`
	EClusterFreqMHz int32   `json:"e_cluster_freq_mhz"`
	PClusterFreqMHz int32   `json:"p_cluster_freq_mhz"`
	SClusterFreqMHz int32   `json:"s_cluster_freq_mhz,omitempty"`

	SocTemp float32 `json:"soc_temp"`
	CPUTemp float32 `json:"cpu_temp"`
	GPUTemp float32 `json:"gpu_temp"`

	DRAMReadBW     float64 `json:"dram_read_bw_gbs"`
	DRAMWriteBW    float64 `json:"dram_write_bw_gbs"`
	DRAMBWCombined float64 `json:"dram_bw_combined_gbs"`

	ANEReadBW        float64   `json:"ane_read_bw_gbs"`
	ANEWriteBW       float64   `json:"ane_write_bw_gbs"`
	ANEBWCombined    float64   `json:"ane_bw_combined_gbs"`
	ANEActive        float64   `json:"ane_active"`
	ANEPowered       bool      `json:"ane_powered,omitempty"`
	ANEExclave       bool      `json:"ane_exclave,omitempty"`
	ANEClusterCount  int       `json:"ane_cluster_count,omitempty"`
	ANEClusterActive []float64 `json:"ane_cluster_active,omitempty"`
}

// MemoryMetrics mirrors mactop's memory block. Sizes are bytes.
type MemoryMetrics struct {
	Total      uint64 `json:"total"`
	Used       uint64 `json:"used"`
	Available  uint64 `json:"available"`
	SwapTotal  uint64 `json:"swap_total"`
	SwapUsed   uint64 `json:"swap_used"`
	Compressed uint64 `json:"compressed,omitempty"`
	// PressureLevel is kern.memorystatus_vm_pressure_level: 1 Normal, 2 Warning, 4 Critical.
	PressureLevel  int     `json:"pressure_level"`
	PressureState  string  `json:"pressure_state"`
	PressureApprox float64 `json:"pressure_approx"`
}

// NetDisk holds network and disk rates.
type NetDisk struct {
	OutPacketsPerSec  float64 `json:"out_packets_per_sec"`
	OutBytesPerSec    float64 `json:"out_bytes_per_sec"`
	InPacketsPerSec   float64 `json:"in_packets_per_sec"`
	InBytesPerSec     float64 `json:"in_bytes_per_sec"`
	ReadOpsPerSec     float64 `json:"read_ops_per_sec"`
	WriteOpsPerSec    float64 `json:"write_ops_per_sec"`
	ReadKBytesPerSec  float64 `json:"read_kbytes_per_sec"`
	WriteKBytesPerSec float64 `json:"write_kbytes_per_sec"`
}

// GPUMetrics is the gpu_metrics block.
type GPUMetrics struct {
	FreqMHz       int     `json:"freq_mhz"`
	ActivePercent float64 `json:"active_percent"`
}

// SystemInfo is the static chip description.
type SystemInfo struct {
	Name         string `json:"name"`
	CoreCount    int    `json:"core_count"`
	ECoreCount   int    `json:"e_core_count,omitempty"`
	PCoreCount   int    `json:"p_core_count"`
	SCoreCount   int    `json:"s_core_count,omitempty"`
	GPUCoreCount int    `json:"gpu_core_count"`
}

// Process is one row of the top-20-by-CPU list.
type Process struct {
	PID        int     `json:"pid"`
	Command    string  `json:"command"`
	CPUPercent float64 `json:"cpu_percent"`
	GPUMsPerS  float64 `json:"gpu_ms_per_sec"`
	MemPercent float64 `json:"memory_percent"`
	RSSKB      int64   `json:"rss_kb"`
}

// Port is a listening socket.
type Port struct {
	Port        int    `json:"port"`
	Protocol    string `json:"protocol"`
	Bind        string `json:"bind"`
	PID         int    `json:"pid"`
	User        string `json:"user"`
	Command     string `json:"command"`
	Established int    `json:"established"`
	External    bool   `json:"external"`
}

// PortsSummary is the compact ports overview.
type PortsSummary struct {
	Total    int `json:"total"`
	External int `json:"external"`
	TCP      int `json:"tcp"`
	UDP      int `json:"udp"`
}

// NetworkLinks lists link-layer info.
type NetworkLinks struct {
	Ethernet []EthernetLink `json:"ethernet,omitempty"`
	WiFi     *WiFiLink      `json:"wifi,omitempty"`
}

// EthernetLink is one wired interface.
type EthernetLink struct {
	Name           string `json:"name"`
	LinkUp         bool   `json:"link_up"`
	SpeedMbps      uint64 `json:"speed_mbps"`
	SpeedFormatted string `json:"speed_formatted"`
}

// WiFiLink is the Wi-Fi interface.
type WiFiLink struct {
	Interface  string `json:"interface"`
	PHYMode    string `json:"phy_mode"`
	Generation string `json:"generation"`
	TxRateMbps int    `json:"tx_rate_mbps"`
	Connected  bool   `json:"connected"`
}

// Volume is one mounted disk volume.
type Volume struct {
	Name        string  `json:"name"`
	TotalGB     float64 `json:"total_gb"`
	UsedGB      float64 `json:"used_gb"`
	UsedPercent float64 `json:"used_percent"`
}

// Thunderbolt is the thunderbolt_info block.
type Thunderbolt struct {
	Buses []TBBus `json:"buses"`
}

// TBBus is one Thunderbolt bus.
type TBBus struct {
	Name         string      `json:"name"`
	Status       string      `json:"status"`
	Icon         string      `json:"icon"`
	Speed        string      `json:"speed"`
	DomainUUID   string      `json:"domain_uuid"`
	SwitchUID    string      `json:"switch_uid"`
	ReceptacleID string      `json:"receptacle_id"`
	Devices      []TBDevice  `json:"devices,omitempty"`
	NetworkStats *TBNetStats `json:"network_stats,omitempty"`
}

// TBDevice is a device attached to a bus.
type TBDevice struct {
	Name       string `json:"name"`
	Vendor     string `json:"vendor,omitempty"`
	VendorID   string `json:"vendor_id,omitempty"`
	Mode       string `json:"mode"`
	SwitchUID  string `json:"switch_uid,omitempty"`
	DeviceID   string `json:"device_id,omitempty"`
	InfoString string `json:"info_string"`
}

// TBNetStats is Thunderbolt networking traffic on a bus.
type TBNetStats struct {
	InterfaceName  string  `json:"interface_name"`
	BytesIn        uint64  `json:"bytes_in"`
	BytesOut       uint64  `json:"bytes_out"`
	BytesInPerSec  float64 `json:"bytes_in_per_sec"`
	BytesOutPerSec float64 `json:"bytes_out_per_sec"`
	PacketsIn      uint64  `json:"packets_in"`
	PacketsOut     uint64  `json:"packets_out"`
}

// RDMAStatus is the rdma_status block.
type RDMAStatus struct {
	Available bool         `json:"available"`
	Status    string       `json:"status"`
	Devices   []RDMADevice `json:"devices,omitempty"`
}

// RDMADevice is one RDMA device.
type RDMADevice struct {
	Name      string `json:"name"`
	NodeGUID  string `json:"node_guid"`
	Transport string `json:"transport"`
	PortState string `json:"port_state"`
	ActiveMTU int    `json:"active_mtu"`
	LinkLayer string `json:"link_layer"`
	Interface string `json:"interface,omitempty"`
}

// Fan is one SMC fan.
type Fan struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	RPM       int    `json:"rpm"`
	TargetRPM int    `json:"target_rpm"`
	MinRPM    int    `json:"min_rpm"`
	MaxRPM    int    `json:"max_rpm"`
	Mode      string `json:"mode"`
	// TachReadable is false when the SMC reports a non-zero minimum but the
	// actual-RPM key returned 0: the 0 is an absent reading, not a stopped fan.
	TachReadable bool `json:"tach_readable"`
}

// TempGroup is an averaged sensor category.
type TempGroup struct {
	Group       string  `json:"group"`
	AvgCelsius  float64 `json:"avg_celsius"`
	MinCelsius  float64 `json:"min_celsius"`
	MaxCelsius  float64 `json:"max_celsius"`
	SensorCount int     `json:"sensor_count"`
}

// Battery is present only on machines with a battery.
type Battery struct {
	Present    bool    `json:"present"`
	Percent    *int    `json:"percent,omitempty"`
	Charging   bool    `json:"charging"`
	OnACPower  bool    `json:"on_ac_power"`
	State      string  `json:"state"`
	PowerWatts float64 `json:"power_watts"`
}

// PowerSupply describes the AC adapter / power source.
type PowerSupply struct {
	OnACPower          bool   `json:"on_ac_power"`
	AdapterConnected   bool   `json:"adapter_connected"`
	AdapterWatts       int    `json:"adapter_watts"`
	AdapterDescription string `json:"adapter_description,omitempty"`
	Source             string `json:"source,omitempty"`
}

// AmbientGroup is the temperature group that is shown dimmed and excluded
// from alerting: it measures the room, not the machine.
const AmbientGroup = "Ambient"

// TempGroupOrder is mactop's preferred display order for temperature groups.
// Groups not listed here (for example "Other") sort after these, in the order
// they arrived.
var TempGroupOrder = []string{
	"CPU E-Core", "CPU P-Core", "CPU S-Core", "CPU Core", "CPU Die", "GPU",
	"SoC Package", "Memory", "SSD", "NAND", "NVMe", "Ambient", "VRM", "Board",
	"Thunderbolt", "Wireless", "Display",
}

// Time parses the sample timestamp, falling back to Received when the
// timestamp is missing or malformed.
func (s *Sample) Time() time.Time {
	if t, err := time.Parse(time.RFC3339, s.Timestamp); err == nil {
		return t
	}
	return s.Received
}

// ClusterStat is one CPU cluster's frequency and utilisation.
type ClusterStat struct {
	Name    string // "E", "P", "S"
	FreqMHz float64
	Active  float64 // percent
	Cores   []float64
	Present bool
}

// Clusters splits core_usages by the e/p/s core counts in system_info.
// mactop emits core_usages in hardware order and every shipped Apple Silicon
// part enumerates E cores first, then P, then S. If the counts do not add up
// to len(core_usages) the remainder is attributed to P so nothing is dropped.
func (s *Sample) Clusters() []ClusterStat {
	si := s.SystemInfo
	cores := s.CoreUsages
	n := len(cores)
	e := min(si.ECoreCount, n)
	p := min(si.PCoreCount, n-e)
	sc := min(si.SCoreCount, n-e-p)
	if e+p+sc < n {
		p = n - e - sc
	}

	pair := func(v []float64) (float64, float64) {
		if len(v) >= 2 {
			return v[0], v[1]
		}
		return 0, 0
	}

	var out []ClusterStat
	if si.ECoreCount > 0 || len(s.ECPUUsage) == 2 {
		f, a := pair(s.ECPUUsage)
		out = append(out, ClusterStat{Name: "E", FreqMHz: f, Active: a, Cores: cores[:e], Present: true})
	}
	f, a := pair(s.PCPUUsage)
	out = append(out, ClusterStat{Name: "P", FreqMHz: f, Active: a, Cores: cores[e : e+p], Present: true})
	if si.SCoreCount > 0 || len(s.SCPUUsage) == 2 {
		f, a := pair(s.SCPUUsage)
		out = append(out, ClusterStat{Name: "S", FreqMHz: f, Active: a, Cores: cores[e+p : e+p+sc], Present: true})
	}
	return out
}

// SortedTemperatures returns the temperature groups in TempGroupOrder, with
// unknown groups appended in arrival order.
func (s *Sample) SortedTemperatures() []TempGroup {
	rank := make(map[string]int, len(TempGroupOrder))
	for i, g := range TempGroupOrder {
		rank[g] = i
	}
	out := make([]TempGroup, len(s.Temperatures))
	copy(out, s.Temperatures)
	// insertion sort: n is tiny and stability matters
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && less(rank, out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func less(rank map[string]int, a, b TempGroup) bool {
	ra, oka := rank[a.Group]
	rb, okb := rank[b.Group]
	switch {
	case oka && okb:
		return ra < rb
	case oka:
		return true
	default:
		return false
	}
}

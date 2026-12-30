package metrics

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const HistoryLen = 60

type CoreStat struct {
	ID       int     `json:"id"`
	Cluster  string  `json:"cluster"`    // "S" (0-3) or "G" (4-7)
	UsagePct float64 `json:"usage_pct"`
	CurMHz   int     `json:"cur_mhz"`
	MaxMHz   int     `json:"max_mhz"`
	HwMaxMHz int     `json:"hw_max_mhz"`
	TempC    float64 `json:"temp_c"`
}

type ThermalZone struct {
	Key      string  `json:"key"`
	Label    string  `json:"label"`
	Category string  `json:"category"` // "cpu" | "gpu" | "power" | "soc"
	TempC    float64 `json:"temp_c"`
	WarnC    float64 `json:"warn_c"`
	CritC    float64 `json:"crit_c"`
}

type ScreenState struct {
	ScreenOn      bool   `json:"screen_on"`
	AlwaysOn      bool   `json:"always_on"`
	Page          int    `json:"page"`
	TotalPages    int    `json:"total_pages"`
	BrightnessTag string `json:"brightness_tag"`
	BrightnessVal int    `json:"brightness_val"`
	Orientation   string `json:"orientation"` // "portrait" | "landscape" | "landscape_flip"
}

type Snapshot struct {
	Timestamp time.Time `json:"timestamp"`
	Hostname  string    `json:"hostname"`
	DebianVer string    `json:"debian_ver"`
	Kernel    string    `json:"kernel"`
	UptimeSec int64     `json:"uptime_sec"`
	LoadAvg   string    `json:"load_avg"`
	SSHUser   string    `json:"ssh_user"`

	CPUPct    float64 `json:"cpu_pct"`
	CPUMaxC   float64 `json:"cpu_max_c"`
	Cluster0C float64 `json:"cluster0_c"`
	Cluster1C float64 `json:"cluster1_c"`
	GPUC      float64 `json:"gpu_c"`
	PMICC     float64 `json:"pmic_c"`

	SilverCurMHz int           `json:"silver_cur_mhz"`
	SilverCapMHz int           `json:"silver_cap_mhz"`
	GoldCurMHz   int           `json:"gold_cur_mhz"`
	GoldCapMHz   int           `json:"gold_cap_mhz"`
	ThermalTier  string        `json:"thermal_tier"`
	Cores        []CoreStat    `json:"cores"`
	Thermals     []ThermalZone `json:"thermals"`

	MemUsedMB  int     `json:"mem_used_mb"`
	MemTotalMB int     `json:"mem_total_mb"`
	MemPct     float64 `json:"mem_pct"`
	ZramUsedMB int     `json:"zram_used_mb"`
	ZramTotMB  int     `json:"zram_total_mb"`
	ZramPct    float64 `json:"zram_pct"`

	DiskUsedGB float64 `json:"disk_used_gb"`
	DiskTotGB  float64 `json:"disk_total_gb"`
	DiskPct    float64 `json:"disk_pct"`

	WifiIP   string  `json:"wifi_ip"`
	WifiSSID string  `json:"wifi_ssid"`
	WifiFreq string  `json:"wifi_freq"`
	WifiRSSI string  `json:"wifi_rssi"`
	WifiRate string  `json:"wifi_rate"`
	EthIface string  `json:"eth_iface"`
	EthIP    string  `json:"eth_ip"`
	USBIP    string  `json:"usb_ip"`
	TSIP     string  `json:"tailscale_ip"`
	NetRxBps float64 `json:"net_rx_bps"`
	NetTxBps float64 `json:"net_tx_bps"`
	NetRxTot uint64  `json:"net_rx_total"`
	NetTxTot uint64  `json:"net_tx_total"`

	BatPct     int     `json:"bat_pct"`
	BatStatus  string  `json:"bat_status"`
	BatTempC   float64 `json:"bat_temp_c"`
	BatCurrMA  int     `json:"bat_curr_ma"`
	BatVoltV   float64 `json:"bat_volt_v"`
	PowerWatts float64 `json:"power_watts"`
	ChgMode    string  `json:"chg_mode"`
	TypeCRole  string  `json:"typec_role"`

	UFSControl       string `json:"ufs_control"`
	UFSRpmLvl        string `json:"ufs_rpm_lvl"`
	UFSErrCnt        int    `json:"ufs_err_cnt"`
	WifiCrash        int    `json:"wifi_crash"`
	CPUIdleState1Off int    `json:"cpuidle_state1_off"`
	CPUIdleCoreTotal int    `json:"cpuidle_core_total"`

	Screen ScreenState `json:"screen"`

	Health      map[string]bool   `json:"health"`
	DockerOK    bool              `json:"docker_ok"`
	DockerRun   int               `json:"docker_running"`
	DockerTotal int               `json:"docker_total"`
	Containers  []DockerContainer `json:"containers"`
	TopProcs    []ProcInfo        `json:"top_procs"`

	CPUHistory  []float64 `json:"cpu_history"`
	TempHistory []float64 `json:"temp_history"`
}

type Collector struct {
	mu           sync.RWMutex
	snap         Snapshot
	prevIdle     uint64
	prevTotal    uint64
	prevCoreStat map[int][2]uint64
	prevNetTime  time.Time
	prevRx       uint64
	prevTx       uint64
	procs        *procTracker
	cpuHist      []float64
	tempHist     []float64
	lastDocker   time.Time
	lastVerySlow time.Time
	sshUser      string
	kernel       string
	debianVer    string
}

func NewCollector() *Collector {
	c := &Collector{
		procs:        newProcTracker(),
		prevCoreStat: make(map[int][2]uint64, 8),
		cpuHist:      make([]float64, 0, HistoryLen),
		tempHist:     make([]float64, 0, HistoryLen),
		sshUser:      detectSSHUser(),
		kernel:       detectKernel(),
		debianVer:    readTrim("/etc/debian_version", "13"),
	}
	c.snap.Health = make(map[string]bool)
	c.Sample()
	return c
}

func (c *Collector) SetScreenState(st ScreenState) {
	c.mu.Lock()
	c.snap.Screen = st
	c.mu.Unlock()
}

func (c *Collector) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	cp := c.snap
	cp.Cores = append([]CoreStat(nil), c.snap.Cores...)
	cp.Thermals = append([]ThermalZone(nil), c.snap.Thermals...)
	cp.CPUHistory = append([]float64(nil), c.snap.CPUHistory...)
	cp.TempHistory = append([]float64(nil), c.snap.TempHistory...)
	cp.Containers = append([]DockerContainer(nil), c.snap.Containers...)
	cp.TopProcs = append([]ProcInfo(nil), c.snap.TopProcs...)
	cp.Health = make(map[string]bool, len(c.snap.Health))
	for k, v := range c.snap.Health {
		cp.Health[k] = v
	}
	return cp
}

func (c *Collector) Sample() {
	now := time.Now()
	s := c.snap
	s.Timestamp = now
	if h, err := os.Hostname(); err == nil {
		s.Hostname = h
	}
	s.Kernel = c.kernel
	s.DebianVer = c.debianVer
	s.SSHUser = c.sshUser

	if up := strings.Fields(readTrim("/proc/uptime", "0")); len(up) > 0 {
		if f, err := strconv.ParseFloat(up[0], 64); err == nil {
			s.UptimeSec = int64(f)
		}
	}
	if ld := strings.Fields(readTrim("/proc/loadavg", "0 0 0")); len(ld) >= 3 {
		s.LoadAvg = ld[0] + " " + ld[1] + " " + ld[2]
	}

	totalJiffies, idleJiffies, coreStats := readCPUStats()
	if c.prevTotal > 0 && totalJiffies > c.prevTotal {
		dt := float64(totalJiffies - c.prevTotal)
		di := float64(idleJiffies - c.prevIdle)
		s.CPUPct = clampPct((dt - di) * 100.0 / dt)
	}
	c.prevTotal = totalJiffies
	c.prevIdle = idleJiffies

	memMap := readMemInfo()
	memTotKB := memMap["MemTotal"]
	memAvailKB := memMap["MemAvailable"]
	swapTotKB := memMap["SwapTotal"]
	swapFreeKB := memMap["SwapFree"]
	s.MemTotalMB = int(memTotKB / 1024)
	if memTotKB >= memAvailKB {
		s.MemUsedMB = int((memTotKB - memAvailKB) / 1024)
	}
	if memTotKB > 0 {
		s.MemPct = float64(memTotKB-memAvailKB) * 100.0 / float64(memTotKB)
	}
	s.ZramTotMB = int(swapTotKB / 1024)
	if swapTotKB >= swapFreeKB {
		s.ZramUsedMB = int((swapTotKB - swapFreeKB) / 1024)
	}
	if swapTotKB > 0 {
		s.ZramPct = float64(swapTotKB-swapFreeKB) * 100.0 / float64(swapTotKB)
	}

	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err == nil && st.Blocks > 0 {
		tot := float64(st.Blocks) * float64(st.Bsize)
		free := float64(st.Bfree) * float64(st.Bsize)
		s.DiskTotGB = tot / (1024 * 1024 * 1024)
		s.DiskUsedGB = (tot - free) / (1024 * 1024 * 1024)
		s.DiskPct = (tot - free) * 100.0 / tot
	}

	var coreTemps map[int]float64
	s.CPUMaxC, s.Cluster0C, s.Cluster1C, s.GPUC, s.PMICC, coreTemps, s.Thermals = readThermals()
	s.Cores = c.buildCoreStats(coreStats, coreTemps)
	s.SilverCurMHz = readInt("/sys/devices/system/cpu/cpufreq/policy0/scaling_cur_freq") / 1000
	s.SilverCapMHz = readInt("/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq") / 1000
	s.GoldCurMHz = readInt("/sys/devices/system/cpu/cpufreq/policy4/scaling_cur_freq") / 1000
	s.GoldCapMHz = readInt("/sys/devices/system/cpu/cpufreq/policy4/scaling_max_freq") / 1000
	switch {
	case s.GoldCapMHz >= 2600:
		s.ThermalTier = "T0 BOOST"
	case s.GoldCapMHz >= 2100:
		s.ThermalTier = "T1 PERF"
	case s.GoldCapMHz >= 1700:
		s.ThermalTier = "T2 STEADY"
	case s.GoldCapMHz >= 1300:
		s.ThermalTier = "T3 PROT"
	default:
		s.ThermalTier = "T4 CRIT"
	}

	s.BatPct = readInt("/sys/class/power_supply/qcom-battery/capacity")
	s.BatStatus = readTrim("/sys/class/power_supply/qcom-battery/status", "?")
	s.BatTempC = float64(readInt("/sys/class/power_supply/qcom-battery/temp")) / 10.0
	s.BatCurrMA = readInt("/sys/class/power_supply/qcom-battery/current_now") / 1000
	s.BatVoltV = float64(readInt("/sys/class/power_supply/qcom-battery/voltage_now")) / 1000000.0
	s.PowerWatts = (s.BatVoltV * float64(s.BatCurrMA)) / 1000.0
	s.ChgMode = extractBracket(readTrim("/sys/class/power_supply/pmi8998-charger/charge_behaviour", "?"))
	s.TypeCRole = extractBracket(readTrim("/sys/class/typec/port0/power_role", "?"))

	s.UFSControl = readTrim("/sys/bus/platform/devices/1d84000.ufshc/power/control", "?")
	s.UFSRpmLvl = readTrim("/sys/bus/platform/devices/1d84000.ufshc/rpm_lvl", "?")
	s.CPUIdleState1Off, s.CPUIdleCoreTotal = readCPUIdleState1()

	s.WifiIP = getIfaceIPv4("wlan0")
	s.EthIface, s.EthIP = detectWiredIface()
	s.USBIP = getIfaceIPv4("usb0")
	s.TSIP = getIfaceIPv4("tailscale0")
	if rssi := readProcWirelessRSSI("wlan0"); rssi != "" {
		s.WifiRSSI = rssi
	}
	rx, tx := readNetDev("wlan0")
	s.NetRxTot, s.NetTxTot = rx, tx
	if !c.prevNetTime.IsZero() {
		dt := now.Sub(c.prevNetTime).Seconds()
		if dt > 0.2 {
			if rx >= c.prevRx {
				s.NetRxBps = float64(rx-c.prevRx) / dt
			}
			if tx >= c.prevTx {
				s.NetTxBps = float64(tx-c.prevTx) / dt
			}
		}
	}
	c.prevNetTime = now
	c.prevRx, c.prevTx = rx, tx

	// Native /proc top processes (zero subprocess fork)
	s.TopProcs = c.procs.Sample(totalJiffies, memTotKB, 8)

	c.cpuHist = appendRing(c.cpuHist, s.CPUPct, HistoryLen)
	c.tempHist = appendRing(c.tempHist, s.CPUMaxC, HistoryLen)
	s.CPUHistory = c.cpuHist
	s.TempHistory = c.tempHist

	// Zero-fork Docker socket poll every 3s
	if now.Sub(c.lastDocker) >= 3*time.Second || c.lastDocker.IsZero() {
		c.lastDocker = now
		containers, ok := FetchDockerContainers()
		s.DockerOK = ok
		s.Containers = containers
		s.DockerTotal = len(containers)
		run := 0
		for _, ct := range containers {
			if ct.State == "running" {
				run++
			}
		}
		s.DockerRun = run

		// Zero-fork health checks via /proc & sysfs
		hasSSH, hasTS, hasThm := checkDaemonsInProc()
		_, chgTimerErr := os.Stat("/etc/systemd/system/timers.target.wants/mi8-charge-guard.timer")
		s.Health = map[string]bool{
			"UFS": s.UFSControl == "on",
			"CHG": chgTimerErr == nil && s.ChgMode != "?",
			"THM": hasThm,
			"SSH": hasSSH,
			"DKR": ok,
			"TS":  hasTS,
		}
	}

	// Rare external probes (only every 30s -> eliminates 4s CPU spikes completely!)
	if now.Sub(c.lastVerySlow) >= 30*time.Second || c.lastVerySlow.IsZero() {
		c.lastVerySlow = now
		ssid, freq, rssi, rate := probeWifiLink()
		s.WifiSSID, s.WifiFreq, s.WifiRate = ssid, freq, rate
		if s.WifiRSSI == "" || s.WifiRSSI == "-" {
			s.WifiRSSI = rssi
		}
		s.UFSErrCnt, s.WifiCrash = probeKernelErrors()
	}

	c.mu.Lock()
	s.Screen = c.snap.Screen
	c.snap = s
	c.mu.Unlock()
}

func appendRing(buf []float64, v float64, maxLen int) []float64 {
	if len(buf) >= maxLen {
		copy(buf, buf[1:])
		buf[len(buf)-1] = v
		return buf
	}
	return append(buf, v)
}

func readTrim(path, def string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return def
	}
	return strings.TrimSpace(string(b))
}

func readInt(path string) int {
	v, _ := strconv.Atoi(readTrim(path, "0"))
	return v
}

func extractBracket(s string) string {
	l := strings.IndexByte(s, '[')
	r := strings.IndexByte(s, ']')
	if l >= 0 && r > l {
		return s[l+1 : r]
	}
	return s
}

func detectKernel() string {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		return "?"
	}
	buf := make([]byte, 0, len(u.Release))
	for _, b := range u.Release {
		if b == 0 {
			break
		}
		buf = append(buf, byte(b))
	}
	return string(buf)
}

func detectSSHUser() string {
	if u := strings.TrimSpace(os.Getenv("MI8_SSH_USER")); u != "" {
		return u
	}
	// Map locked/nologin users from /etc/passwd so we skip disabled default accounts like mobian
	loginShell := make(map[string]bool)
	if pb, err := os.ReadFile("/etc/passwd"); err == nil {
		for _, line := range strings.Split(string(pb), "\n") {
			f := strings.Split(line, ":")
			if len(f) >= 7 {
				sh := strings.TrimSpace(f[6])
				if !strings.HasSuffix(sh, "nologin") && !strings.HasSuffix(sh, "false") {
					loginShell[f[0]] = true
				}
			}
		}
	}
	if b, err := os.ReadFile("/etc/group"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "sudo:") {
				parts := strings.Split(line, ":")
				if len(parts) >= 4 {
					for _, m := range strings.Split(parts[3], ",") {
						m = strings.TrimSpace(m)
						if m != "" && loginShell[m] {
							return m
						}
					}
				}
			}
		}
	}
	return "root"
}

func checkDaemonsInProc() (hasSSH, hasTS, hasThm bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		comm := readTrim("/proc/"+e.Name()+"/comm", "")
		switch comm {
		case "sshd":
			hasSSH = true
		case "tailscaled":
			hasTS = true
		case "python3":
			if cmd, err := os.ReadFile("/proc/" + e.Name() + "/cmdline"); err == nil {
				if strings.Contains(string(cmd), "mi8-thermal-guard") {
					hasThm = true
				}
			}
		}
	}
	return
}

func readProcWirelessRSSI(iface string) string {
	b, err := os.ReadFile("/proc/net/wireless")
	if err != nil {
		return ""
	}
	prefix := iface + ":"
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) {
			f := strings.Fields(strings.TrimPrefix(line, prefix))
			if len(f) >= 3 {
				lvl := strings.TrimSuffix(f[2], ".")
				return lvl + " dBm"
			}
		}
	}
	return ""
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func readCPUStats() (uint64, uint64, map[int][2]uint64) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, nil
	}
	return parseCPUStats(string(b))
}

func parseCPUStats(content string) (uint64, uint64, map[int][2]uint64) {
	var totalAll, idleAll uint64
	cores := make(map[int][2]uint64, 8)
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "cpu") {
			if totalAll > 0 {
				break
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 8 {
			continue
		}
		var total, idle uint64
		for i := 1; i < len(fields) && i < 11; i++ {
			v, _ := strconv.ParseUint(fields[i], 10, 64)
			total += v
			if i == 4 || i == 5 {
				idle += v
			}
		}
		if fields[0] == "cpu" {
			totalAll, idleAll = total, idle
		} else if id, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu")); err == nil && id >= 0 {
			cores[id] = [2]uint64{total, idle}
		}
	}
	return totalAll, idleAll, cores
}

func (c *Collector) buildCoreStats(coreStats map[int][2]uint64, coreTemps map[int]float64) []CoreStat {
	n := len(coreStats)
	if n == 0 {
		n = 8
	}
	ids := make([]int, 0, n)
	if len(coreStats) > 0 {
		for id := range coreStats {
			ids = append(ids, id)
		}
		sort.Ints(ids)
	} else {
		for i := 0; i < 8; i++ {
			ids = append(ids, i)
		}
	}

	out := make([]CoreStat, 0, len(ids))
	for _, id := range ids {
		cur, hasCur := coreStats[id]
		var pct float64
		if hasCur {
			if prev, ok := c.prevCoreStat[id]; ok && cur[0] > prev[0] {
				dt := float64(cur[0] - prev[0])
				di := float64(cur[1] - prev[1])
				pct = clampPct((dt - di) * 100.0 / dt)
			}
			c.prevCoreStat[id] = cur
		}
		cluster := "S"
		if id >= 4 {
			cluster = "G"
		}
		base := fmt.Sprintf("/sys/devices/system/cpu/cpu%d/cpufreq", id)
		out = append(out, CoreStat{
			ID:       id,
			Cluster:  cluster,
			UsagePct: pct,
			CurMHz:   readInt(base+"/scaling_cur_freq") / 1000,
			MaxMHz:   readInt(base+"/scaling_max_freq") / 1000,
			HwMaxMHz: readInt(base+"/cpuinfo_max_freq") / 1000,
			TempC:    coreTemps[id],
		})
	}
	return out
}

func readCPUIdleState1() (disabled, total int) {
	cpus, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*")
	for _, c := range cpus {
		p := filepath.Join(c, "cpuidle", "state1", "disable")
		if b, err := os.ReadFile(p); err == nil {
			total++
			if strings.TrimSpace(string(b)) == "1" {
				disabled++
			}
		}
	}
	return
}

func detectWiredIface() (string, string) {
	ifcs, err := net.Interfaces()
	if err != nil {
		return "", "down"
	}
	for _, ifc := range ifcs {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		n := ifc.Name
		if !strings.HasPrefix(n, "enx") && !strings.HasPrefix(n, "eth") && !strings.HasPrefix(n, "enp") {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				return n, ipn.IP.String()
			}
		}
	}
	return "", "down"
}

func readMemInfo() map[string]uint64 {
	m := make(map[string]uint64)
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return m
	}
	for _, line := range strings.Split(string(b), "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		f := strings.Fields(parts[1])
		if len(f) > 0 {
			v, _ := strconv.ParseUint(f[0], 10, 64)
			m[parts[0]] = v
		}
	}
	return m
}

type thermalSpec struct {
	label    string
	category string
	warn     float64
	crit     float64
	order    int
}

var thermalCatalog = map[string]thermalSpec{
	"cluster0-thermal":   {"Cluster0 Silver", "cpu", 65, 85, 10},
	"cluster1-thermal":   {"Cluster1 Gold", "cpu", 65, 85, 11},
	"gpu-top-thermal":    {"GPU Top (Adreno)", "gpu", 60, 80, 20},
	"gpu-bottom-thermal": {"GPU Bottom", "gpu", 60, 80, 21},
	"qcom-battery":       {"Battery", "power", 40, 44, 30},
	"pm8998-thermal":     {"PM8998 PMIC", "power", 55, 75, 31},
	"mem-thermal":        {"LPDDR4X Mem", "soc", 60, 78, 40},
	"wlan-thermal":       {"WLAN (ath10k)", "soc", 65, 85, 41},
	"aoss0-thermal":      {"AOSS 0", "soc", 70, 85, 50},
	"aoss1-thermal":      {"AOSS 1", "soc", 70, 85, 51},
	"modem-thermal":      {"Modem", "soc", 65, 80, 52},
	"q6-modem-thermal":   {"Q6 Modem", "soc", 65, 80, 53},
	"q6-hvx-thermal":     {"Q6 HVX DSP", "soc", 65, 80, 54},
	"camera-thermal":     {"Camera ISP", "soc", 65, 80, 55},
	"video-thermal":      {"Video Codec", "soc", 65, 80, 56},
}

func classifyThermal(ty string, tempC float64) (ThermalZone, int, bool) {
	if spec, ok := thermalCatalog[ty]; ok {
		return ThermalZone{
			Key:      ty,
			Label:    spec.label,
			Category: spec.category,
			TempC:    tempC,
			WarnC:    spec.warn,
			CritC:    spec.crit,
		}, spec.order, true
	}
	// Skip individual cpuN-thermal here since they are already attached to Cores[0..7]
	if strings.HasPrefix(ty, "cpu") && strings.HasSuffix(ty, "-thermal") {
		return ThermalZone{}, 0, false
	}
	if ty == "" {
		return ThermalZone{}, 0, false
	}
	lbl := strings.TrimSuffix(ty, "-thermal")
	return ThermalZone{
		Key:      ty,
		Label:    lbl,
		Category: "soc",
		TempC:    tempC,
		WarnC:    65,
		CritC:    85,
	}, 90, true
}

func readThermals() (cpuMax, c0, c1, gpu, pmic float64, coreTemps map[int]float64, all []ThermalZone) {
	coreTemps = make(map[int]float64, 8)
	type orderedZone struct {
		z     ThermalZone
		order int
	}
	var list []orderedZone

	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, z := range zones {
		ty := readTrim(filepath.Join(z, "type"), "")
		v := float64(readInt(filepath.Join(z, "temp"))) / 1000.0
		if strings.HasPrefix(ty, "cpu") && strings.HasSuffix(ty, "-thermal") {
			idStr := strings.TrimSuffix(strings.TrimPrefix(ty, "cpu"), "-thermal")
			if id, err := strconv.Atoi(idStr); err == nil {
				coreTemps[id] = v
			}
		}
		if strings.HasPrefix(ty, "cpu") || strings.HasPrefix(ty, "cluster") {
			if v > cpuMax {
				cpuMax = v
			}
		}
		switch ty {
		case "cluster0-thermal":
			c0 = v
		case "cluster1-thermal":
			c1 = v
		case "gpu-top-thermal":
			gpu = v
		case "pm8998-thermal":
			pmic = v
		}
		if tz, ord, ok := classifyThermal(ty, v); ok {
			list = append(list, orderedZone{z: tz, order: ord})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].order != list[j].order {
			return list[i].order < list[j].order
		}
		return list[i].z.Key < list[j].z.Key
	})
	all = make([]ThermalZone, len(list))
	for i, item := range list {
		all[i] = item.z
	}
	return
}

func getIfaceIPv4(name string) string {
	ifc, err := net.InterfaceByName(name)
	if err != nil {
		return "down"
	}
	addrs, err := ifc.Addrs()
	if err != nil {
		return "down"
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
			return ipn.IP.String()
		}
	}
	return "down"
}

func readNetDev(iface string) (uint64, uint64) {
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	prefix := iface + ":"
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) {
			f := strings.Fields(strings.TrimPrefix(line, prefix))
			if len(f) >= 9 {
				rx, _ := strconv.ParseUint(f[0], 10, 64)
				tx, _ := strconv.ParseUint(f[8], 10, 64)
				return rx, tx
			}
		}
	}
	return 0, 0
}

func probeWifiLink() (ssid, freq, rssi, rate string) {
	ssid, freq, rssi, rate = "-", "-", "-", "-"
	out, err := exec.Command("iw", "dev", "wlan0", "link").Output()
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "SSID:"):
			ssid = strings.TrimSpace(strings.TrimPrefix(l, "SSID:"))
		case strings.HasPrefix(l, "freq:"):
			freq = strings.SplitN(strings.TrimSpace(strings.TrimPrefix(l, "freq:")), ".", 2)[0] + "MHz"
		case strings.HasPrefix(l, "signal:"):
			rssi = strings.TrimSpace(strings.TrimPrefix(l, "signal:"))
		case strings.HasPrefix(l, "rx bitrate:"):
			f := strings.Fields(strings.TrimPrefix(l, "rx bitrate:"))
			if len(f) >= 2 {
				rate = f[0] + " " + f[1]
			}
		}
	}
	return
}

func probeKernelErrors() (int, int) {
	out, err := exec.Command("dmesg").Output()
	if err != nil {
		return 0, 0
	}
	s := string(out)
	return strings.Count(s, "ufshcd_err_handler started"), strings.Count(s, "firmware crashed")
}

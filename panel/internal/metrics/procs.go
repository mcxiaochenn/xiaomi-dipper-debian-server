package metrics

import (
	"os"
	"sort"
	"strconv"
	"strings"
)

type ProcInfo struct {
	PID    int     `json:"pid"`
	Comm   string  `json:"comm"`
	CPUPct float64 `json:"cpu_pct"`
	MemPct float64 `json:"mem_pct"`
}

type procTracker struct {
	prevTotal uint64
	prevTicks map[int]uint64
}

func newProcTracker() *procTracker {
	return &procTracker{prevTicks: make(map[int]uint64)}
}

func (pt *procTracker) Sample(totalJiffies uint64, memTotalKB uint64, limit int) []ProcInfo {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	dTotal := float64(totalJiffies - pt.prevTotal)
	if dTotal <= 0 {
		dTotal = 1
	}
	pageKB := uint64(os.Getpagesize() / 1024)
	if pageKB == 0 {
		pageKB = 4
	}
	if memTotalKB == 0 {
		memTotalKB = 1
	}

	curTicks := make(map[int]uint64, len(pt.prevTicks))
	list := make([]ProcInfo, 0, 64)

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		raw, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		s := string(raw)
		lpar := strings.IndexByte(s, '(')
		rpar := strings.LastIndexByte(s, ')')
		if lpar < 0 || rpar <= lpar+1 || rpar+2 >= len(s) {
			continue
		}
		comm := s[lpar+1 : rpar]
		fields := strings.Fields(s[rpar+2:])
		if len(fields) < 22 {
			continue
		}
		utime, _ := strconv.ParseUint(fields[11], 10, 64)
		stime, _ := strconv.ParseUint(fields[12], 10, 64)
		rssPages, _ := strconv.ParseUint(fields[21], 10, 64)
		ticks := utime + stime
		curTicks[pid] = ticks

		var cpuPct float64
		if prev, ok := pt.prevTicks[pid]; ok && ticks >= prev && pt.prevTotal > 0 {
			// Multiply by 800 (8 cores) so per-process % matches `ps`/`top` semantics
			cpuPct = float64(ticks-prev) * 800.0 / dTotal
		}
		memPct := float64(rssPages*pageKB) * 100.0 / float64(memTotalKB)
		if cpuPct > 0.05 || memPct > 0.2 {
			list = append(list, ProcInfo{
				PID:    pid,
				Comm:   comm,
				CPUPct: cpuPct,
				MemPct: memPct,
			})
		}
	}

	pt.prevTotal = totalJiffies
	pt.prevTicks = curTicks

	sort.Slice(list, func(i, j int) bool {
		if list[i].CPUPct != list[j].CPUPct {
			return list[i].CPUPct > list[j].CPUPct
		}
		return list[i].MemPct > list[j].MemPct
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list
}

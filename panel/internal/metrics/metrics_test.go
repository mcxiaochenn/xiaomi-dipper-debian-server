package metrics

import "testing"

func TestParseCPUStats(t *testing.T) {
	sample := `cpu  100 10 50 800 40 0 0 0 0 0
cpu0 10 2 5 80 3 0 0 0 0 0
cpu4 40 0 10 45 5 0 0 0 0 0
cpu7 50 0 20 30 0 0 0 0 0 0
intr 12345
`
	tot, idle, cores := parseCPUStats(sample)
	if tot != 1000 || idle != 840 {
		t.Fatalf("unexpected total/idle: got (%d, %d), want (1000, 840)", tot, idle)
	}
	if len(cores) != 3 {
		t.Fatalf("expected 3 cores, got %d", len(cores))
	}
	if cores[4] != [2]uint64{100, 50} {
		t.Fatalf("unexpected cpu4 stats: got %v, want [100 50]", cores[4])
	}
	if cores[7] != [2]uint64{100, 30} {
		t.Fatalf("unexpected cpu7 stats: got %v, want [100 30]", cores[7])
	}
}

func TestClassifyThermal(t *testing.T) {
	tz, ord, ok := classifyThermal("gpu-top-thermal", 55.2)
	if !ok || tz.Category != "gpu" || tz.Label != "GPU Top (Adreno)" || ord != 20 {
		t.Fatalf("unexpected gpu classification: %+v ord=%d ok=%v", tz, ord, ok)
	}
	if _, _, ok := classifyThermal("cpu5-thermal", 80.0); ok {
		t.Fatalf("individual cpuN-thermal should be skipped from Thermals list")
	}
	tzBat, _, ok := classifyThermal("qcom-battery", 41.8)
	if !ok || tzBat.Category != "power" || tzBat.WarnC != 40 {
		t.Fatalf("unexpected battery classification: %+v ok=%v", tzBat, ok)
	}
}

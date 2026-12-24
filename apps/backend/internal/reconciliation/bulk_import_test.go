package reconciliation

import (
	"testing"
)

func TestBulkImportAndBatchTimeSeries(t *testing.T) {
	equipmentCSV := `area,code,name,type
Area1,U1,Mixer,mixer
Area1,U2,Reactor,reactor
`
	// U1: +F1 -S1 -S2 = 0
	// U2: +S1 +S2 -P1 = 0
	streamsCSV := `tag,source,target,unit,tolerance_pct,unit_cost
F1,EXT_IN,U1,t/h,1.0,10.0
S1,U1,U2,t/h,1.0,5.0
S2,U1,U2,t/h,1.0,5.0
P1,U2,EXT_OUT,t/h,1.0,20.0
`

	topo, err := ParseTopologyCSV(equipmentCSV, streamsCSV)
	if err != nil {
		t.Fatalf("ParseTopologyCSV failed: %v", err)
	}

	if len(topo.Nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(topo.Nodes))
	}
	if len(topo.Edges) != 4 {
		t.Fatalf("expected 4 edges, got %d", len(topo.Edges))
	}

	rows, cols := topo.Constraints.Dims()
	if rows != 2 || cols != 4 {
		t.Fatalf("expected 2x4 constraint matrix, got %dx%d", rows, cols)
	}
	if _, err := ValidateConstraints(topo.Constraints); err != nil {
		t.Fatalf("expected valid full-rank constraint matrix, got: %v", err)
	}

	// Verify incidence values for U1 (+F1 -S1 -S2 = 0) and U2 (+S1 +S2 -P1 = 0).
	expectedU1 := []float64{1, -1, -1, 0}
	expectedU2 := []float64{0, 1, 1, -1}
	for c := 0; c < 4; c++ {
		if topo.Constraints.At(0, c) != expectedU1[c] {
			t.Errorf("U1 col %d: expected %v, got %v", c, expectedU1[c], topo.Constraints.At(0, c))
		}
		if topo.Constraints.At(1, c) != expectedU2[c] {
			t.Errorf("U2 col %d: expected %v, got %v", c, expectedU2[c], topo.Constraints.At(1, c))
		}
	}

	// 3-row batch time-series where meter S1 consistently has a +15 gross error.
	// True flows: F1=100, S1=60, S2=40, P1=100.
	batchCSV := `timestamp,F1,S1,S2,P1
2026-12-24T10:00:00Z,100.1,75.0,39.9,100.0
2026-12-24T11:00:00Z,99.9,76.0,40.1,100.2
2026-12-24T12:00:00Z,100.2,74.5,40.0,99.8
`

	report, err := RunBatchTimeSeriesCSV(batchCSV, topo.StreamOrder, topo.Tolerances, topo.Constraints, 0.05)
	if err != nil {
		t.Fatalf("RunBatchTimeSeriesCSV failed: %v", err)
	}

	if len(report.Rows) != 3 {
		t.Fatalf("expected 3 batch rows, got %d", len(report.Rows))
	}
	for i, row := range report.Rows {
		if !row.Consistent {
			t.Errorf("row %d (%s): expected consistent after gross error elimination", i, row.Timestamp)
		}
	}

	if len(report.MeterReliability) != 4 {
		t.Fatalf("expected 4 meters in reliability summary, got %d", len(report.MeterReliability))
	}
	top := report.MeterReliability[0]
	if top.Tag != "S1" {
		t.Fatalf("expected S1 to rank #1 in MeterReliability, got %q (%+v)", top.Tag, report.MeterReliability)
	}
	if top.OutlierCount != 3 {
		t.Errorf("expected S1 OutlierCount=3, got %d", top.OutlierCount)
	}
	if top.MeanAbsDeltaPct < 10.0 {
		t.Errorf("expected S1 MeanAbsDeltaPct > 10%%, got %.2f%%", top.MeanAbsDeltaPct)
	}
}

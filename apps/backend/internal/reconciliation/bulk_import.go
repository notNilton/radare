package reconciliation

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"gonum.org/v1/gonum/mat"
)

// ImportedNode represents a process unit or balance node parsed from equipment.csv.
type ImportedNode struct {
	Area string `json:"area"`
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// ImportedEdge represents a process stream parsed from streams.csv.
type ImportedEdge struct {
	Tag          string  `json:"tag"`
	Source       string  `json:"source"`
	Target       string  `json:"target"`
	Unit         string  `json:"unit"`
	TolerancePct float64 `json:"tolerance_pct"`
	UnitCost     float64 `json:"unit_cost"`
}

// ImportedTopology holds the parsed plant nodes, edges, and incidence constraint matrix.
type ImportedTopology struct {
	Nodes           []ImportedNode `json:"nodes"`
	Edges           []ImportedEdge `json:"edges"`
	StreamOrder     []string       `json:"stream_order"`
	Tolerances      []float64      `json:"tolerances"`
	ConstraintsRows [][]float64    `json:"constraints"`
	Constraints     *mat.Dense     `json:"-"`
}

// BatchRowResult holds reconciliation and gross-error detection results for one timestamp row.
type BatchRowResult struct {
	Timestamp           string                `json:"timestamp"`
	Measured            []float64             `json:"measured"`
	Reconciled          []float64             `json:"reconciled"`
	AbsDeltaPct         []float64             `json:"abs_delta_pct"`
	ChiSquare           float64               `json:"chi_square"`
	CriticalValue       float64               `json:"critical_value"`
	Consistent          bool                  `json:"consistent"`
	OutlierTags         []string              `json:"outlier_tags"`
	Classifications     []ErrorClassification `json:"classifications"`
	InitialGlobalTest   GlobalTestResult      `json:"initial_global_test"`
	FinalGlobalTest     GlobalTestResult      `json:"final_global_test"`
}

// MeterReliability summarizes how frequently a meter was flagged as an outlier
// and its mean absolute percentage adjustment across a batch time-series run.
type MeterReliability struct {
	Tag             string  `json:"tag"`
	OutlierCount    int     `json:"outlier_count"`
	RowCount        int     `json:"row_count"`
	OutlierRatePct  float64 `json:"outlier_rate_pct"`
	MeanAbsDeltaPct float64 `json:"mean_abs_delta_pct"`
}

// BatchTimeSeriesReport aggregates per-timestamp results and ranked meter reliability.
type BatchTimeSeriesReport struct {
	Rows             []BatchRowResult   `json:"rows"`
	MeterReliability []MeterReliability `json:"meter_reliability"`
}

func readCSVRecords(data string) ([][]string, error) {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(data)))
	r.TrimLeadingSpace = true
	var records [][]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		allEmpty := true
		for i := range rec {
			rec[i] = strings.TrimSpace(rec[i])
			if rec[i] != "" {
				allEmpty = false
			}
		}
		if !allEmpty {
			records = append(records, rec)
		}
	}
	return records, nil
}

func indexHeaders(header []string) map[string]int {
	idx := make(map[string]int, len(header))
	for i, h := range header {
		idx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	return idx
}

func requireColumns(hdr map[string]int, cols ...string) error {
	for _, c := range cols {
		if _, ok := hdr[c]; !ok {
			return fmt.Errorf("coluna obrigatória ausente no CSV: %s", c)
		}
	}
	return nil
}

// ParseTopologyCSV parses equipment.csv (area,code,name,type) and
// streams.csv (tag,source,target,unit,tolerance_pct,unit_cost) into Nodes, Edges,
// and a full-row-rank incidence Constraints matrix (*mat.Dense).
func ParseTopologyCSV(equipmentCSV, streamsCSV string) (*ImportedTopology, error) {
	eqRecords, err := readCSVRecords(equipmentCSV)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler equipment.csv: %w", err)
	}
	if len(eqRecords) < 2 {
		return nil, errors.New("equipment.csv deve conter cabeçalho e ao menos um equipamento")
	}
	eqHdr := indexHeaders(eqRecords[0])
	if err := requireColumns(eqHdr, "area", "code", "name", "type"); err != nil {
		return nil, fmt.Errorf("equipment.csv: %w", err)
	}

	nodes := make([]ImportedNode, 0, len(eqRecords)-1)
	nodeIndex := make(map[string]int, len(eqRecords)-1)
	for rowIdx, rec := range eqRecords[1:] {
		code := rec[eqHdr["code"]]
		if code == "" {
			return nil, fmt.Errorf("equipment.csv linha %d: 'code' não pode ser vazio", rowIdx+2)
		}
		if _, exists := nodeIndex[code]; exists {
			return nil, fmt.Errorf("equipment.csv linha %d: código duplicado %q", rowIdx+2, code)
		}
		nodeIndex[code] = len(nodes)
		nodes = append(nodes, ImportedNode{
			Area: rec[eqHdr["area"]],
			Code: code,
			Name: rec[eqHdr["name"]],
			Type: rec[eqHdr["type"]],
		})
	}

	stRecords, err := readCSVRecords(streamsCSV)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler streams.csv: %w", err)
	}
	if len(stRecords) < 2 {
		return nil, errors.New("streams.csv deve conter cabeçalho e ao menos uma corrente")
	}
	stHdr := indexHeaders(stRecords[0])
	if err := requireColumns(stHdr, "tag", "source", "target", "unit", "tolerance_pct", "unit_cost"); err != nil {
		return nil, fmt.Errorf("streams.csv: %w", err)
	}

	edges := make([]ImportedEdge, 0, len(stRecords)-1)
	streamOrder := make([]string, 0, len(stRecords)-1)
	tolerances := make([]float64, 0, len(stRecords)-1)
	seenTags := make(map[string]bool, len(stRecords)-1)

	for rowIdx, rec := range stRecords[1:] {
		tag := rec[stHdr["tag"]]
		if tag == "" {
			return nil, fmt.Errorf("streams.csv linha %d: 'tag' não pode ser vazio", rowIdx+2)
		}
		if seenTags[tag] {
			return nil, fmt.Errorf("streams.csv linha %d: tag duplicada %q", rowIdx+2, tag)
		}
		seenTags[tag] = true

		tolPct, err := strconv.ParseFloat(rec[stHdr["tolerance_pct"]], 64)
		if err != nil || math.IsNaN(tolPct) || math.IsInf(tolPct, 0) || tolPct <= 0 {
			return nil, fmt.Errorf("streams.csv linha %d: tolerance_pct inválido %q", rowIdx+2, rec[stHdr["tolerance_pct"]])
		}

		unitCost := 0.0
		if rawCost := rec[stHdr["unit_cost"]]; rawCost != "" {
			unitCost, err = strconv.ParseFloat(rawCost, 64)
			if err != nil || math.IsNaN(unitCost) || math.IsInf(unitCost, 0) {
				return nil, fmt.Errorf("streams.csv linha %d: unit_cost inválido %q", rowIdx+2, rawCost)
			}
		}

		edges = append(edges, ImportedEdge{
			Tag:          tag,
			Source:       rec[stHdr["source"]],
			Target:       rec[stHdr["target"]],
			Unit:         rec[stHdr["unit"]],
			TolerancePct: tolPct,
			UnitCost:     unitCost,
		})
		streamOrder = append(streamOrder, tag)
		tolerances = append(tolerances, tolPct/100.0)
	}

	// Build incidence matrix: +1 for streams entering a node (target == node.Code),
	// -1 for streams leaving a node (source == node.Code).
	// Nodes with no incident streams are omitted from the constraint matrix.
	var constraintRows [][]float64
	numStreams := len(edges)
	for _, node := range nodes {
		row := make([]float64, numStreams)
		hasIncident := false
		for j, edge := range edges {
			if edge.Target == node.Code {
				row[j] += 1.0
				hasIncident = true
			}
			if edge.Source == node.Code {
				row[j] -= 1.0
				hasIncident = true
			}
		}
		if hasIncident {
			constraintRows = append(constraintRows, row)
		}
	}

	if len(constraintRows) == 0 {
		return nil, errors.New("nenhuma equação de balanço gerada a partir de equipment.csv e streams.csv")
	}

	flat := make([]float64, 0, len(constraintRows)*numStreams)
	for _, r := range constraintRows {
		flat = append(flat, r...)
	}
	constraints := mat.NewDense(len(constraintRows), numStreams, flat)

	return &ImportedTopology{
		Nodes:           nodes,
		Edges:           edges,
		StreamOrder:     streamOrder,
		Tolerances:      tolerances,
		ConstraintsRows: constraintRows,
		Constraints:     constraints,
	}, nil
}

// RunBatchTimeSeriesCSV parses timestamp,<tag1>,<tag2>,... rows, executes Reconcile and
// DetectGrossErrors per row, and returns per-timestamp results plus a ranked MeterReliability summary.
func RunBatchTimeSeriesCSV(csvData string, streamOrder []string, tolerances []float64, constraints *mat.Dense, alpha float64) (*BatchTimeSeriesReport, error) {
	if len(streamOrder) == 0 {
		return nil, errors.New("streamOrder não pode estar vazio")
	}
	if len(tolerances) != len(streamOrder) {
		return nil, fmt.Errorf("incompatibilidade de dimensão: streamOrder (%d) e tolerances (%d)", len(streamOrder), len(tolerances))
	}
	if _, err := ValidateConstraints(constraints); err != nil {
		return nil, err
	}
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}

	records, err := readCSVRecords(csvData)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler CSV de série temporal: %w", err)
	}
	if len(records) < 2 {
		return nil, errors.New("CSV de série temporal deve conter cabeçalho e ao menos uma linha de dados")
	}

	hdr := indexHeaders(records[0])
	tsCol, hasTS := hdr["timestamp"]
	if !hasTS {
		return nil, errors.New("CSV de série temporal deve conter coluna 'timestamp'")
	}

	colForStream := make([]int, len(streamOrder))
	for i, tag := range streamOrder {
		colIdx, ok := hdr[strings.ToLower(strings.TrimSpace(tag))]
		if !ok {
			return nil, fmt.Errorf("tag %q ausente no cabeçalho do CSV de série temporal", tag)
		}
		colForStream[i] = colIdx
	}

	numStreams := len(streamOrder)
	outlierCounts := make([]int, numStreams)
	sumAbsDeltaPct := make([]float64, numStreams)
	rows := make([]BatchRowResult, 0, len(records)-1)

	for rowIdx, rec := range records[1:] {
		ts := rec[tsCol]
		if ts == "" {
			return nil, fmt.Errorf("linha %d: timestamp não pode ser vazio", rowIdx+2)
		}

		measurements := make([]float64, numStreams)
		for i, colIdx := range colForStream {
			if colIdx >= len(rec) {
				return nil, fmt.Errorf("linha %d: colunas insuficientes para a tag %q", rowIdx+2, streamOrder[i])
			}
			val, err := strconv.ParseFloat(rec[colIdx], 64)
			if err != nil {
				return nil, fmt.Errorf("linha %d: valor inválido para %q (%q): %w", rowIdx+2, streamOrder[i], rec[colIdx], err)
			}
			measurements[i] = val
		}

		recResult, err := Reconcile(measurements, tolerances, constraints)
		if err != nil {
			return nil, fmt.Errorf("linha %d (%s): erro na reconciliação: %w", rowIdx+2, ts, err)
		}
		geReport, err := DetectGrossErrors(measurements, tolerances, constraints, alpha)
		if err != nil {
			return nil, fmt.Errorf("linha %d (%s): erro na detecção de erros grosseiros: %w", rowIdx+2, ts, err)
		}

		reconciled := geReport.FinalReconciliation.ReconciledValues
		absDeltaPct := make([]float64, numStreams)
		var outlierTags []string

		for i := 0; i < numStreams; i++ {
			if measurements[i] != 0 {
				absDeltaPct[i] = math.Abs(reconciled[i]-measurements[i]) / math.Abs(measurements[i]) * 100.0
			}
			sumAbsDeltaPct[i] += absDeltaPct[i]

			if geReport.Classifications[i] == ClassGrossError {
				outlierCounts[i]++
				outlierTags = append(outlierTags, streamOrder[i])
			}
		}

		// Fallback if global test failed but no single stream could be eliminated.
		if len(outlierTags) == 0 && !recResult.GlobalTest.StatisticalValidity && recResult.GlobalTest.OutlierIndex >= 0 && recResult.GlobalTest.OutlierIndex < numStreams {
			idx := recResult.GlobalTest.OutlierIndex
			outlierCounts[idx]++
			outlierTags = append(outlierTags, streamOrder[idx])
		}

		rows = append(rows, BatchRowResult{
			Timestamp:         ts,
			Measured:          measurements,
			Reconciled:        reconciled,
			AbsDeltaPct:       absDeltaPct,
			ChiSquare:         recResult.ChiSquare,
			CriticalValue:     geReport.InitialGlobalTest.CriticalValue,
			Consistent:        geReport.Consistent,
			OutlierTags:       outlierTags,
			Classifications:   geReport.Classifications,
			InitialGlobalTest: geReport.InitialGlobalTest,
			FinalGlobalTest:   geReport.FinalGlobalTest,
		})
	}

	rowCount := len(rows)
	reliability := make([]MeterReliability, numStreams)
	for i, tag := range streamOrder {
		reliability[i] = MeterReliability{
			Tag:             tag,
			OutlierCount:    outlierCounts[i],
			RowCount:        rowCount,
			OutlierRatePct:  float64(outlierCounts[i]) / float64(rowCount) * 100.0,
			MeanAbsDeltaPct: sumAbsDeltaPct[i] / float64(rowCount),
		}
	}

	sort.Slice(reliability, func(i, j int) bool {
		if reliability[i].OutlierCount != reliability[j].OutlierCount {
			return reliability[i].OutlierCount > reliability[j].OutlierCount
		}
		if reliability[i].MeanAbsDeltaPct != reliability[j].MeanAbsDeltaPct {
			return reliability[i].MeanAbsDeltaPct > reliability[j].MeanAbsDeltaPct
		}
		return reliability[i].Tag < reliability[j].Tag
	})

	return &BatchTimeSeriesReport{
		Rows:             rows,
		MeterReliability: reliability,
	}, nil
}

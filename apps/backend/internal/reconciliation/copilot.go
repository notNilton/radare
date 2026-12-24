package reconciliation

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// CopilotRequest carries reconciliation context and an operator/engineer question
// for process root-cause diagnosis.
type CopilotRequest struct {
	Question          string            `json:"question"`
	StreamNames       []string          `json:"streamNames"`
	Measured          []float64         `json:"measured"`
	Reconciled        []float64         `json:"reconciled"`
	Corrections       []float64         `json:"corrections"`
	ChiSquare         float64           `json:"chiSquare"`
	CriticalValue     float64           `json:"criticalValue"`
	OutlierTag        string            `json:"outlierTag"`
	StreamConnections map[string]string `json:"streamConnections"`
}

// CopilotDiagnosis represents a structured engineering root-cause analysis.
type CopilotDiagnosis struct {
	Summary            string   `json:"summary"`
	RootCauses         []string `json:"rootCauses"`
	RecommendedActions []string `json:"recommendedActions"`
	Confidence         string   `json:"confidence"`
	Source             string   `json:"source"`
}

type streamDeviation struct {
	name       string
	measured   float64
	reconciled float64
	correction float64
	bias       float64
	relPct     float64
	connection string
}

// DiagnoseReconciliation builds a deterministic engineering root-cause analysis
// and optionally enriches it via an Ollama-compatible /api/chat endpoint when
// COPILOT_LLM_URL or OLLAMA_URL is configured.
func DiagnoseReconciliation(ctx context.Context, req CopilotRequest) (*CopilotDiagnosis, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	det := buildDeterministicDiagnosis(req)

	llmURL := strings.TrimSpace(os.Getenv("COPILOT_LLM_URL"))
	if llmURL == "" {
		llmURL = strings.TrimSpace(os.Getenv("OLLAMA_URL"))
	}
	if llmURL == "" {
		return det, nil
	}

	if llmDiag, err := callCopilotLLM(ctx, llmURL, req, det); err == nil && llmDiag != nil {
		return llmDiag, nil
	}

	return det, nil
}

func buildDeterministicDiagnosis(req CopilotRequest) *CopilotDiagnosis {
	deviations := extractStreamDeviations(req)
	topDeviations := topRelativeDeviations(deviations, 3)

	inconsistent := req.CriticalValue > 0 && req.ChiSquare > req.CriticalValue
	if req.CriticalValue == 0 && req.ChiSquare > 0 {
		inconsistent = true
	}

	outlierTag := strings.TrimSpace(req.OutlierTag)
	var outlier *streamDeviation
	if outlierTag != "" {
		for i := range deviations {
			if strings.EqualFold(deviations[i].name, outlierTag) {
				outlier = &deviations[i]
				outlierTag = deviations[i].name
				break
			}
		}
	}
	if outlier == nil && len(topDeviations) > 0 && inconsistent {
		outlier = &topDeviations[0]
		if outlierTag == "" {
			outlierTag = outlier.name
		}
	}

	rootCauses := make([]string, 0, 5)
	actions := make([]string, 0, 5)

	// 1. Global Chi-Square test analysis
	if inconsistent {
		ratio := 1.0
		if req.CriticalValue > 0 {
			ratio = req.ChiSquare / req.CriticalValue
		}
		rootCauses = append(rootCauses, fmt.Sprintf(
			"Global Chi-Square test failed (χ² = %.2f > critical %.2f, %.2fx threshold): the mass/energy balance is statistically inconsistent, indicating a likely gross error or unmeasured process disturbance.",
			req.ChiSquare, req.CriticalValue, ratio,
		))
	} else {
		rootCauses = append(rootCauses, fmt.Sprintf(
			"Global Chi-Square test passed (χ² = %.2f <= critical %.2f): residuals remain within expected random measurement noise.",
			req.ChiSquare, req.CriticalValue,
		))
	}

	// 2. Outlier tag direction (+ over-reading vs - under-reading/leak) and topology context
	if outlierTag != "" {
		bias := 0.0
		conn := req.StreamConnections[outlierTag]
		if outlier != nil {
			bias = outlier.bias
			if conn == "" {
				conn = outlier.connection
			}
		}

		connNote := ""
		if conn != "" {
			connNote = fmt.Sprintf(" Topology context (%s): %s.", outlierTag, conn)
		}

		switch {
		case bias > 1e-6:
			rootCauses = append(rootCauses, fmt.Sprintf(
				"Primary outlier %s exhibits a positive bias (+%.2f, over-reading): measured flow exceeds reconciled value, pointing to positive zero-shift, calibration drift high, orifice/DP fouling, or vapor entrainment.%s",
				outlierTag, bias, connNote,
			))
			actions = append(actions,
				fmt.Sprintf("Inspect %s transmitter zero/span calibration and verify DP impulse lines for fouling or condensate trap issues.", outlierTag),
				fmt.Sprintf("Cross-check %s against redundant upstream/downstream instrumentation%s.", outlierTag, formatConnParen(conn)),
			)
		case bias < -1e-6:
			rootCauses = append(rootCauses, fmt.Sprintf(
				"Primary outlier %s exhibits a negative bias (%.2f, under-reading / potential leak): measured flow is below reconciled value, indicating physical loss/leakage, unmeasured bypass, valve passing, or sensor under-reporting.%s",
				outlierTag, bias, connNote,
			))
			actions = append(actions,
				fmt.Sprintf("Conduct immediate field walkdown around %s for flange/seal leaks, open drains, or unmeasured bypass flow%s.", outlierTag, formatConnParen(conn)),
				fmt.Sprintf("Verify %s primary element and transmitter scaling/density compensation.", outlierTag),
			)
		default:
			rootCauses = append(rootCauses, fmt.Sprintf(
				"Flagged outlier %s shows near-zero direct bias; discrepancy may stem from coupled downstream/upstream node constraints.%s",
				outlierTag, connNote,
			))
			actions = append(actions, fmt.Sprintf("Audit %s and adjacent node tags for synchronized drift or stale/frozen historian values.", outlierTag))
		}
	} else if len(deviations) == 0 {
		rootCauses = append(rootCauses, "No stream telemetry arrays were supplied; unable to isolate a specific tag deviation.")
		actions = append(actions, "Provide measured, reconciled, and correction vectors for tag-level gross error isolation.")
	}

	// 3. Top 3 highest relative corrections
	if len(topDeviations) > 0 {
		parts := make([]string, 0, len(topDeviations))
		for _, d := range topDeviations {
			dir := "nominal"
			if d.bias > 1e-6 {
				dir = "over-reading"
			} else if d.bias < -1e-6 {
				dir = "under-reading/leak"
			}
			entry := fmt.Sprintf("%s (corr %+.2f, %.1f%% rel, %s", d.name, d.correction, d.relPct, dir)
			if d.connection != "" {
				entry += fmt.Sprintf(", %s", d.connection)
			}
			entry += ")"
			parts = append(parts, entry)
		}
		rootCauses = append(rootCauses, fmt.Sprintf("Top relative corrections: %s.", strings.Join(parts, "; ")))
	}

	// 4. Shift / immediate operational action
	if inconsistent {
		actions = append(actions, "Isolate suspected gross-error tag in reconciliation weights and re-run balance before finalizing shift mass-balance closing.")
	} else {
		actions = append(actions, "Balance is statistically valid; proceed with routine monitoring and archive reconciled values.")
	}

	summary := buildSummary(req, inconsistent, outlierTag, outlier, topDeviations)
	confidence := determineConfidence(inconsistent, outlierTag, len(deviations))

	return &CopilotDiagnosis{
		Summary:            summary,
		RootCauses:         rootCauses,
		RecommendedActions: actions,
		Confidence:         confidence,
		Source:             "deterministic",
	}
}

func extractStreamDeviations(req CopilotRequest) []streamDeviation {
	n := len(req.StreamNames)
	out := make([]streamDeviation, 0, n)
	for i := 0; i < n; i++ {
		name := req.StreamNames[i]
		var measured, reconciled, corr float64
		hasMeasured := i < len(req.Measured)
		hasReconciled := i < len(req.Reconciled)
		hasCorr := i < len(req.Corrections)

		if hasMeasured {
			measured = req.Measured[i]
		}
		if hasReconciled {
			reconciled = req.Reconciled[i]
		}
		if hasCorr {
			corr = req.Corrections[i]
		} else if hasMeasured && hasReconciled {
			corr = measured - reconciled
		}

		// Positive bias => over-reading; negative bias => under-reading / leak.
		bias := corr
		if hasMeasured && hasReconciled && math.Abs(measured-reconciled) > 1e-9 {
			bias = measured - reconciled
		}

		denom := math.Max(math.Abs(measured), math.Max(math.Abs(reconciled), 1e-9))
		relPct := math.Abs(corr) / denom * 100.0

		out = append(out, streamDeviation{
			name:       name,
			measured:   measured,
			reconciled: reconciled,
			correction: corr,
			bias:       bias,
			relPct:     relPct,
			connection: req.StreamConnections[name],
		})
	}
	return out
}

func topRelativeDeviations(devs []streamDeviation, limit int) []streamDeviation {
	if len(devs) == 0 || limit <= 0 {
		return nil
	}
	sorted := make([]streamDeviation, len(devs))
	copy(sorted, devs)
	sort.Slice(sorted, func(i, j int) bool {
		if math.Abs(sorted[i].relPct-sorted[j].relPct) > 1e-9 {
			return sorted[i].relPct > sorted[j].relPct
		}
		if math.Abs(math.Abs(sorted[i].correction)-math.Abs(sorted[j].correction)) > 1e-9 {
			return math.Abs(sorted[i].correction) > math.Abs(sorted[j].correction)
		}
		return sorted[i].name < sorted[j].name
	})
	if len(sorted) > limit {
		sorted = sorted[:limit]
	}
	return sorted
}

func buildSummary(
	req CopilotRequest,
	inconsistent bool,
	outlierTag string,
	outlier *streamDeviation,
	top []streamDeviation,
) string {
	status := fmt.Sprintf("Consistent balance (χ²=%.2f <= %.2f)", req.ChiSquare, req.CriticalValue)
	if inconsistent {
		status = fmt.Sprintf("Inconsistent balance (χ²=%.2f > %.2f)", req.ChiSquare, req.CriticalValue)
	}

	target := outlierTag
	var bias float64
	if outlier != nil {
		bias = outlier.bias
	} else if target == "" && len(top) > 0 {
		target = top[0].name
		bias = top[0].bias
	}

	detail := "no primary outlier isolated"
	if target != "" {
		switch {
		case bias > 1e-6:
			detail = fmt.Sprintf("primary outlier %s (+%.2f over-reading)", target, bias)
		case bias < -1e-6:
			detail = fmt.Sprintf("primary outlier %s (%.2f under-reading/leak)", target, bias)
		default:
			detail = fmt.Sprintf("flagged tag %s", target)
		}
	}

	q := strings.TrimSpace(req.Question)
	if q != "" {
		return fmt.Sprintf("%s; %s. Addressing \"%s\".", status, detail, q)
	}
	return fmt.Sprintf("%s; %s.", status, detail)
}

func determineConfidence(inconsistent bool, outlierTag string, streamCount int) string {
	if inconsistent && outlierTag != "" && streamCount > 0 {
		return "high"
	}
	if streamCount > 0 {
		return "medium"
	}
	return "low"
}

func formatConnParen(conn string) string {
	if strings.TrimSpace(conn) == "" {
		return ""
	}
	return fmt.Sprintf(" (%s)", conn)
}

type ollamaChatRequest struct {
	Model    string              `json:"model"`
	Messages []ollamaChatMessage `json:"messages"`
	Stream   bool                `json:"stream"`
	Format   string              `json:"format,omitempty"`
}

type ollamaChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaChatResponse struct {
	Message ollamaChatMessage `json:"message"`
}

func callCopilotLLM(
	ctx context.Context,
	baseURL string,
	req CopilotRequest,
	det *CopilotDiagnosis,
) (*CopilotDiagnosis, error) {
	model := strings.TrimSpace(os.Getenv("COPILOT_LLM_MODEL"))
	if model == "" {
		model = "llama3.1"
	}

	promptPayload, err := json.Marshal(struct {
		Request       CopilotRequest    `json:"request"`
		Deterministic *CopilotDiagnosis `json:"deterministic"`
	}{
		Request:       req,
		Deterministic: det,
	})
	if err != nil {
		return nil, err
	}

	chatReq := ollamaChatRequest{
		Model:  model,
		Stream: false,
		Format: "json",
		Messages: []ollamaChatMessage{
			{
				Role: "system",
				Content: "You are a chemical process engineering copilot for data reconciliation. " +
					"Return strict JSON with keys: summary (string), rootCauses (string[]), recommendedActions (string[]), confidence (string).",
			},
			{
				Role:    "user",
				Content: string(promptPayload),
			},
		},
	}

	body, err := json.Marshal(chatReq)
	if err != nil {
		return nil, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	endpoint := strings.TrimRight(baseURL, "/") + "/api/chat"
	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("llm endpoint returned status %d", resp.StatusCode)
	}

	var chatResp ollamaChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return nil, err
	}

	var parsed CopilotDiagnosis
	if err := json.Unmarshal([]byte(chatResp.Message.Content), &parsed); err != nil {
		return nil, err
	}
	if strings.TrimSpace(parsed.Summary) == "" {
		return nil, fmt.Errorf("llm response missing summary")
	}
	if len(parsed.RootCauses) == 0 {
		parsed.RootCauses = det.RootCauses
	}
	if len(parsed.RecommendedActions) == 0 {
		parsed.RecommendedActions = det.RecommendedActions
	}
	if strings.TrimSpace(parsed.Confidence) == "" {
		parsed.Confidence = det.Confidence
	}
	parsed.Source = "llm"

	return &parsed, nil
}

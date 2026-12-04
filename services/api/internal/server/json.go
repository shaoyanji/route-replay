package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/shaoyanji/route-replay/services/internal/leaderboard"
	"github.com/shaoyanji/route-replay/services/internal/store"
)

// The types below are the wire contract in services/api/openapi.yaml. Field
// names and nesting must not change without changing the spec.

type datasetJSON struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Chain       string     `json:"chain"`
	IntentCount int        `json:"intent_count"`
	WindowFrom  *time.Time `json:"window_from"`
	WindowTo    *time.Time `json:"window_to"`
	SHA256      string     `json:"sha256"`
	CreatedAt   time.Time  `json:"created_at"`
}

type datasetDetailJSON struct {
	datasetJSON
	Description string `json:"description"`
	SizeBytes   int64  `json:"size_bytes"`
	IsPublic    bool   `json:"is_public"`
	Owned       bool   `json:"owned"`
}

func toDatasetJSON(d store.Dataset) datasetJSON {
	return datasetJSON{ID: d.ID, Name: d.Name, Chain: d.Chain, IntentCount: d.IntentCount,
		WindowFrom: d.WindowFrom, WindowTo: d.WindowTo, SHA256: d.SHA256, CreatedAt: d.CreatedAt}
}

func toDatasetDetailJSON(d store.Dataset, orgID string) datasetDetailJSON {
	return datasetDetailJSON{datasetJSON: toDatasetJSON(d), Description: d.Description, SizeBytes: d.SizeBytes,
		IsPublic: d.IsPublic, Owned: d.OrgID == orgID}
}

type rankedJSON struct {
	Rank             int       `json:"rank"`
	Strategy         string    `json:"strategy"`
	Score            float64   `json:"score"`
	FillRate         float64   `json:"fill_rate"`
	SurplusBps       float64   `json:"surplus_bps"`
	LatencyP50       uint64    `json:"latency_p50"`
	MeanFeeBps       float64   `json:"mean_fee_bps"`
	MeanGasUnits     float64   `json:"mean_gas_units"`
	MinOutViolations int       `json:"min_out_violations"`
	ShortfallBps     float64   `json:"shortfall_bps"`
	RunID            string    `json:"run_id"`
	ScoredAt         time.Time `json:"scored_at"`
}

func toRankedJSON(r leaderboard.Ranked) rankedJSON {
	m := r.Metrics
	return rankedJSON{Rank: r.Rank, Strategy: m.Strategy, Score: m.Score, FillRate: m.FillRate, SurplusBps: m.SurplusBps,
		LatencyP50: m.LatencyMsP50, MeanFeeBps: m.MeanFeeBps, MeanGasUnits: m.MeanGasUnits,
		MinOutViolations: m.MinOutViolations, ShortfallBps: m.ShortfallBps, RunID: r.RunID, ScoredAt: r.ScoredAt}
}

type scorecardJSON struct {
	Strategy         string    `json:"strategy"`
	Score            float64   `json:"score"`
	FillRate         float64   `json:"fill_rate"`
	SurplusBps       float64   `json:"surplus_bps"`
	ShortfallBps     float64   `json:"shortfall_bps"`
	LatencyP50       uint64    `json:"latency_p50"`
	LatencyP95       uint64    `json:"latency_p95"`
	MeanFeeBps       float64   `json:"mean_fee_bps"`
	MeanGasUnits     float64   `json:"mean_gas_units"`
	MinOutViolations int       `json:"min_out_violations"`
	Intents          int       `json:"intents"`
	Filled           int       `json:"filled"`
	Errored          int       `json:"errored"`
	ScoredAt         time.Time `json:"scored_at"`
}

func toScorecardJSON(sc store.Scorecard) scorecardJSON {
	m := sc.Metrics
	return scorecardJSON{Strategy: m.Strategy, Score: m.Score, FillRate: m.FillRate, SurplusBps: m.SurplusBps,
		ShortfallBps: m.ShortfallBps, LatencyP50: m.LatencyMsP50, LatencyP95: m.LatencyMsP95, MeanFeeBps: m.MeanFeeBps,
		MeanGasUnits: m.MeanGasUnits, MinOutViolations: m.MinOutViolations, Intents: m.Intents, Filled: m.Filled,
		Errored: m.Errored, ScoredAt: sc.ScoredAt}
}

type runJSON struct {
	ID        string         `json:"id"`
	Status    string         `json:"status"`
	Error     string         `json:"error,omitempty"`
	Scorecard *scorecardJSON `json:"scorecard,omitempty"`
}

type historyJSON struct {
	RunID          string `json:"run_id"`
	DatasetID      string `json:"dataset_id"`
	DatasetName    string `json:"dataset_name"`
	HarnessVersion string `json:"harness_version"`
	scorecardJSON
}

type strategyJSON struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	SourceRef string    `json:"source_ref"`
	IsPublic  bool      `json:"is_public"`
	CreatedAt time.Time `json:"created_at"`
}

type errorBody struct {
	Error errorJSON `json:"error"`
}

type errorJSON struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	RequestID  string `json:"request_id"`
	ExistingID string `json:"existing_id,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	writeJSON(w, status, errorBody{Error: errorJSON{Code: code, Message: msg, RequestID: requestIDFrom(r.Context())}})
}

package models

// EngineEdge represents a graph edge sent to the C++ engine.
type EngineEdge struct {
	From          int64   `json:"from"`
	To            int64   `json:"to"`
	Distance      float64 `json:"distance"`
	HistoricScore float64 `json:"historic_score"`
	WaterScore    float64 `json:"water_score"`
	GreenScore    float64 `json:"green_score"`
	LivelyScore   float64 `json:"lively_score"`
}

// EngineGraph contains nodes and edges sent to the C++ engine.
type EngineGraph struct {
	Nodes []Node       `json:"nodes"`
	Edges []EngineEdge `json:"edges"`
}

// EngineInput is the full payload sent to the C++ engine via stdin.
type EngineInput struct {
	Graph            EngineGraph `json:"graph"`
	Mode             string      `json:"mode"`
	StartNode        int64       `json:"start_node"`
	EndNode          int64       `json:"end_node"`
	ComparisonMatrix [][]float64 `json:"comparison_matrix,omitempty"`
	MaxDistance      float64     `json:"max_distance,omitempty"`
	// K > 1 activates findKInterestingRoutes; Budgets sets per-route distance limits.
	K       int       `json:"k,omitempty"`
	Budgets []float64 `json:"budgets,omitempty"`
}

// EngineRoute is the route structure returned by the C++ engine.
type EngineRoute struct {
	Path            []int64   `json:"path"`
	Distance        float64   `json:"distance"`
	TimeMinutes     float64   `json:"time_minutes"`
	Found           bool      `json:"found"`
	CriterionScores []float64 `json:"criterion_scores,omitempty"` // [historic, water, green, lively]
}

// EngineOutput is the result returned by the C++ engine via stdout.
type EngineOutput struct {
	Route            EngineRoute   `json:"route"`
	Routes           []EngineRoute `json:"routes,omitempty"` // populated when k > 1
	Weights          []float64     `json:"weights,omitempty"`
	ConsistencyRatio float64       `json:"consistency_ratio,omitempty"`
	Warning          string        `json:"warning,omitempty"`
}

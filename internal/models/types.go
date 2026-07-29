package models

// Coordinate represents a geographic point.
type Coordinate struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// RouteRequest is the payload for POST /api/route/*.
type RouteRequest struct {
	Start            Coordinate  `json:"start"`
	End              Coordinate  `json:"end"`
	ComparisonMatrix [][]float64 `json:"comparison_matrix"`
	MaxDistance      *float64    `json:"max_distance,omitempty"`
	MaxTime          *float64    `json:"max_time,omitempty"`
}

// HealthResponse is the response for GET /api/health.
type HealthResponse struct {
	Status string `json:"status"`
	Engine bool   `json:"engine"`
}

// AHPValidateRequest is the payload for POST /api/ahp/validate.
type AHPValidateRequest struct {
	Matrix [][]float64 `json:"matrix"`
}

// AHPValidateResponse is the response for POST /api/ahp/validate.
type AHPValidateResponse struct {
	Valid   bool      `json:"valid"`
	Weights []float64 `json:"weights,omitempty"`
	CR      float64   `json:"cr"`
	Error   string    `json:"error,omitempty"`
}

// Node represents a graph node (shared by engine and handler code).
type Node struct {
	ID   int64             `json:"id"`
	Lat  float64           `json:"lat"`
	Lon  float64           `json:"lon"`
	Tags map[string]string `json:"tags,omitempty"`
}

// POIAlongRouteRequest is the payload for POST /api/poi-along-route.
// Path is a list of [lon, lat] pairs (GeoJSON convention).
type POIAlongRouteRequest struct {
	Path       [][]float64 `json:"path"`
	Categories []string    `json:"categories"`
	Radius     float64     `json:"radius"`
}

// POIResult is a single POI returned by the along-route filter.
type POIResult struct {
	ID       int64   `json:"id"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Type     string  `json:"type"`
}

// POIAlongRouteResponse is the response for POST /api/poi-along-route.
type POIAlongRouteResponse struct {
	POIs []POIResult `json:"pois"`
}

// GeoJSON types for the route response.

type GeoJSONFeatureCollection struct {
	Type     string           `json:"type"`
	Features []GeoJSONFeature `json:"features"`
}

type GeoJSONFeature struct {
	Type       string                 `json:"type"`
	Geometry   GeoJSONGeometry        `json:"geometry"`
	Properties map[string]interface{} `json:"properties"`
}

type GeoJSONGeometry struct {
	Type        string      `json:"type"`
	Coordinates [][]float64 `json:"coordinates"`
}

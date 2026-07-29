package api

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"route-planner/internal/engine"
	"route-planner/internal/models"
	"route-planner/internal/osm"
)

// APIHandler holds shared dependencies and per-session cache for HTTP handlers.
type APIHandler struct {
	overpassClient   *osm.OverpassClient
	engineRunner     *engine.EngineRunner
	cacheDir         string // directory used for all disk caches
	cachedInput      *models.EngineInput
	cachedBBox       *osm.BBox
	shortestDistance float64
	mu               sync.Mutex
	buildMu          sync.Mutex // serialises graph builds; prevents duplicate work
}

// NewAPIHandler creates an APIHandler with the given dependencies.
func NewAPIHandler(overpass *osm.OverpassClient, eng *engine.EngineRunner, cacheDir string) *APIHandler {
	return &APIHandler{
		overpassClient: overpass,
		engineRunner:   eng,
		cacheDir:       cacheDir,
	}
}

// ShortestRouteHandler handles POST /api/route/shortest.
// Request: {"start":{"lat":N,"lon":N},"end":{"lat":N,"lon":N}}
func (h *APIHandler) ShortestRouteHandler(w http.ResponseWriter, r *http.Request) {
	var req models.RouteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	input, err := h.getOrBuildGraph(req.Start, req.End)
	if err != nil {
		log.Printf("graph build error: %v", err)
		writeError(w, err.Error(), http.StatusBadGateway)
		return
	}
	input.Mode = "shortest"

	output, err := h.engineRunner.Run(input)
	if err != nil {
		log.Printf("engine error: %v", err)
		writeError(w, "engine execution failed", http.StatusInternalServerError)
		return
	}

	h.mu.Lock()
	h.shortestDistance = output.Route.Distance
	h.mu.Unlock()

	log.Printf("Shortest: %.0fm %.1fmin", output.Route.Distance, output.Route.TimeMinutes)

	nodeIndex := buildNodeIndex(input.Graph.Nodes)
	fc := models.GeoJSONFeatureCollection{
		Type: "FeatureCollection",
		Features: []models.GeoJSONFeature{
			routeToFeature(output.Route, nodeIndex, "shortest_route", map[string]interface{}{
				"distance":     output.Route.Distance,
				"time_minutes": output.Route.TimeMinutes,
			}),
		},
	}
	writeJSON(w, fc)
}

// InterestingRouteHandler handles POST /api/route/interesting.
// Returns up to 3 route variants with increasing distance budgets.
func (h *APIHandler) InterestingRouteHandler(w http.ResponseWriter, r *http.Request) {
	var req models.RouteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(req.ComparisonMatrix) == 0 {
		writeError(w, "comparison_matrix is required", http.StatusBadRequest)
		return
	}

	input, err := h.getOrBuildGraph(req.Start, req.End)
	if err != nil {
		log.Printf("graph build error: %v", err)
		writeError(w, err.Error(), http.StatusBadGateway)
		return
	}
	input.Mode = "interesting"
	input.ComparisonMatrix = req.ComparisonMatrix
	input.K = 3
	baseMax := resolveMaxDistance(req.MaxDistance, req.MaxTime)

	h.mu.Lock()
	shortest := h.shortestDistance
	h.mu.Unlock()

	// Distance budgets per variant: explicit limit applies to all three; otherwise
	// use progressive multipliers so later variants have room to detour.
	// Empty slice → C++ engine auto-computes 2×/2.5×/3.5× shortest per tier.
	if baseMax > 0 {
		input.Budgets = []float64{baseMax, baseMax, baseMax}
	} else if shortest > 0 {
		input.Budgets = []float64{2.0 * shortest, 2.5 * shortest, 3.5 * shortest}
	}

	labels := [3]string{"compact", "standard", "extended"}
	nodeIndex := buildNodeIndex(input.Graph.Nodes)

	// Single subprocess call: the C++ engine runs all three Dijkstra passes
	// internally using the penalty method, serialising the graph only once.
	output, runErr := h.engineRunner.Run(input)
	if runErr != nil {
		log.Printf("engine error: %v", runErr)
		writeError(w, "engine execution failed", http.StatusInternalServerError)
		return
	}

	// Collect only the routes the engine successfully found.
	type foundRoute struct {
		origIdx int
		route   models.EngineRoute
		label   string
	}
	var found []foundRoute
	for i, route := range output.Routes {
		if !route.Found {
			continue
		}
		found = append(found, foundRoute{i, route, labels[i]})
	}

	if len(found) == 0 {
		writeError(w, "engine execution failed", http.StatusInternalServerError)
		return
	}

	// AHP level-2: rank found routes by their per-criterion aggregate scores.
	// Builds one 3×3 pairwise comparison matrix per criterion, normalises it,
	// then multiplies the resulting priority matrix V by the criterion weights.
	ahpScores := make([]float64, len(found))
	ranks := make([]int, len(found))
	if len(found) >= 2 && len(output.Weights) == 4 {
		scores := make([][]float64, len(found))
		for k, fr := range found {
			scores[k] = fr.route.CriterionScores
		}
		ahpScores = ahpRankRoutes(scores, output.Weights)
	}
	for k := range ranks {
		rank := 1
		for j := range ahpScores {
			if ahpScores[j] > ahpScores[k] {
				rank++
			}
		}
		ranks[k] = rank
	}

	var features []models.GeoJSONFeature
	for k, fr := range found {
		extraPercent := 0.0
		if shortest > 0 {
			extraPercent = (fr.route.Distance/shortest - 1) * 100
		}
		props := map[string]interface{}{
			"distance":          fr.route.Distance,
			"time_minutes":      fr.route.TimeMinutes,
			"weights":           output.Weights,
			"consistency_ratio": output.ConsistencyRatio,
			"extra_percent":     extraPercent,
			"warning":           output.Warning,
			"route_index":       fr.origIdx,
			"route_label":       fr.label,
			"ahp_score":         ahpScores[k],
			"rank":              ranks[k],
		}
		if len(fr.route.CriterionScores) == 4 {
			props["scores"] = map[string]float64{
				"historic": fr.route.CriterionScores[0],
				"water":    fr.route.CriterionScores[1],
				"green":    fr.route.CriterionScores[2],
				"lively":   fr.route.CriterionScores[3],
			}
		}
		features = append(features, routeToFeature(fr.route, nodeIndex, "interesting_route_"+fr.label, props))
	}

	log.Printf("Interesting routes: %d built, CR=%.4f, AHP scores: %v", len(features), output.ConsistencyRatio, ahpScores)
	writeJSON(w, models.GeoJSONFeatureCollection{Type: "FeatureCollection", Features: features})
}

// POIAlongRouteHandler handles POST /api/poi-along-route.
// Path is [[lon, lat], ...] (GeoJSON convention).
func (h *APIHandler) POIAlongRouteHandler(w http.ResponseWriter, r *http.Request) {
	var req models.POIAlongRouteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(req.Path) < 2 {
		writeError(w, "path must contain at least 2 points", http.StatusBadRequest)
		return
	}
	if len(req.Categories) == 0 {
		writeError(w, "categories must not be empty", http.StatusBadRequest)
		return
	}
	radius := req.Radius
	if radius <= 0 {
		radius = 50.0
	}

	// Always use the fixed city bbox so results are cached across all route variants.
	data, err := h.overpassClient.FetchPOIsForFilters(cityBBox, req.Categories)
	if err != nil {
		log.Printf("FetchPOIsForFilters error: %v", err)
		writeError(w, "failed to fetch POIs", http.StatusBadGateway)
		return
	}

	seen := make(map[int64]bool)
	var pois []models.POIResult

	for _, el := range data.Elements {
		if el.Type != "node" {
			continue
		}
		if seen[el.ID] {
			continue
		}

		// Check distance to every path segment.
		near := false
		for i := 0; i+1 < len(req.Path); i++ {
			aLon, aLat := req.Path[i][0], req.Path[i][1]
			bLon, bLat := req.Path[i+1][0], req.Path[i+1][1]
			if osm.DistanceToSegment(el.Lat, el.Lon, aLat, aLon, bLat, bLon) <= radius {
				near = true
				break
			}
		}
		if !near {
			continue
		}

		cat, poiType := classifyFilteredPOI(el.Tags, req.Categories)
		if cat == "" {
			continue
		}
		seen[el.ID] = true
		pois = append(pois, models.POIResult{
			ID:       el.ID,
			Lat:      el.Lat,
			Lon:      el.Lon,
			Name:     el.Tags["name"],
			Category: cat,
			Type:     poiType,
		})
	}

	if pois == nil {
		pois = []models.POIResult{}
	}
	writeJSON(w, models.POIAlongRouteResponse{POIs: pois})
}

// HealthHandler handles GET /api/health.
func (h *APIHandler) HealthHandler(w http.ResponseWriter, r *http.Request) {
	engineOK := false
	if _, err := os.Stat(h.engineRunner.BinaryPath); err == nil {
		engineOK = true
	}
	writeJSON(w, models.HealthResponse{Status: "ok", Engine: engineOK})
}

// ValidateAHPHandler handles POST /api/ahp/validate.
// Delegates AHP computation to the C++ engine with mode="validate".
func (h *APIHandler) ValidateAHPHandler(w http.ResponseWriter, r *http.Request) {
	var req models.AHPValidateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	n := len(req.Matrix)
	if n == 0 {
		writeError(w, "matrix is empty", http.StatusBadRequest)
		return
	}
	for _, row := range req.Matrix {
		if len(row) != n {
			writeError(w, "matrix must be square", http.StatusBadRequest)
			return
		}
	}

	input := &models.EngineInput{
		Mode:             "validate",
		ComparisonMatrix: req.Matrix,
	}
	output, err := h.engineRunner.Run(input)
	if err != nil {
		log.Printf("engine AHP validate error: %v", err)
		writeError(w, "engine execution failed", http.StatusInternalServerError)
		return
	}

	resp := models.AHPValidateResponse{
		Valid:   output.ConsistencyRatio < 0.1,
		Weights: output.Weights,
		CR:      output.ConsistencyRatio,
	}
	if !resp.Valid {
		resp.Error = "consistency ratio exceeds 0.1"
	}
	if output.Warning != "" {
		resp.Error = output.Warning
	}
	writeJSON(w, resp)
}

// ── private helpers ──────────────────────────────────────────────────────────

// cityBBox is the fixed bounding box used for all Overpass requests.
// Using a fixed bbox guarantees that the disk cache is always hit for any
// pair of points within the city, regardless of their exact coordinates.
var cityBBox = osm.BBox{South: 59.190, West: 39.820, North: 59.270, East: 39.960}

// getOrBuildGraph returns a cached EngineInput if the bbox is unchanged,
// otherwise fetches all five OSM datasets in parallel and rebuilds the graph.
//
// buildMu serialises actual graph builds: if preload and a user request arrive
// concurrently, the second caller blocks until the first finishes, then reuses
// the result — no duplicate work.
func (h *APIHandler) getOrBuildGraph(start, end models.Coordinate) (*models.EngineInput, error) {
	bbox := cityBBox // fixed city-level bbox — always hits the same disk cache files

	// Fast path: graph already cached.
	if cp, ok := h.tryFromCache(start, end, bbox); ok {
		return cp, nil
	}

	// Slow path: acquire the build lock.
	// Only one goroutine proceeds; others wait here.
	h.buildMu.Lock()
	defer h.buildMu.Unlock()

	// Re-check after acquiring the lock — preload may have finished while we waited.
	if cp, ok := h.tryFromCache(start, end, bbox); ok {
		return cp, nil
	}

	// Try loading a previously scored graph from disk — skips the ~90 s edge-scoring step.
	// Delete scored_graph.json manually if OSM source data is refreshed.
	scoredPath := filepath.Join(h.cacheDir, "scored_graph.json")
	if graph, ok := loadScoredGraph(scoredPath); ok {
		base := &models.EngineInput{Graph: *graph}
		h.mu.Lock()
		h.cachedInput = base
		h.cachedBBox = &bbox
		h.mu.Unlock()
		if cp, ok := h.tryFromCache(start, end, bbox); ok {
			return cp, nil
		}
	}

	// Fetch all five OSM datasets in parallel (hits disk cache if available).
	ds, err := h.fetchAllParallel(bbox)
	if err != nil {
		return nil, err
	}

	// BuildEngineInput scores every edge — the main CPU cost.
	// It runs once here; all waiting callers use the stored result.
	log.Printf("Building graph (edge scoring)…")
	input, err := osm.BuildEngineInput(ds.roads, ds.historic, ds.waterways, ds.greenAreas, ds.urban, start, end)
	if err != nil {
		return nil, err
	}
	log.Printf("Graph ready: %d nodes, %d edges", len(input.Graph.Nodes), len(input.Graph.Edges))

	// Persist the scored graph asynchronously so subsequent restarts skip edge scoring.
	go saveScoredGraph(scoredPath, &input.Graph)

	h.mu.Lock()
	h.cachedInput = input
	h.cachedBBox = &bbox
	h.mu.Unlock()

	return input, nil
}

// loadScoredGraph reads a pre-scored graph from disk.
func loadScoredGraph(path string) (*models.EngineGraph, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var g models.EngineGraph
	if err := json.Unmarshal(b, &g); err != nil {
		log.Printf("scored graph cache corrupt, rebuilding: %v", err)
		return nil, false
	}
	log.Printf("Scored graph loaded from disk: %d nodes, %d edges", len(g.Nodes), len(g.Edges))
	return &g, true
}

// saveScoredGraph persists a scored graph to disk for fast startup.
func saveScoredGraph(path string, g *models.EngineGraph) {
	b, err := json.Marshal(g)
	if err != nil {
		log.Printf("scored graph marshal error: %v", err)
		return
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		log.Printf("scored graph write error: %v", err)
		return
	}
	log.Printf("Scored graph cached to disk (%.1f MB)", float64(len(b))/1e6)
}

// tryFromCache returns a copy of the cached graph with updated start/end nodes,
// or (nil, false) if the cache is empty or stale.
func (h *APIHandler) tryFromCache(start, end models.Coordinate, bbox osm.BBox) (*models.EngineInput, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cachedInput == nil || h.cachedBBox == nil || *h.cachedBBox != bbox {
		return nil, false
	}
	cp := *h.cachedInput
	cp.StartNode = closestNodeID(h.cachedInput.Graph.Nodes, start)
	cp.EndNode = closestNodeID(h.cachedInput.Graph.Nodes, end)
	return &cp, true
}

// osmDataSet groups the five Overpass responses needed to build a graph.
type osmDataSet struct {
	roads, historic, waterways, greenAreas, urban *osm.RawOSMData
}

// fetchAllParallel launches all five Overpass fetches concurrently.
// The throttle inside OverpassClient serialises the actual HTTP sends
// (1 s apart), but responses are received in parallel — reducing total
// wall-clock time from ~5×(wait+network) to ~1×max(network)+4×throttle.
func (h *APIHandler) fetchAllParallel(bbox osm.BBox) (osmDataSet, error) {
	type item struct {
		idx  int
		data *osm.RawOSMData
		err  error
	}

	fetchers := []func(osm.BBox) (*osm.RawOSMData, error){
		h.overpassClient.FetchRoads,
		h.overpassClient.FetchHistoricPOIs,
		h.overpassClient.FetchWaterways,
		h.overpassClient.FetchGreenAreas,
		h.overpassClient.FetchUrbanPOIs,
	}

	ch := make(chan item, len(fetchers))
	for i, fn := range fetchers {
		i, fn := i, fn
		go func() {
			data, err := fn(bbox)
			ch <- item{i, data, err}
		}()
	}

	results := make([]*osm.RawOSMData, len(fetchers))
	for range fetchers {
		r := <-ch
		if r.err != nil {
			return osmDataSet{}, r.err
		}
		results[r.idx] = r.data
	}

	return osmDataSet{
		roads:      results[0],
		historic:   results[1],
		waterways:  results[2],
		greenAreas: results[3],
		urban:      results[4],
	}, nil
}

// PreloadPOIFilters pre-fetches each POI filter category individually for the
// fixed city bbox so that every user filter request hits the disk cache.
// Each category is fetched with a 1-category slice to match the key produced
// by the per-category frontend requests.
func (h *APIHandler) PreloadPOIFilters() {
	cats := []string{"food", "souvenirs", "groceries", "pharmacy", "toilets"}
	log.Printf("Preloading POI filters (%d categories)…", len(cats))
	for _, cat := range cats {
		if _, err := h.overpassClient.FetchPOIsForFilters(cityBBox, []string{cat}); err != nil {
			log.Printf("POI filter preload failed for %s: %v", cat, err)
		}
	}
	log.Printf("POI filters preloaded")
}

// PreloadArea fetches and caches the graph for the city at startup.
// Uses the fixed cityBBox so preloaded data is valid for any user request.
// Runs in a goroutine so it does not block server start.
func (h *APIHandler) PreloadArea(centerLat, centerLon float64) {
	// Use city centre as start/end — bbox is fixed regardless.
	centre := models.Coordinate{Lat: centerLat, Lon: centerLon}

	log.Printf("Preloading graph for city (bbox %.3f,%.3f → %.3f,%.3f)…",
		cityBBox.South, cityBBox.West, cityBBox.North, cityBBox.East)
	if _, err := h.getOrBuildGraph(centre, centre); err != nil {
		log.Printf("Preload failed (will retry on first request): %v", err)
		return
	}
	log.Printf("Graph preloaded — first route will be instant")
}

// resolveMaxDistance picks the effective physical budget from the request fields.
// Returns 0 if neither is set (C++ engine will use 2× shortest as default).
func resolveMaxDistance(maxDist, maxTime *float64) float64 {
	var d, t float64
	if maxDist != nil {
		d = *maxDist
	}
	if maxTime != nil {
		t = *maxTime * 83.33 // minutes → metres at ~5 km/h
	}
	switch {
	case d > 0 && t > 0:
		return math.Min(d, t)
	case d > 0:
		return d
	case t > 0:
		return t
	default:
		return 0
	}
}

// routeToFeature converts an EngineRoute to a GeoJSON Feature.
func routeToFeature(route models.EngineRoute, nodeIndex map[int64]models.Node,
	name string, props map[string]interface{}) models.GeoJSONFeature {

	coords := make([][]float64, 0, len(route.Path))
	for _, id := range route.Path {
		if n, ok := nodeIndex[id]; ok {
			coords = append(coords, []float64{n.Lon, n.Lat})
		}
	}
	props["name"] = name
	return models.GeoJSONFeature{
		Type:     "Feature",
		Geometry: models.GeoJSONGeometry{Type: "LineString", Coordinates: coords},
		Properties: props,
	}
}

func buildNodeIndex(nodes []models.Node) map[int64]models.Node {
	idx := make(map[int64]models.Node, len(nodes))
	for _, n := range nodes {
		idx[n.ID] = n
	}
	return idx
}

func closestNodeID(nodes []models.Node, coord models.Coordinate) int64 {
	best, bestDist := nodes[0].ID, math.MaxFloat64
	for _, n := range nodes {
		if d := osm.HaversineDistance(coord.Lat, coord.Lon, n.Lat, n.Lon); d < bestDist {
			bestDist = d
			best = n.ID
		}
	}
	return best
}



// classifyFilteredPOI returns (category, poiType) based on OSM tags.
func classifyFilteredPOI(tags map[string]string, categories []string) (string, string) {
	amenity := tags["amenity"]
	shop := tags["shop"]

	for _, cat := range categories {
		switch cat {
		case "food":
			switch amenity {
			case "cafe", "restaurant", "fast_food", "bar", "pub", "ice_cream":
				return "food", amenity
			}
		case "souvenirs":
			switch shop {
			case "gift", "souvenir", "art":
				return "souvenirs", shop
			}
		case "groceries":
			switch shop {
			case "convenience", "bakery", "confectionery", "supermarket":
				return "groceries", shop
			}
		case "pharmacy":
			if amenity == "pharmacy" {
				return "pharmacy", "pharmacy"
			}
		case "toilets":
			if amenity == "toilets" {
				return "toilets", "toilets"
			}
		}
	}
	return "", ""
}


// ahpRankRoutes applies AHP level-2 to rank routes by their criterion scores.
// scores[k][c] = length-weighted aggregate score of route k for criterion c
//               (0=historic, 1=water, 2=green, 3=lively).
// weights[c]   = criterion weight from level-1 AHP.
//
// For each criterion c a pairwise comparison matrix B_c is built:
//   B_c[i][j] = scores[i][c] / scores[j][c]
// The matrix is normalised column-wise and row averages give the priority
// vector v_c. The final score per route is the dot product V[k] · weights.
func ahpRankRoutes(scores [][]float64, weights []float64) []float64 {
	n := len(scores)  // number of routes
	m := len(weights) // number of criteria

	if n == 0 {
		return nil
	}
	if n == 1 {
		return []float64{1.0}
	}

	// V[k][c] = priority of route k under criterion c
	V := make([][]float64, n)
	for k := range V {
		V[k] = make([]float64, m)
	}

	for c := 0; c < m; c++ {
		// Build pairwise comparison matrix B_c[i][j] = S(Ri,c) / S(Rj,c)
		B := make([][]float64, n)
		for i := range B {
			B[i] = make([]float64, n)
			for j := range B[i] {
				denom := scores[j][c]
				if denom < 1e-9 {
					denom = 1e-9
				}
				B[i][j] = scores[i][c] / denom
			}
		}

		// Column sums for normalisation
		colSums := make([]float64, n)
		for j := 0; j < n; j++ {
			for i := 0; i < n; i++ {
				colSums[j] += B[i][j]
			}
		}

		// Normalise and compute row averages → priority vector v_c
		for k := 0; k < n; k++ {
			for j := 0; j < n; j++ {
				if colSums[j] > 1e-9 {
					V[k][c] += B[k][j] / colSums[j]
				}
			}
			V[k][c] /= float64(n)
		}
	}

	// Final score = V × w
	result := make([]float64, n)
	for k := 0; k < n; k++ {
		for c := 0; c < m; c++ {
			result[k] += weights[c] * V[k][c]
		}
	}
	return result
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, msg string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

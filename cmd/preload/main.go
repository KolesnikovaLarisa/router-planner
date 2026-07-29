// Standalone tool: pre-downloads all OSM data and builds + caches the scored
// graph so the server starts instantly on subsequent runs.
package main

import (
	"encoding/json"
	"log"
	"os"

	"route-planner/internal/models"
	"route-planner/internal/osm"
)

func main() {
	const cacheDir = "./data"
	bbox := osm.BBox{South: 59.190, West: 39.820, North: 59.270, East: 39.960}
	centre := models.Coordinate{Lat: 59.2239, Lon: 39.8845}
	client := osm.NewOverpassClient(cacheDir)

	// ── 1. POI filter categories ──────────────────────────────────────────────
	cats := []string{"food", "souvenirs", "groceries", "pharmacy", "toilets"}
	log.Printf("Step 1/3 — POI filter categories (%d)…", len(cats))
	for _, cat := range cats {
		data, err := client.FetchPOIsForFilters(bbox, []string{cat})
		if err != nil {
			log.Printf("  %s: FAILED — %v", cat, err)
			continue
		}
		log.Printf("  %s: OK (%d elements)", cat, len(data.Elements))
	}

	// ── 2. OSM graph datasets ─────────────────────────────────────────────────
	log.Println("Step 2/3 — OSM graph datasets (roads, historic, water, green, urban)…")
	roads, err := client.FetchRoads(bbox)
	if err != nil {
		log.Fatalf("FetchRoads: %v", err)
	}
	log.Printf("  roads: OK")
	historic, err := client.FetchHistoricPOIs(bbox)
	if err != nil {
		log.Fatalf("FetchHistoricPOIs: %v", err)
	}
	log.Printf("  historic: OK")
	waterways, err := client.FetchWaterways(bbox)
	if err != nil {
		log.Fatalf("FetchWaterways: %v", err)
	}
	log.Printf("  waterways: OK")
	greenAreas, err := client.FetchGreenAreas(bbox)
	if err != nil {
		log.Fatalf("FetchGreenAreas: %v", err)
	}
	log.Printf("  green: OK")
	urban, err := client.FetchUrbanPOIs(bbox)
	if err != nil {
		log.Fatalf("FetchUrbanPOIs: %v", err)
	}
	log.Printf("  urban: OK")

	// ── 3. Build and save scored graph ────────────────────────────────────────
	log.Println("Step 3/3 — Building scored graph (may take ~90 s)…")
	input, err := osm.BuildEngineInput(roads, historic, waterways, greenAreas, urban, centre, centre)
	if err != nil {
		log.Fatalf("BuildEngineInput: %v", err)
	}
	log.Printf("  Graph ready: %d nodes, %d edges", len(input.Graph.Nodes), len(input.Graph.Edges))

	b, err := json.Marshal(input.Graph)
	if err != nil {
		log.Fatalf("marshal scored graph: %v", err)
	}
	path := cacheDir + "/scored_graph.json"
	if err := os.WriteFile(path, b, 0o644); err != nil {
		log.Fatalf("write scored graph: %v", err)
	}
	log.Printf("  Saved to %s (%.1f MB)", path, float64(len(b))/1e6)
	log.Println("Done. Server will now start instantly.")
}

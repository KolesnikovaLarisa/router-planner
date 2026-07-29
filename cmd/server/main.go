package main

import (
	"log"
	"net/http"
	"os"

	"route-planner/internal/api"
	"route-planner/internal/engine"
	"route-planner/internal/osm"
)

func main() {
	enginePath := os.Getenv("ENGINE_PATH")
	if enginePath == "" {
		enginePath = "./engine/build/route_engine.exe"
	}

	cacheDir := os.Getenv("CACHE_DIR")
	if cacheDir == "" {
		cacheDir = "./data"
	}
	overpass := osm.NewOverpassClient(cacheDir)
	eng := engine.NewEngineRunner(enginePath)

	handler := api.NewAPIHandler(overpass, eng, cacheDir)
	r := api.NewRouter(handler)

	// Preload graph and POI filters for Vologda city centre in the background.
	go handler.PreloadArea(59.2239, 39.8845)
	go handler.PreloadPOIFilters()

	log.Println("Starting server on :8080")
	if err := http.ListenAndServe(":8080", r); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

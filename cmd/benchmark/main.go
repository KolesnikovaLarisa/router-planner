// cmd/benchmark/main.go — измерение времени трёх запусков Дейкстры
// на графах разного размера (разные bbox внутри Вологды).
//
// Запуск: go run cmd/benchmark/main.go -south 59.215 -north 59.233 -west 39.870 -east 39.898
// Вывод (JSON): {"edges":N,"nodes":N,"time_ms":N,"bbox_km2":N}
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"time"

	"route-planner/internal/engine"
	"route-planner/internal/models"
	"route-planner/internal/osm"
)

func main() {
	south := flag.Float64("south", 59.215, "южная граница bbox")
	north := flag.Float64("north", 59.233, "северная граница bbox")
	west  := flag.Float64("west",  39.870, "западная граница bbox")
	east  := flag.Float64("east",  39.898, "восточная граница bbox")
	cacheDir := flag.String("cache", "./data", "директория кэша")
	flag.Parse()

	bbox := osm.BBox{South: *south, North: *north, West: *west, East: *east}

	// Загружаем все пять наборов данных OSM (из кэша или сети)
	client := osm.NewOverpassClient(*cacheDir)
	log.Printf("Загружаю OSM для bbox %.3f,%.3f → %.3f,%.3f ...", *south, *west, *north, *east)

	roads,    err := client.FetchRoads(bbox);       must(err)
	historic, err := client.FetchHistoricPOIs(bbox); must(err)
	waterways,err := client.FetchWaterways(bbox);    must(err)
	greenAreas,err:= client.FetchGreenAreas(bbox);   must(err)
	urban,    err := client.FetchUrbanPOIs(bbox);    must(err)

	// Берём центр bbox как старт и финиш (для оценки времени; маршрут не важен)
	midLat := (*south + *north) / 2
	midLon := (*west  + *east)  / 2
	start  := models.Coordinate{Lat: midLat - 0.005, Lon: midLon - 0.005}
	end    := models.Coordinate{Lat: midLat + 0.005, Lon: midLon + 0.005}

	log.Printf("Строю граф...")
	t0 := time.Now()
	input, err := osm.BuildEngineInput(roads, historic, waterways, greenAreas, urban, start, end)
	must(err)
	buildMs := time.Since(t0).Milliseconds()
	log.Printf("Граф готов: %d узлов, %d рёбер (построение: %d мс)",
		len(input.Graph.Nodes), len(input.Graph.Edges), buildMs)

	// Запускаем C++-движок три раза (как при реальном запросе интересного маршрута)
	input.Mode             = "interesting"
	input.K                = 3
	input.ComparisonMatrix = [][]float64{
		{1, 1, 1, 1}, {1, 1, 1, 1}, {1, 1, 1, 1}, {1, 1, 1, 1},
	}
	// Находим кратчайший для установки бюджетов
	shortest := &models.EngineInput{
		Graph:     input.Graph,
		Mode:      "shortest",
		StartNode: input.StartNode,
		EndNode:   input.EndNode,
	}
	eng := engine.NewEngineRunner("./engine/build/route_engine.exe")
	shOut, err := eng.Run(shortest)
	must(err)
	dsh := shOut.Route.Distance
	if dsh > 0 {
		input.Budgets = []float64{2.0 * dsh, 2.5 * dsh, 3.5 * dsh}
	}

	// Замер: три запуска Дейкстры (Interesting = 3 Dijkstra внутри C++)
	const RUNS = 3
	var totalMs int64
	for i := 0; i < RUNS; i++ {
		t1 := time.Now()
		_, err := eng.Run(input)
		must(err)
		totalMs += time.Since(t1).Milliseconds()
	}
	avgMs := totalMs / RUNS

	// Площадь bbox (приблизительно)
	latKm  := (*north - *south) * 111.0
	lonKm  := (*east  - *west)  * 111.0 * math.Cos((*south+*north)/2*math.Pi/180)
	areaKm2 := latKm * lonKm

	result := map[string]interface{}{
		"edges":    len(input.Graph.Edges),
		"nodes":    len(input.Graph.Nodes),
		"time_ms":  avgMs,
		"bbox_km2": math.Round(areaKm2*10) / 10,
	}
	out, _ := json.Marshal(result)
	fmt.Println(string(out))
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
		os.Exit(1)
	}
}

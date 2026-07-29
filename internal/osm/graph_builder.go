package osm

import (
	"fmt"
	"math"

	"route-planner/internal/models"
)

// BuildEngineInput constructs the EngineInput from five OSM datasets,
// computing four edge scores for each road segment.
func BuildEngineInput(
	roads *RawOSMData,
	historicPOIs *RawOSMData,
	waterways *RawOSMData,
	greenAreas *RawOSMData,
	urbanPOIs *RawOSMData,
	start, end models.Coordinate,
) (*models.EngineInput, error) {
	// Step 1: build node coordinate map from the road network response.
	nodeMap := make(map[int64]OSMElement)
	for _, el := range roads.Elements {
		if el.Type == "node" {
			nodeMap[el.ID] = el
		}
	}

	// Step 2: pre-process scoring datasets once.
	historicElements := historicPOIs.Elements
	waterwaySegments := ExtractWaterwaySegments(waterways)
	greenElements    := greenAreas.Elements
	greenNodeMap     := BuildGreenNodeMap(greenElements) // built once, reused per edge
	urbanElements    := urbanPOIs.Elements

	// Step 3: build scored edges from ways.
	var edges []models.EngineEdge
	for _, el := range roads.Elements {
		if el.Type != "way" {
			continue
		}
		for i := 0; i+1 < len(el.Nodes); i++ {
			fromEl, ok1 := nodeMap[el.Nodes[i]]
			toEl, ok2 := nodeMap[el.Nodes[i+1]]
			if !ok1 || !ok2 {
				continue
			}

			fLat, fLon := fromEl.Lat, fromEl.Lon
			tLat, tLon := toEl.Lat, toEl.Lon
			dist := HaversineDistance(fLat, fLon, tLat, tLon)

			historic := ScoreHistoric(fLat, fLon, tLat, tLon, historicElements)
			water := ScoreWater(fLat, fLon, tLat, tLon, waterwaySegments)
			green := ScoreGreen(fLat, fLon, tLat, tLon, greenElements, greenNodeMap)
			lively := ScoreLively(fLat, fLon, tLat, tLon, urbanElements)

			edge := models.EngineEdge{
				From:          el.Nodes[i],
				To:            el.Nodes[i+1],
				Distance:      dist,
				HistoricScore: historic,
				WaterScore:    water,
				GreenScore:    green,
				LivelyScore:   lively,
			}
			// All pedestrian roads are treated as bidirectional.
			edges = append(edges, edge)
			edges = append(edges, models.EngineEdge{
				From:          el.Nodes[i+1],
				To:            el.Nodes[i],
				Distance:      dist,
				HistoricScore: historic,
				WaterScore:    water,
				GreenScore:    green,
				LivelyScore:   lively,
			})
		}
	}

	// Step 4-5: collect used nodes, find start/end.
	usedNodes := make(map[int64]bool, len(edges))
	for _, e := range edges {
		usedNodes[e.From] = true
		usedNodes[e.To] = true
	}

	var nodes []models.Node
	for id := range usedNodes {
		if el, ok := nodeMap[id]; ok {
			nodes = append(nodes, models.Node{ID: el.ID, Lat: el.Lat, Lon: el.Lon})
		}
	}

	if len(nodes) == 0 {
		return nil, fmt.Errorf("no road nodes found in the area")
	}

	startNode := findClosestNode(nodes, start)
	endNode := findClosestNode(nodes, end)

	return &models.EngineInput{
		Graph: models.EngineGraph{
			Nodes: nodes,
			Edges: edges,
		},
		StartNode: startNode,
		EndNode:   endNode,
	}, nil
}

func findClosestNode(nodes []models.Node, coord models.Coordinate) int64 {
	bestID := nodes[0].ID
	bestDist := math.MaxFloat64
	for _, n := range nodes {
		if d := HaversineDistance(coord.Lat, coord.Lon, n.Lat, n.Lon); d < bestDist {
			bestDist = d
			bestID = n.ID
		}
	}
	return bestID
}

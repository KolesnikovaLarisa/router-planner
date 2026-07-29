package osm

import "math"

// Segment represents a geographic line segment between two points.
type Segment struct {
	FromLat float64
	FromLon float64
	ToLat   float64
	ToLon   float64
}

// effectiveLatLon returns the usable coordinates for an OSMElement.
// For way elements from "out center;" queries the Center field is used;
// for nodes the top-level Lat/Lon fields are used.
func effectiveLatLon(el OSMElement) (float64, float64) {
	if el.Type == "way" && el.Center != nil {
		return el.Center.Lat, el.Center.Lon
	}
	return el.Lat, el.Lon
}

// ScoreHistoric scores an edge based on the count of historic POIs within 100 m.
// Uses ln-normalisation capped at 1.0: ln(1+count) / ln(1+5).
func ScoreHistoric(fromLat, fromLon, toLat, toLon float64, historicPOIs []OSMElement) float64 {
	count := 0
	for _, poi := range historicPOIs {
		lat, lon := effectiveLatLon(poi)
		if lat == 0 && lon == 0 {
			continue
		}
		if DistanceToSegment(lat, lon, fromLat, fromLon, toLat, toLon) <= 100.0 {
			count++
		}
	}
	return math.Min(1.0, math.Log(1+float64(count))/math.Log(1+5))
}

// ScoreWater scores an edge based on the distance from its midpoint to the nearest
// waterway segment. Linear decay 0–200 m: score = 1 - dist/200.
func ScoreWater(fromLat, fromLon, toLat, toLon float64, waterwaySegments []Segment) float64 {
	midLat, midLon := MidPoint(fromLat, fromLon, toLat, toLon)

	minDist := math.MaxFloat64
	for _, seg := range waterwaySegments {
		dist := DistanceToSegment(midLat, midLon, seg.FromLat, seg.FromLon, seg.ToLat, seg.ToLon)
		if dist < minDist {
			minDist = dist
		}
	}

	if minDist > 200.0 {
		return 0.0
	}
	return 1.0 - (minDist / 200.0)
}

// ExtractWaterwaySegments builds a flat list of segments from a waterway OSM response.
// The response must include resolved node coordinates (obtained with ">; out skel qt;").
func ExtractWaterwaySegments(data *RawOSMData) []Segment {
	nodeMap := make(map[int64]OSMElement)
	for _, el := range data.Elements {
		if el.Type == "node" {
			nodeMap[el.ID] = el
		}
	}

	var segments []Segment
	for _, el := range data.Elements {
		if el.Type != "way" {
			continue
		}
		for i := 0; i+1 < len(el.Nodes); i++ {
			a, okA := nodeMap[el.Nodes[i]]
			b, okB := nodeMap[el.Nodes[i+1]]
			if !okA || !okB {
				continue
			}
			segments = append(segments, Segment{
				FromLat: a.Lat, FromLon: a.Lon,
				ToLat: b.Lat, ToLon: b.Lon,
			})
		}
	}
	return segments
}

// BuildGreenNodeMap pre-computes the node-id→element index for green area data.
// Call once before iterating over edges and pass the result to ScoreGreen.
func BuildGreenNodeMap(greenElements []OSMElement) map[int64]OSMElement {
	m := make(map[int64]OSMElement)
	for _, el := range greenElements {
		if el.Type == "node" {
			m[el.ID] = el
		}
	}
	return m
}

// ScoreGreen scores an edge based on the distance from its midpoint to the nearest
// green area (park, forest, garden). Linear decay 0–150 m: score = 1 - dist/150.
// greenNodeMap must be pre-built with BuildGreenNodeMap to avoid O(N×M) allocations.
func ScoreGreen(fromLat, fromLon, toLat, toLon float64, greenElements []OSMElement, greenNodeMap map[int64]OSMElement) float64 {
	midLat, midLon := MidPoint(fromLat, fromLon, toLat, toLon)

	minDist := math.MaxFloat64
	for _, el := range greenElements {
		switch el.Type {
		case "node":
			if d := HaversineDistance(midLat, midLon, el.Lat, el.Lon); d < minDist {
				minDist = d
			}
		case "way":
			for _, nodeID := range el.Nodes {
				if n, ok := greenNodeMap[nodeID]; ok {
					if d := HaversineDistance(midLat, midLon, n.Lat, n.Lon); d < minDist {
						minDist = d
					}
				}
			}
		}
	}

	if minDist > 150.0 {
		return 0.0
	}
	return 1.0 - (minDist / 150.0)
}

// ScoreLively scores an edge based on the density of cafes and shops within 50 m.
// Uses ln-normalisation capped at 1.0: ln(1+count) / ln(1+8).
// The 50 m radius matches the sensory perception range of street-level activity
// (sound, crowds, smells), which does not carry beyond one block face.
func ScoreLively(fromLat, fromLon, toLat, toLon float64, urbanPOIs []OSMElement) float64 {
	count := 0
	for _, poi := range urbanPOIs {
		lat, lon := effectiveLatLon(poi)
		if lat == 0 && lon == 0 {
			continue
		}
		if DistanceToSegment(lat, lon, fromLat, fromLon, toLat, toLon) <= 50.0 {
			count++
		}
	}
	return math.Min(1.0, math.Log(1+float64(count))/math.Log(1+8))
}


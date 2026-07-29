package osm

// BBox represents a geographic bounding box.
type BBox struct {
	South float64
	West  float64
	North float64
	East  float64
}

// OSMElementCenter holds the center lat/lon for way elements from "out center;" queries.
type OSMElementCenter struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// OSMElement represents a single element returned by the Overpass API.
type OSMElement struct {
	Type   string            `json:"type"`
	ID     int64             `json:"id"`
	Lat    float64           `json:"lat"`
	Lon    float64           `json:"lon"`
	Center *OSMElementCenter `json:"center,omitempty"`
	Tags   map[string]string `json:"tags"`
	Nodes  []int64           `json:"nodes,omitempty"`
}

// RawOSMData represents the top-level response from the Overpass API.
type RawOSMData struct {
	Elements []OSMElement `json:"elements"`
}


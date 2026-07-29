package osm

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultBaseURL = "https://overpass.kumi.systems/api/interpreter"
	requestTimeout = 90 * time.Second
	requestPause   = 1 * time.Second
	maxRetries     = 3
)

// inflightFetch tracks an in-progress Overpass request so concurrent callers
// for the same key wait for one result instead of issuing duplicate requests.
type inflightFetch struct {
	done chan struct{}
	data *RawOSMData
	err  error
}

// OverpassClient communicates with the Overpass API.
type OverpassClient struct {
	baseURL    string
	cacheDir   string     // directory for persistent JSON cache files
	httpClient *http.Client
	lastReq    time.Time
	mu         sync.Mutex // protects lastReq
	cache      sync.Map   // key: string → *RawOSMData (in-memory layer)
	inflightMu sync.Mutex
	inflight   map[string]*inflightFetch // singleflight: one network call per key
}

// NewOverpassClient creates a client that caches responses in cacheDir.
// The directory is created if it does not exist.
func NewOverpassClient(cacheDir string) *OverpassClient {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		log.Printf("osm: cannot create cache dir %q: %v", cacheDir, err)
	}
	return &OverpassClient{
		baseURL:  defaultBaseURL,
		cacheDir: cacheDir,
		httpClient: &http.Client{
			Timeout: requestTimeout,
			Transport: &userAgentTransport{
				inner: http.DefaultTransport,
				agent: "route-planner/1.0 (diploma project, contact: student@university.edu)",
			},
		},
		inflight: make(map[string]*inflightFetch),
	}
}

// cacheKey builds a deterministic key for bbox-scoped requests.
func cacheKey(method string, bbox BBox) string {
	return fmt.Sprintf("%s_%.5f_%.5f_%.5f_%.5f",
		method, bbox.South, bbox.West, bbox.North, bbox.East)
}

// fetchCached implements a three-level cache with singleflight deduplication:
//  1. in-memory sync.Map  (instant)
//  2. disk file           (~ms, survives restarts)
//  3. Overpass HTTP call  (network, result saved to disk)
//
// If multiple goroutines request the same key concurrently only one HTTP
// request is made; all others wait and receive the same result.
func (c *OverpassClient) fetchCached(key, query string) (*RawOSMData, error) {
	// Level 1: memory.
	if v, ok := c.cache.Load(key); ok {
		return v.(*RawOSMData), nil
	}

	// Level 2: disk.
	if data, err := c.loadFromDisk(key); err == nil {
		log.Printf("osm: cache hit (disk) %s", key)
		c.cache.Store(key, data)
		return data, nil
	}

	// Level 3: singleflight — ensure only one network call per key.
	c.inflightMu.Lock()
	if req, ok := c.inflight[key]; ok {
		// Another goroutine is already fetching this key — wait for it.
		c.inflightMu.Unlock()
		<-req.done
		if req.err != nil {
			return nil, req.err
		}
		return req.data, nil
	}
	// Register ourselves as the owner of this fetch.
	req := &inflightFetch{done: make(chan struct{})}
	c.inflight[key] = req
	c.inflightMu.Unlock()

	// Perform the actual network request.
	log.Printf("osm: fetching from Overpass: %s", key)
	data, err := c.execute(query)

	// Store result and signal all waiters.
	req.data = data
	req.err = err
	close(req.done)

	// Clean up inflight entry.
	c.inflightMu.Lock()
	delete(c.inflight, key)
	c.inflightMu.Unlock()

	if err != nil {
		return nil, err
	}
	c.saveToDisk(key, data)
	c.cache.Store(key, data)
	return data, nil
}

// loadFromDisk reads a previously saved response from {cacheDir}/{key}.json.
func (c *OverpassClient) loadFromDisk(key string) (*RawOSMData, error) {
	path := filepath.Join(c.cacheDir, key+".json")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var data RawOSMData
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, err
	}
	return &data, nil
}

// saveToDisk persists the response to {cacheDir}/{key}.json.
// Errors are logged but not returned — caching is best-effort.
func (c *OverpassClient) saveToDisk(key string, data *RawOSMData) {
	path := filepath.Join(c.cacheDir, key+".json")
	b, err := json.Marshal(data)
	if err != nil {
		log.Printf("osm: marshal error for %s: %v", key, err)
		return
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		log.Printf("osm: cannot write cache file %s: %v", path, err)
		return
	}
	log.Printf("osm: saved to disk: %s", path)
}

// bboxStr formats a bbox as "south,west,north,east".
func bboxStr(bbox BBox) string {
	return fmt.Sprintf("%f,%f,%f,%f", bbox.South, bbox.West, bbox.North, bbox.East)
}

// FetchRoads retrieves the pedestrian road network within the bounding box.
func (c *OverpassClient) FetchRoads(bbox BBox) (*RawOSMData, error) {
	key := cacheKey("roads", bbox)
	b := bboxStr(bbox)
	query := fmt.Sprintf(`[out:json][timeout:55];
(
  way["highway"~"^(residential|tertiary|secondary|primary|pedestrian|footway|path|living_street|unclassified)$"](%s);
);
out body;
>;
out skel qt;`, b)
	return c.fetchCached(key, query)
}

// FetchHistoricPOIs retrieves historic sites, monuments, and places of worship.
func (c *OverpassClient) FetchHistoricPOIs(bbox BBox) (*RawOSMData, error) {
	key := cacheKey("historic", bbox)
	b := bboxStr(bbox)
	query := fmt.Sprintf(`[out:json][timeout:55];
(
  node["historic"](%s);
  way["historic"](%s);
  node["tourism"~"attraction|artwork|viewpoint"](%s);
  node["building"~"cathedral|church|chapel"](%s);
  way["building"~"cathedral|church|chapel"](%s);
  node["amenity"="place_of_worship"](%s);
);
out center;`, b, b, b, b, b, b)
	return c.fetchCached(key, query)
}

// FetchWaterways retrieves rivers, canals, and embankments with full node geometry.
func (c *OverpassClient) FetchWaterways(bbox BBox) (*RawOSMData, error) {
	key := cacheKey("water", bbox)
	b := bboxStr(bbox)
	query := fmt.Sprintf(`[out:json][timeout:55];
(
  way["waterway"~"river|canal|stream"](%s);
  way["natural"="water"](%s);
  way["man_made"="embankment"](%s);
);
out body;
>;
out skel qt;`, b, b, b)
	return c.fetchCached(key, query)
}

// FetchGreenAreas retrieves parks, forests, and other green areas with full node geometry.
func (c *OverpassClient) FetchGreenAreas(bbox BBox) (*RawOSMData, error) {
	key := cacheKey("green", bbox)
	b := bboxStr(bbox)
	query := fmt.Sprintf(`[out:json][timeout:55];
(
  way["leisure"~"park|garden|nature_reserve"](%s);
  node["leisure"~"park|garden|nature_reserve"](%s);
  way["natural"~"wood|grassland"](%s);
  way["landuse"~"forest|grass"](%s);
);
out body;
>;
out skel qt;`, b, b, b, b)
	return c.fetchCached(key, query)
}

// FetchUrbanPOIs retrieves cafes, restaurants, and shops (lively street indicators).
func (c *OverpassClient) FetchUrbanPOIs(bbox BBox) (*RawOSMData, error) {
	key := cacheKey("urban", bbox)
	b := bboxStr(bbox)
	query := fmt.Sprintf(`[out:json][timeout:55];
(
  node["amenity"~"cafe|restaurant|fast_food|bar|pub|ice_cream"](%s);
  node["shop"](%s);
);
out center;`, b, b)
	return c.fetchCached(key, query)
}

// FetchPOIsForFilters fetches POIs by requested filter categories.
// Supported categories: "food", "souvenirs", "groceries", "pharmacy", "toilets".
func (c *OverpassClient) FetchPOIsForFilters(bbox BBox, categories []string) (*RawOSMData, error) {
	if len(categories) == 0 {
		return &RawOSMData{}, nil
	}

	sorted := make([]string, len(categories))
	copy(sorted, categories)
	sort.Strings(sorted)
	key := fmt.Sprintf("filter_%s_%.5f_%.5f_%.5f_%.5f",
		strings.Join(sorted, ","), bbox.South, bbox.West, bbox.North, bbox.East)

	b := bboxStr(bbox)

	var parts []string
	for _, cat := range sorted {
		switch cat {
		case "food":
			parts = append(parts,
				fmt.Sprintf(`node["amenity"~"cafe|restaurant|fast_food|bar|pub|ice_cream"](%s);`, b))
		case "souvenirs":
			parts = append(parts,
				fmt.Sprintf(`node["shop"~"gift|souvenir|art"](%s);`, b))
		case "groceries":
			parts = append(parts,
				fmt.Sprintf(`node["shop"~"convenience|bakery|confectionery|supermarket"](%s);`, b))
		case "pharmacy":
			parts = append(parts,
				fmt.Sprintf(`node["amenity"="pharmacy"](%s);`, b))
		case "toilets":
			parts = append(parts,
				fmt.Sprintf(`node["amenity"="toilets"](%s);`, b))
		}
	}

	if len(parts) == 0 {
		return &RawOSMData{}, nil
	}

	query := fmt.Sprintf("[out:json][timeout:55];\n(\n%s\n);\nout center;",
		strings.Join(parts, "\n"))
	return c.fetchCached(key, query)
}

// execute sends a query to Overpass with retries and throttling.
func (c *OverpassClient) execute(query string) (*RawOSMData, error) {
	var lastErr error
	for attempt := 0; attempt < maxRetries; attempt++ {
		c.throttle()

		resp, err := c.httpClient.PostForm(c.baseURL, url.Values{
			"data": {query},
		})
		if err != nil {
			lastErr = fmt.Errorf("overpass request failed: %w", err)
			continue
		}

		if resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode == http.StatusGatewayTimeout ||
			resp.StatusCode == http.StatusBadGateway {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			lastErr = fmt.Errorf("overpass returned status %d: %s",
				resp.StatusCode, strings.TrimSpace(string(body)))
			time.Sleep(time.Duration(attempt+1) * 15 * time.Second)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return nil, fmt.Errorf("overpass returned status %d: %s",
				resp.StatusCode, strings.TrimSpace(string(body)))
		}

		var data RawOSMData
		if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("failed to decode overpass response: %w", err)
		}
		resp.Body.Close()
		return &data, nil
	}
	return nil, lastErr
}

// userAgentTransport wraps an http.RoundTripper to inject a User-Agent header.
type userAgentTransport struct {
	inner http.RoundTripper
	agent string
}

func (t *userAgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("User-Agent", t.agent)
	return t.inner.RoundTrip(r)
}

// throttle ensures at least requestPause between consecutive requests.
func (c *OverpassClient) throttle() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.lastReq.IsZero() {
		if elapsed := time.Since(c.lastReq); elapsed < requestPause {
			time.Sleep(requestPause - elapsed)
		}
	}
	c.lastReq = time.Now()
}

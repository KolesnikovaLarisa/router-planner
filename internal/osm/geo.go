package osm

import "math"

const earthRadius = 6371000.0 // meters

// HaversineDistance returns the distance in meters between two geographic points.
func HaversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := degToRad(lat2 - lat1)
	dLon := degToRad(lon2 - lon1)

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(degToRad(lat1))*math.Cos(degToRad(lat2))*
			math.Sin(dLon/2)*math.Sin(dLon/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadius * c
}

// DistanceToSegment returns the shortest distance in meters from point (pLat, pLon)
// to the line segment defined by (aLat, aLon) — (bLat, bLon).
// Longitude differences are scaled by cos(lat) to account for meridian convergence.
func DistanceToSegment(pLat, pLon, aLat, aLon, bLat, bLon float64) float64 {
	cosLat := math.Cos((aLat+bLat) / 2.0 * math.Pi / 180.0)
	ap := [2]float64{pLat - aLat, (pLon - aLon) * cosLat}
	ab := [2]float64{bLat - aLat, (bLon - aLon) * cosLat}
	abLen2 := ab[0]*ab[0] + ab[1]*ab[1]
	if abLen2 == 0 {
		return HaversineDistance(pLat, pLon, aLat, aLon)
	}
	t := (ap[0]*ab[0] + ap[1]*ab[1]) / abLen2
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	closestLat := aLat + t*(bLat-aLat)
	closestLon := aLon + t*(bLon-aLon)
	return HaversineDistance(pLat, pLon, closestLat, closestLon)
}

// MidPoint returns the geographic midpoint between two coordinates.
// Accurate enough for short edge segments (< a few km).
func MidPoint(lat1, lon1, lat2, lon2 float64) (float64, float64) {
	return (lat1 + lat2) / 2, (lon1 + lon2) / 2
}

func degToRad(deg float64) float64 {
	return deg * math.Pi / 180
}

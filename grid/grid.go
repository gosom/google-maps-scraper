// Package grid provides utilities to divide a geographic bounding box into a
// grid of smaller cells. This is useful for overcoming Google Maps' ~120
// results-per-search limit: by splitting a large area into many small cells
// and issuing one search per cell, you can retrieve far more results.
package grid

import (
	"fmt"
	"iter"
	"math"
	"strconv"
	"strings"
)

const kmPerDegreeLat = 111.32
const minCosLatitude = 1e-6
const coordinateResolution = 1e-6 // GeoCoordinates prints six decimal places.

// BoundingBox represents a geographic rectangle defined by two corners.
type BoundingBox struct {
	MinLat float64
	MinLon float64
	MaxLat float64
	MaxLon float64
}

// Contains reports whether a finite coordinate lies inside the box, including its edges.
func (b BoundingBox) Contains(lat, lon float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lon) &&
		!math.IsInf(lat, 0) && !math.IsInf(lon, 0) &&
		lat >= b.MinLat && lat <= b.MaxLat && lon >= b.MinLon && lon <= b.MaxLon
}

// ParseBoundingBox parses a string with format "minLat,minLon,maxLat,maxLon".
// Example: "40.30,-3.80,40.50,-3.60"
func ParseBoundingBox(s string) (BoundingBox, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return BoundingBox{}, fmt.Errorf("invalid bounding box %q: expected format minLat,minLon,maxLat,maxLon", s)
	}

	vals := make([]float64, 4)

	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return BoundingBox{}, fmt.Errorf("invalid bounding box value %q: %w", p, err)
		}

		if math.IsNaN(v) || math.IsInf(v, 0) {
			return BoundingBox{}, fmt.Errorf("invalid bounding box value %q: must be finite", p)
		}

		vals[i] = v
	}

	bbox := BoundingBox{
		MinLat: vals[0],
		MinLon: vals[1],
		MaxLat: vals[2],
		MaxLon: vals[3],
	}

	if bbox.MinLat >= bbox.MaxLat {
		return BoundingBox{}, fmt.Errorf("minLat (%f) must be less than maxLat (%f)", bbox.MinLat, bbox.MaxLat)
	}

	if bbox.MinLon >= bbox.MaxLon {
		return BoundingBox{}, fmt.Errorf("minLon (%f) must be less than maxLon (%f)", bbox.MinLon, bbox.MaxLon)
	}

	if bbox.MinLat < -90 || bbox.MinLat > 90 {
		return BoundingBox{}, fmt.Errorf("minLat (%f) must be between -90 and 90", bbox.MinLat)
	}

	if bbox.MaxLat < -90 || bbox.MaxLat > 90 {
		return BoundingBox{}, fmt.Errorf("maxLat (%f) must be between -90 and 90", bbox.MaxLat)
	}

	if bbox.MinLon < -180 || bbox.MinLon > 180 {
		return BoundingBox{}, fmt.Errorf("minLon (%f) must be between -180 and 180", bbox.MinLon)
	}

	if bbox.MaxLon < -180 || bbox.MaxLon > 180 {
		return BoundingBox{}, fmt.Errorf("maxLon (%f) must be between -180 and 180", bbox.MaxLon)
	}

	return bbox, nil
}

// Cell represents the center point of a grid cell.
type Cell struct {
	Lat float64
	Lon float64
}

// GeoCoordinates returns the cell center in "lat,lon" format, ready to pass
// to gmaps.NewGmapJob as the geoCoordinates parameter.
func (c Cell) GeoCoordinates() string {
	return fmt.Sprintf("%f,%f", c.Lat, c.Lon)
}

// GenerateCells divides bbox into a grid where each cell is approximately
// cellSizeKm × cellSizeKm. It returns the center point of every cell.
//
// The longitude step is adjusted for the latitude of the bounding box centre
// so that cells are roughly square on the ground. Each side is split into a
// whole number of equal cells (rounding the count up), so the cells cover the
// entire bounding box and are at most cellSizeKm wide.
//
// Example: a 20×20 km area with cellSizeKm=1 produces ~400 cells.
func GenerateCells(bbox BoundingBox, cellSizeKm float64) []Cell {
	count := EstimateCellCount(bbox, cellSizeKm)
	if count == 0 {
		return nil
	}

	cells := make([]Cell, 0, count)
	for cell := range Cells(bbox, cellSizeKm) {
		cells = append(cells, cell)
	}

	return cells
}

// Cells yields the same centers as GenerateCells, one row at a time from south to north.
func Cells(bbox BoundingBox, cellSizeKm float64) iter.Seq[Cell] {
	return func(yield func(Cell) bool) {
		latCells, lonCells := cellCounts(bbox, cellSizeKm)
		if latCells == 0 || lonCells == 0 {
			return
		}

		latStep := (bbox.MaxLat - bbox.MinLat) / float64(latCells)
		lonStep := (bbox.MaxLon - bbox.MinLon) / float64(lonCells)

		// Each centre is half a step from its cell's lower edge.
		for i := range latCells {
			lat := bbox.MinLat + (float64(i)+0.5)*latStep

			for j := range lonCells {
				lon := bbox.MinLon + (float64(j)+0.5)*lonStep
				if !yield(Cell{Lat: lat, Lon: lon}) {
					return
				}
			}
		}
	}
}

// EstimateCellCount returns how many cells GenerateCells would produce
// without allocating them. It returns zero if the count cannot fit in an int.
func EstimateCellCount(bbox BoundingBox, cellSizeKm float64) int {
	latCells, lonCells := cellCounts(bbox, cellSizeKm)

	return latCells * lonCells
}

// HasUniqueCoordinateIDs reports whether cell spacing preserves distinct
// centers when GeoCoordinates rounds them to six decimal places.
func HasUniqueCoordinateIDs(bbox BoundingBox, cellSizeKm float64) bool {
	rows, cols := cellCounts(bbox, cellSizeKm)

	return (rows <= 1 || (bbox.MaxLat-bbox.MinLat)/float64(rows) > coordinateResolution) &&
		(cols <= 1 || (bbox.MaxLon-bbox.MinLon)/float64(cols) > coordinateResolution)
}

// cellCounts returns how many cells of at most cellSizeKm fit along each side
// of bbox, rounding up so that the cells cover the whole box.
func cellCounts(bbox BoundingBox, cellSizeKm float64) (latCells, lonCells int) {
	cellSizeKm = normalizeCellSizeKm(cellSizeKm)

	latStep := cellSizeKm / kmPerDegreeLat
	lonStep := calculateLonStep(bbox, cellSizeKm)

	rows := math.Ceil((bbox.MaxLat - bbox.MinLat) / latStep)
	cols := math.Ceil((bbox.MaxLon - bbox.MinLon) / lonStep)

	const intLimit = -float64(math.MinInt)
	if !(rows > 0 && rows < intLimit && cols > 0 && cols < intLimit) {
		return 0, 0
	}

	latCells, lonCells = int(rows), int(cols)
	if lonCells > math.MaxInt/latCells {
		return 0, 0
	}

	return latCells, lonCells
}

func normalizeCellSizeKm(cellSizeKm float64) float64 {
	if cellSizeKm <= 0 {
		return 1.0
	}

	return cellSizeKm
}

func calculateLonStep(bbox BoundingBox, cellSizeKm float64) float64 {
	midLat := (bbox.MinLat + bbox.MaxLat) / 2
	cosMidLat := math.Cos(midLat * math.Pi / 180)

	if math.Abs(cosMidLat) < minCosLatitude {
		if cosMidLat < 0 {
			cosMidLat = -minCosLatitude
		} else {
			cosMidLat = minCosLatitude
		}
	}

	return cellSizeKm / (kmPerDegreeLat * cosMidLat)
}

package vmramseries

import (
	"errors"
	"time"
)

// seriesRAMPoint is one load point: the active series held and the resident memory used.
type seriesRAMPoint struct {
	series int
	rss    float64
}

// ramFit is the least-squares line through the load points: marginal bytes per series, fixed
// baseline bytes, and R2.
type ramFit struct {
	bytesPerSeries float64
	baselineBytes  float64
	r2             float64
}

var (
	// errTooFewPoints refuses a fit that a single reading could satisfy.
	errTooFewPoints = errors.New("vmramseries: a fit needs at least two load points")
	// errFlatLoad refuses load points that all sit at one series count, which carry no slope.
	errFlatLoad = errors.New("vmramseries: load points do not vary in series count")
)

// fitSeriesRAM returns the least-squares line of resident memory against active series.
func fitSeriesRAM(points []seriesRAMPoint) (ramFit, error) {
	if len(points) < 2 {
		return ramFit{}, errTooFewPoints
	}

	n := float64(len(points))
	var sumX, sumY float64
	for _, p := range points {
		sumX += float64(p.series)
		sumY += p.rss
	}
	meanX, meanY := sumX/n, sumY/n

	var varX, covXY float64
	for _, p := range points {
		dx := float64(p.series) - meanX
		varX += dx * dx
		covXY += dx * (p.rss - meanY)
	}
	if varX == 0 {
		return ramFit{}, errFlatLoad
	}

	slope := covXY / varX
	intercept := meanY - slope*meanX

	var residual, total float64
	for _, p := range points {
		d := p.rss - (intercept + slope*float64(p.series))
		residual += d * d
		dy := p.rss - meanY
		total += dy * dy
	}
	// Equal readings leave nothing to explain, and the line passes through them: a perfect fit.
	r2 := 1.0
	if total > 0 {
		r2 = 1 - residual/total
	}

	return ramFit{bytesPerSeries: slope, baselineBytes: intercept, r2: r2}, nil
}

// projectRAMBytes is the memory the fit predicts for a series count: baseline plus marginal cost.
func (f ramFit) projectRAMBytes(series int) float64 {
	return f.baselineBytes + f.bytesPerSeries*float64(series)
}

// marginalRAMBytes is the fit's per-series cost scaled to a series count, baseline excluded.
func (f ramFit) marginalRAMBytes(series int) float64 {
	return f.bytesPerSeries * float64(series)
}

// naiveBytesPerSeries is one RSS reading divided by its series count, baseline included.
func naiveBytesPerSeries(p seriesRAMPoint) float64 {
	if p.series == 0 {
		return 0
	}
	return p.rss / float64(p.series)
}

// projectDiskBytes projects on-disk cost with one sample per series per cadence tick over the
// retention window.
func projectDiskBytes(bytesPerSample float64, activeSeries int, retention, cadence time.Duration) float64 {
	samplesPerSeries := float64(retention) / float64(cadence)
	return bytesPerSample * samplesPerSeries * float64(activeSeries)
}

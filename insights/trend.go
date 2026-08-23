package insights

import (
	"math"
	"sort"
	"time"

	"hwj-macgo-0020/domain"
)

func buildTrendPoints(snapshots []domain.HistorySnapshot, start, end time.Time, width time.Duration) []TrendPoint {
	if len(snapshots) == 0 || width <= 0 || !start.Before(end) {
		return []TrendPoint{}
	}
	points := make([]TrendPoint, 0, int(end.Sub(start)/width)+1)
	position := 0
	for bucketStart := start; bucketStart.Before(end); bucketStart = bucketStart.Add(width) {
		bucketEnd := bucketStart.Add(width)
		if bucketEnd.After(end) {
			bucketEnd = end
		}
		point := TrendPoint{Start: bucketStart, End: bucketEnd}
		riskTotal := 0
		failureTotal := 0.0
		for position < len(snapshots) && snapshots[position].CapturedAt.Before(bucketEnd) {
			snapshot := snapshots[position]
			if !snapshot.CapturedAt.Before(bucketStart) {
				risk := snapshot.RiskLevel()
				point.Samples++
				riskTotal += risk
				failureTotal += snapshot.FailureRatio
				if risk > point.MaximumRisk {
					point.MaximumRisk = risk
				}
			}
			position++
		}
		if point.Samples > 0 {
			point.AverageRisk = float64(riskTotal) / float64(point.Samples)
			point.FailureRatio = failureTotal / float64(point.Samples)
			points = append(points, point)
		}
	}
	return points
}

func trendStatistics(points []TrendPoint) (float64, float64) {
	if len(points) < 2 {
		return 0, 0
	}
	meanX := float64(len(points)-1) / 2
	meanY := 0.0
	for _, point := range points {
		meanY += point.AverageRisk
	}
	meanY /= float64(len(points))
	numerator := 0.0
	denominator := 0.0
	variance := 0.0
	for index, point := range points {
		deltaX := float64(index) - meanX
		deltaY := point.AverageRisk - meanY
		numerator += deltaX * deltaY
		denominator += deltaX * deltaX
		variance += deltaY * deltaY
	}
	slope := 0.0
	if denominator > 0 {
		slope = numerator / denominator
	}
	return slope, math.Sqrt(variance / float64(len(points)))
}

func classifyTrend(points []TrendPoint, slope float64, options AnalyzerOptions) TrendDirection {
	if len(points) < options.MinTrendPoints || math.Abs(slope) <= options.StableSlope {
		return TrendStable
	}
	if slope < 0 {
		return TrendImproving
	}
	return TrendWorsening
}

func stateDurations(transitions []domain.TransitionDecision, snapshots []domain.HistorySnapshot, start, end time.Time) []StateDuration {
	if !start.Before(end) {
		return []StateDuration{}
	}
	current := domain.StateClosed
	if len(snapshots) > 0 {
		current = snapshots[0].State
	}
	for _, transition := range transitions {
		if transition.EffectiveAt.After(start) {
			break
		}
		current = transition.ToState
	}
	durations := make(map[domain.State]time.Duration)
	cursor := start
	for _, transition := range transitions {
		if transition.EffectiveAt.Before(start) {
			continue
		}
		if transition.EffectiveAt.After(end) {
			break
		}
		if transition.EffectiveAt.After(cursor) {
			durations[current] += transition.EffectiveAt.Sub(cursor)
		}
		current = transition.ToState
		cursor = transition.EffectiveAt
	}
	if cursor.Before(end) {
		durations[current] += end.Sub(cursor)
	}
	result := make([]StateDuration, 0, len(durations))
	for state, duration := range durations {
		result = append(result, StateDuration{State: state, Duration: duration})
	}
	sort.Slice(result, func(left, right int) bool {
		return result[left].State < result[right].State
	})
	return result
}

// MovingAverage smooths a trend using a trailing window. The first values use
// all points available so the output length always equals the input length.
func MovingAverage(points []TrendPoint, window int) []TrendPoint {
	if window <= 0 || len(points) == 0 {
		return []TrendPoint{}
	}
	result := make([]TrendPoint, len(points))
	riskSum := 0.0
	failureSum := 0.0
	for index, point := range points {
		riskSum += point.AverageRisk
		failureSum += point.FailureRatio
		if index >= window {
			riskSum -= points[index-window].AverageRisk
			failureSum -= points[index-window].FailureRatio
		}
		count := index + 1
		if count > window {
			count = window
		}
		result[index] = point
		result[index].AverageRisk = riskSum / float64(count)
		result[index].FailureRatio = failureSum / float64(count)
	}
	return result
}

// ExponentialMovingAverage returns the latest smoothed risk value.
func ExponentialMovingAverage(points []TrendPoint, alpha float64) float64 {
	if len(points) == 0 || alpha <= 0 || alpha > 1 {
		return 0
	}
	value := points[0].AverageRisk
	for _, point := range points[1:] {
		value = alpha*point.AverageRisk + (1-alpha)*value
	}
	return value
}

// RiskPercentile returns a nearest-rank percentile of point average risk.
func RiskPercentile(points []TrendPoint, percentile float64) float64 {
	if len(points) == 0 || percentile < 0 || percentile > 1 {
		return 0
	}
	values := make([]float64, len(points))
	for index, point := range points {
		values[index] = point.AverageRisk
	}
	sort.Float64s(values)
	if percentile == 0 {
		return values[0]
	}
	index := int(math.Ceil(percentile*float64(len(values)))) - 1
	if index >= len(values) {
		index = len(values) - 1
	}
	return values[index]
}

// ConsecutiveRiskWindows counts trailing points whose average risk is at or
// above the supplied threshold.
func ConsecutiveRiskWindows(points []TrendPoint, threshold float64) int {
	count := 0
	for index := len(points) - 1; index >= 0; index-- {
		if points[index].AverageRisk < threshold {
			break
		}
		count++
	}
	return count
}

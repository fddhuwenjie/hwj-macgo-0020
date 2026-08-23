package insights

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"
)

// WriteServiceJSON writes a single report without retaining caller-owned
// backing slices. Pretty output is useful for archived offline diagnostics.
func WriteServiceJSON(writer io.Writer, report ServiceReport, pretty bool) error {
	if writer == nil {
		return fmt.Errorf("insights: writer is required")
	}
	copyReport := report.Copy()
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	if pretty {
		encoder.SetIndent("", "  ")
	}
	if err := encoder.Encode(copyReport); err != nil {
		return fmt.Errorf("insights: encode service report: %w", err)
	}
	return nil
}

// WriteFleetJSON writes a fleet report as stable JSON.
func WriteFleetJSON(writer io.Writer, report FleetReport, pretty bool) error {
	if writer == nil {
		return fmt.Errorf("insights: writer is required")
	}
	copyReport := report.Copy()
	copyReport.Alerts = alertsFromTopServices(copyReport.TopServices)
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	if pretty {
		encoder.SetIndent("", "  ")
	}
	if err := encoder.Encode(copyReport); err != nil {
		return fmt.Errorf("insights: encode fleet report: %w", err)
	}
	return nil
}

func alertsFromTopServices(reports []ServiceReport) []Alert {
	alerts := make([]Alert, 0)
	for _, report := range reports {
		alerts = append(alerts, report.Alerts...)
	}
	alerts = deduplicateAlerts(alerts)
	sortAlerts(alerts)
	return alerts
}

// WriteFleetCSV writes one row per top service for spreadsheet inspection.
func WriteFleetCSV(writer io.Writer, report FleetReport) error {
	if writer == nil {
		return fmt.Errorf("insights: writer is required")
	}
	csvWriter := csv.NewWriter(writer)
	header := []string{
		"service_id",
		"generated_at",
		"state",
		"risk_score",
		"risk_band",
		"average_risk",
		"peak_risk",
		"failure_ratio",
		"trend",
		"trend_slope",
		"risk_volatility",
		"recovery_progress",
		"recovery_ready",
		"stale",
		"alert_count",
	}
	if err := csvWriter.Write(header); err != nil {
		return fmt.Errorf("insights: write csv header: %w", err)
	}
	for _, service := range report.TopServices {
		state := "unknown"
		if service.LatestSnapshot != nil {
			state = service.LatestSnapshot.State.String()
		}
		row := []string{
			service.ServiceID,
			service.GeneratedAt.UTC().Format(time.RFC3339Nano),
			state,
			strconv.Itoa(service.RiskScore),
			service.RiskBand.String(),
			formatFloat(service.AverageRisk),
			strconv.Itoa(service.PeakRisk),
			formatFloat(service.FailureRatio),
			service.Trend.String(),
			formatFloat(service.TrendSlope),
			formatFloat(service.RiskVolatility),
			formatFloat(service.RecoveryProgress),
			strconv.FormatBool(service.RecoveryReady),
			strconv.FormatBool(service.Stale),
			strconv.Itoa(len(service.Alerts)),
		}
		if err := csvWriter.Write(row); err != nil {
			return fmt.Errorf("insights: write csv service %q: %w", service.ServiceID, err)
		}
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return fmt.Errorf("insights: flush csv: %w", err)
	}
	return nil
}

// WriteAlertsCSV writes all fleet alerts in deterministic report order.
func WriteAlertsCSV(writer io.Writer, report FleetReport) error {
	if writer == nil {
		return fmt.Errorf("insights: writer is required")
	}
	csvWriter := csv.NewWriter(writer)
	if err := csvWriter.Write([]string{
		"service_id",
		"code",
		"severity",
		"summary",
		"observed_at",
		"value",
		"threshold",
	}); err != nil {
		return fmt.Errorf("insights: write alert csv header: %w", err)
	}
	for _, alert := range report.Alerts {
		row := []string{
			alert.ServiceID,
			alert.Code,
			alert.Severity.String(),
			alert.Summary,
			alert.ObservedAt.UTC().Format(time.RFC3339Nano),
			formatFloat(alert.Value),
			formatFloat(alert.Threshold),
		}
		if err := csvWriter.Write(row); err != nil {
			return fmt.Errorf("insights: write alert csv row: %w", err)
		}
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return fmt.Errorf("insights: flush alert csv: %w", err)
	}
	return nil
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', 6, 64)
}

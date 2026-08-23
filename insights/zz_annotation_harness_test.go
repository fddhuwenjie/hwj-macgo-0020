package insights

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func bug12Alert(serviceID, code string) Alert {
	return Alert{
		Code: code, ServiceID: serviceID, Severity: SeverityWarning,
		Summary: "operational alert", ObservedAt: time.Unix(1_700_012_000, 0).UTC(),
	}
}

func TestBug12TriggerFleetExportKeepsAlertsOutsideTopServices(t *testing.T) {
	report := FleetReport{
		GeneratedAt: time.Unix(1_700_012_000, 0).UTC(),
		ServiceCount: 2, StaleCount: 1,
		TopServices: []ServiceReport{{ServiceID: "edge-a", Alerts: []Alert{bug12Alert("edge-a", "critical_risk")}}},
		Alerts: []Alert{
			bug12Alert("edge-a", "critical_risk"),
			bug12Alert("edge-z", "history_stale"),
		},
	}
	var output bytes.Buffer
	if err := WriteFleetJSON(&output, report, false); err != nil {
		t.Fatalf("write fleet JSON: %v", err)
	}
	var exported FleetReport
	if err := json.Unmarshal(output.Bytes(), &exported); err != nil {
		t.Fatalf("decode exported fleet JSON: %v", err)
	}
	if exported.StaleCount != 1 {
		t.Fatalf("stale count = %d, want 1", exported.StaleCount)
	}
	for _, alert := range exported.Alerts {
		if alert.ServiceID == "edge-z" && alert.Code == "history_stale" {
			return
		}
	}
	t.Fatalf("fleet export lost an alert outside TopServices: %#v", exported.Alerts)
}

func TestBug12ControlExportPreservesTopServiceAlertAndInput(t *testing.T) {
	report := FleetReport{
		GeneratedAt: time.Unix(1_700_012_000, 0).UTC(),
		TopServices: []ServiceReport{{ServiceID: "edge-a", Alerts: []Alert{bug12Alert("edge-a", "critical_risk")}}},
		Alerts: []Alert{bug12Alert("edge-a", "critical_risk")},
	}
	var output bytes.Buffer
	if err := WriteFleetJSON(&output, report, true); err != nil {
		t.Fatalf("write fleet JSON: %v", err)
	}
	if len(report.Alerts) != 1 || report.Alerts[0].Code != "critical_risk" {
		t.Fatalf("export mutated caller report: %#v", report.Alerts)
	}
	var exported FleetReport
	if err := json.Unmarshal(output.Bytes(), &exported); err != nil {
		t.Fatalf("decode exported fleet JSON: %v", err)
	}
	if len(exported.Alerts) != 1 || exported.Alerts[0].Code != "critical_risk" {
		t.Fatalf("top-service alert missing after export: %#v", exported.Alerts)
	}
}

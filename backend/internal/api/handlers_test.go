package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/raminfathi/railmotion/internal/control"
	"github.com/raminfathi/railmotion/internal/domain"
)

func setupTestApp() *fiber.App {
	app := fiber.New()
	RegisterRoutes(app)
	return app
}

func TestPresetsAndHealthEndpoints(t *testing.T) {
	app := setupTestApp()

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	resp, err := app.Test(req, -1)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/health, got err=%v status=%d", err, resp.StatusCode)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/presets", nil)
	resp2, err := app.Test(req2, -1)
	if err != nil || resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/presets, got err=%v status=%d", err, resp2.StatusCode)
	}

	var catalog domain.PresetCatalog
	if err := json.NewDecoder(resp2.Body).Decode(&catalog); err != nil {
		t.Fatalf("failed to decode presets: %v", err)
	}
	if len(catalog.Trains) < 4 || len(catalog.Routes) < 3 {
		t.Fatalf("expected at least 4 trains and 3 routes, got %d trains, %d routes", len(catalog.Trains), len(catalog.Routes))
	}
}

func TestSimulateEcoAndCSVEndpoints(t *testing.T) {
	app := setupTestApp()
	presets := domain.DefaultPresets()

	// 1. Test /api/eco-optimize
	ecoPayload, _ := json.Marshal(EcoOptimizeRequest{
		Train: presets.Trains[0],
		Route: presets.Routes[0],
		Optimizer: control.EcoOptimizerConfig{
			MaxTimeIncreasePct: 6.0,
			TimeStepS:          0.5,
			TripsPerYear:       730,
		},
	})
	reqEco := httptest.NewRequest(http.MethodPost, "/api/eco-optimize", bytes.NewReader(ecoPayload))
	reqEco.Header.Set("Content-Type", "application/json")
	respEco, err := app.Test(reqEco, -1)
	if err != nil || respEco.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/eco-optimize, got err=%v status=%d", err, respEco.StatusCode)
	}

	var ecoOut EcoOptimizeResponse
	if err := json.NewDecoder(respEco.Body).Decode(&ecoOut); err != nil {
		t.Fatalf("failed to decode eco response: %v", err)
	}
	if ecoOut.Optimization.FuelSavedLiters <= 0 || len(ecoOut.ATPCurves) == 0 {
		t.Fatalf("expected positive fuel savings and non-empty ATP curves")
	}

	// 2. Test /api/export/csv
	simPayload, _ := json.Marshal(SimulateRequest{
		Train:  presets.Trains[0],
		Route:  presets.Routes[2],
		Config: domain.SimulationConfig{TimeStepS: 0.5, SampleEverySteps: 4},
	})
	reqCSV := httptest.NewRequest(http.MethodPost, "/api/export/csv", bytes.NewReader(simPayload))
	reqCSV.Header.Set("Content-Type", "application/json")
	respCSV, err := app.Test(reqCSV, -1)
	if err != nil || respCSV.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/export/csv, got err=%v status=%d", err, respCSV.StatusCode)
	}
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(respCSV.Body)
	if !strings.Contains(buf.String(), "Time_s,Position_m,Speed_kmh") {
		t.Fatalf("unexpected CSV header: %s", buf.String()[:80])
	}
}

func TestAnalyzeEndpoint(t *testing.T) {
	app := setupTestApp()
	presets := domain.DefaultPresets()

	payload, _ := json.Marshal(AnalyzeRequest{
		Train:               presets.Trains[2], // 2x GT26CW freight
		GradePermille:       15.0,
		CurveRadiusM:        500.0,
		RulingGradePermille: 28.0,
		RulingCurveRadiusM:  300.0,
		StartingResistWs:    9.0,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/analyze", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/analyze, got err=%v status=%d", err, resp.StatusCode)
	}

	var out AnalyzeResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("failed to decode analyze response: %v", err)
	}
	if !out.BalancingSpeed.CanClimb || len(out.ForceSpeedCurves) != 41 {
		t.Fatalf("unexpected analyze output: canClimb=%v points=%d", out.BalancingSpeed.CanClimb, len(out.ForceSpeedCurves))
	}
}

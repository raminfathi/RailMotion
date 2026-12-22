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
	"github.com/raminfathi/railmotion/internal/storage"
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

	// Verify weather/Curtius-Kniffler lowers adhesion limit and Q_max on /api/analyze
	lowPayload, _ := json.Marshal(AnalyzeRequest{
		Train:               presets.Trains[2],
		GradePermille:       15.0,
		CurveRadiusM:        500.0,
		IsTunnel:            true,
		RulingGradePermille: 28.0,
		RulingCurveRadiusM:  300.0,
		StartingResistWs:    9.0,
		Environment: domain.EnvironmentConfig{
			RailCondition:      domain.RailLowAdhesion,
			UseCurtiusKniffler: true,
			HeadwindKmh:        30.0,
		},
	})
	reqLow := httptest.NewRequest(http.MethodPost, "/api/analyze", bytes.NewReader(lowPayload))
	reqLow.Header.Set("Content-Type", "application/json")
	respLow, err := app.Test(reqLow, -1)
	if err != nil || respLow.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on low-adhesion /api/analyze, got err=%v status=%d", err, respLow.StatusCode)
	}
	var outLow AnalyzeResponse
	if err := json.NewDecoder(respLow.Body).Decode(&outLow); err != nil {
		t.Fatalf("failed to decode low-adhesion analyze response: %v", err)
	}
	if outLow.RulingGrade.MaxStartableMassTon >= out.RulingGrade.MaxStartableMassTon {
		t.Fatalf("expected low adhesion to reduce Q_max: dry=%.1ft, low=%.1ft",
			out.RulingGrade.MaxStartableMassTon, outLow.RulingGrade.MaxStartableMassTon)
	}
	if outLow.ForceSpeedCurves[0].AdhesionLimitKgf <= 0 {
		t.Fatalf("expected positive adhesion_limit_kgf in force-speed curves")
	}
}

func TestHeadwayEndpoint(t *testing.T) {
	app := setupTestApp()
	presets := domain.DefaultPresets()

	payload, _ := json.Marshal(HeadwayRequest{
		Train:  presets.Trains[3], // High-Speed EMU
		Route:  presets.Routes[2], // Urban Metro 5 stops
		Config: control.DefaultHeadwayConfig(),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/headway", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/headway, got err=%v status=%d", err, resp.StatusCode)
	}

	var out control.HeadwayAnalysisResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("failed to decode headway response: %v", err)
	}
	if len(out.Systems) != 4 || out.Systems[3].PracticalCapacityTPH <= 0 {
		t.Fatalf("unexpected headway output: systems=%d", len(out.Systems))
	}
}

func TestBenchmarkEndpoint(t *testing.T) {
	app := setupTestApp()
	presets := domain.DefaultPresets()

	payload, _ := json.Marshal(BenchmarkRequest{
		TrainA:              presets.Trains[0], // ER24PC + 10 coaches
		TrainB:              presets.Trains[1], // AD43C + 14 coaches
		Route:               presets.Routes[1], // Alborz Mountain Line
		MaxTimeIncreasePct:  6.0,
		RulingGradePermille: 28.0,
		RulingCurveRadiusM:  300.0,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/benchmark", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/benchmark, got err=%v status=%d", err, resp.StatusCode)
	}

	var out BenchmarkResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("failed to decode benchmark response: %v", err)
	}
	if out.ResultA.TotalMassTon <= 0 || out.ResultB.TotalMassTon <= 0 {
		t.Fatalf("expected positive masses in benchmark response")
	}
	if len(out.ResultA.Optimization.Eco.Points) == 0 || len(out.ResultB.Optimization.Eco.Points) == 0 {
		t.Fatalf("expected eco telemetry points for both benchmark consists")
	}
}

func TestScenariosCRUDEndpoints(t *testing.T) {
	app := setupTestApp()
	presets := domain.DefaultPresets()

	// 1. Save a scenario
	payload, _ := json.Marshal(storage.ScenarioRecord{
		Name:         "Alborz Benchmark Run",
		Train:        presets.Trains[0],
		Route:        presets.Routes[1],
		Environment:  domain.EnvironmentConfig{RailCondition: domain.RailWet, UseCurtiusKniffler: true},
		TimeSlackPct: 6.0,
		Summary:      domain.SimulationSummary{TotalTimeS: 2100, TotalFuelLiters: 295.4},
	})
	reqSave := httptest.NewRequest(http.MethodPost, "/api/scenarios", bytes.NewReader(payload))
	reqSave.Header.Set("Content-Type", "application/json")
	respSave, err := app.Test(reqSave, -1)
	if err != nil || respSave.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on POST /api/scenarios, got err=%v status=%d", err, respSave.StatusCode)
	}
	var saved storage.ScenarioRecord
	if err := json.NewDecoder(respSave.Body).Decode(&saved); err != nil || saved.ID == "" {
		t.Fatalf("failed to decode saved scenario: err=%v id=%q", err, saved.ID)
	}

	// 2. List scenarios
	reqList := httptest.NewRequest(http.MethodGet, "/api/scenarios", nil)
	respList, err := app.Test(reqList, -1)
	if err != nil || respList.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/scenarios, got err=%v status=%d", err, respList.StatusCode)
	}
	var items []storage.ScenarioRecord
	_ = json.NewDecoder(respList.Body).Decode(&items)
	if len(items) != 1 || items[0].Name != "Alborz Benchmark Run" {
		t.Fatalf("expected 1 saved scenario, got %+v", items)
	}

	// 3. Delete scenario
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/scenarios/"+saved.ID, nil)
	respDel, err := app.Test(reqDel, -1)
	if err != nil || respDel.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on DELETE /api/scenarios, got err=%v status=%d", err, respDel.StatusCode)
	}
}

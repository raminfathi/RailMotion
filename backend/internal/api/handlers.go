package api

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/raminfathi/railmotion/internal/control"
	"github.com/raminfathi/railmotion/internal/domain"
	"github.com/raminfathi/railmotion/internal/physics"
)

// SimulateRequest triggers TPC physics + ETCS/ATP curve generation.
type SimulateRequest struct {
	Train     domain.TrainConsist     `json:"train"`
	Route     domain.TrackRoute       `json:"route"`
	Config    domain.SimulationConfig `json:"config"`
	ATPConfig *control.ATPConfig      `json:"atp_config,omitempty"`
}

// SimulateResponse combines TPC telemetry with ETCS supervision curves.
type SimulateResponse struct {
	Simulation domain.SimulationResult `json:"simulation"`
	ATPCurves  []control.ATPCurvePoint `json:"atp_curves"`
}

// EcoOptimizeRequest runs Flat-Out vs ATO Eco-Driving optimization.
type EcoOptimizeRequest struct {
	Train     domain.TrainConsist        `json:"train"`
	Route     domain.TrackRoute          `json:"route"`
	Optimizer control.EcoOptimizerConfig `json:"optimizer"`
	ATPConfig *control.ATPConfig         `json:"atp_config,omitempty"`
}

// EcoOptimizeResponse includes optimization results plus ATP curves for visualization.
type EcoOptimizeResponse struct {
	Optimization control.EcoOptimizationResult `json:"optimization"`
	ATPCurves    []control.ATPCurvePoint       `json:"atp_curves"`
}

// AnalyzeRequest computes balancing speed, TE vs Resistance curve, and ruling grade load.
type AnalyzeRequest struct {
	Train               domain.TrainConsist      `json:"train"`
	GradePermille       float64                  `json:"grade_permille"`
	CurveRadiusM        float64                  `json:"curve_radius_m"`
	IsTunnel            bool                     `json:"is_tunnel,omitempty"`
	RulingGradePermille float64                  `json:"ruling_grade_permille"`
	RulingCurveRadiusM  float64                  `json:"ruling_curve_radius_m"`
	StartingResistWs    float64                  `json:"starting_resist_ws"`
	Environment         domain.EnvironmentConfig `json:"environment,omitempty"`
}

// ForceSpeedPoint represents one point on the classic T_E(v) vs R_r(v) diagram.
type ForceSpeedPoint struct {
	SpeedKmh          float64 `json:"speed_kmh"`
	TractiveEffortKgf float64 `json:"tractive_effort_kgf"`
	AdhesionLimitKgf  float64 `json:"adhesion_limit_kgf,omitempty"`
	ResistanceKgf     float64 `json:"resistance_kgf"`
	LevelResistKgf    float64 `json:"level_resist_kgf"`
}

// AnalyzeResponse bundles static railway performance diagnostics.
type AnalyzeResponse struct {
	BalancingSpeed   domain.BalancingSpeedResult `json:"balancing_speed"`
	RulingGrade      domain.RulingGradeResult    `json:"ruling_grade"`
	ForceSpeedCurves []ForceSpeedPoint           `json:"force_speed_curves"`
}

// HeadwayRequest computes UIC 406 Blocking Time Theory headway & capacity across signalling systems.
type HeadwayRequest struct {
	Train  domain.TrainConsist   `json:"train"`
	Route  domain.TrackRoute     `json:"route"`
	Config control.HeadwayConfig `json:"config"`
}

// RegisterRoutes attaches all RailMotion REST endpoints to the Fiber app.
func RegisterRoutes(app *fiber.App) {
	api := app.Group("/api")

	api.Get("/health", handleHealth)
	api.Get("/presets", handlePresets)
	api.Post("/simulate", handleSimulate)
	api.Post("/eco-optimize", handleEcoOptimize)
	api.Post("/analyze", handleAnalyze)
	api.Post("/headway", handleHeadway)
	api.Post("/export/csv", handleExportCSV)
}

func handleHealth(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status":  "ok",
		"service": "railmotion-engine",
	})
}

func handlePresets(c *fiber.Ctx) error {
	return c.JSON(domain.DefaultPresets())
}

func handleSimulate(c *fiber.Ctx) error {
	var req SimulateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request payload"})
	}
	if err := validateTrainAndRoute(req.Train, req.Route); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	atpCfg := control.DefaultATPConfig()
	if req.ATPConfig != nil {
		atpCfg = *req.ATPConfig
	}
	if atpCfg.Environment == (domain.EnvironmentConfig{}) {
		atpCfg.Environment = req.Config.Environment
	}

	sim := physics.SimulateTPC(req.Train, req.Route, req.Config)
	curves := control.ComputeATPCurves(req.Train, req.Route, atpCfg)

	return c.JSON(SimulateResponse{
		Simulation: sim,
		ATPCurves:  curves,
	})
}

func handleEcoOptimize(c *fiber.Ctx) error {
	var req EcoOptimizeRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request payload"})
	}
	if err := validateTrainAndRoute(req.Train, req.Route); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	atpCfg := control.DefaultATPConfig()
	if req.ATPConfig != nil {
		atpCfg = *req.ATPConfig
	}
	if atpCfg.Environment == (domain.EnvironmentConfig{}) {
		atpCfg.Environment = req.Optimizer.Environment
	}

	opt := control.OptimizeEcoDriving(req.Train, req.Route, req.Optimizer)
	curves := control.ComputeATPCurves(req.Train, req.Route, atpCfg)

	return c.JSON(EcoOptimizeResponse{
		Optimization: opt,
		ATPCurves:    curves,
	})
}

func handleAnalyze(c *fiber.Ctx) error {
	var req AnalyzeRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request payload"})
	}
	if req.Train.NumLocomotives <= 0 || req.Train.Locomotive.MassTon <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "train must contain at least one valid locomotive"})
	}

	bal := physics.SolveBalancingSpeedAdvanced(req.Train, req.GradePermille, req.CurveRadiusM, req.IsTunnel, req.Environment)
	ruling := physics.ComputeRulingGradeLoadAdvanced(
		req.Train,
		req.RulingGradePermille,
		req.RulingCurveRadiusM,
		req.StartingResistWs,
		req.Environment,
	)

	tFactor := 1.0
	if req.IsTunnel {
		tFactor = physics.DefaultTunnelAeroFactor
	}
	trackAtGrade := physics.EffectiveTrackState{
		GradePermille:         req.GradePermille,
		CurveResistKgfTon:     physics.CurveSpecificResistance(req.CurveRadiusM),
		EffectiveCurveRadiusM: req.CurveRadiusM,
		TunnelAeroFactor:      tFactor,
		InTunnel:              req.IsTunnel,
	}
	levelTrack := physics.EffectiveTrackState{TunnelAeroFactor: 1.0}

	maxV := req.Train.Locomotive.MaxSpeedKmh
	if maxV <= 0 {
		maxV = 160.0
	}
	steps := 40
	curves := make([]ForceSpeedPoint, 0, steps+1)
	for i := 0; i <= steps; i++ {
		vKmh := (maxV * float64(i)) / float64(steps)
		vMs := physics.KmhToMs(vKmh)
		te, adhLim, _ := physics.TractiveEffortAdvancedKgf(req.Train, vMs, 1.0, req.Environment)
		curves = append(curves, ForceSpeedPoint{
			SpeedKmh:          vKmh,
			TractiveEffortKgf: te,
			AdhesionLimitKgf:  adhLim,
			ResistanceKgf:     physics.TotalResistanceAdvancedKgf(req.Train, vMs, trackAtGrade, req.Environment),
			LevelResistKgf:    physics.TotalResistanceAdvancedKgf(req.Train, vMs, levelTrack, req.Environment),
		})
	}

	return c.JSON(AnalyzeResponse{
		BalancingSpeed:   bal,
		RulingGrade:      ruling,
		ForceSpeedCurves: curves,
	})
}

func handleHeadway(c *fiber.Ctx) error {
	var req HeadwayRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request payload"})
	}
	if err := validateTrainAndRoute(req.Train, req.Route); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	res := control.ComputeHeadwayCapacity(req.Train, req.Route, req.Config)
	return c.JSON(res)
}

func handleExportCSV(c *fiber.Ctx) error {
	var req SimulateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request payload"})
	}
	if err := validateTrainAndRoute(req.Train, req.Route); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	sim := physics.SimulateTPC(req.Train, req.Route, req.Config)

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"Time_s", "Position_m", "Speed_kmh", "SpeedLimit_kmh", "Accel_ms2",
		"Grade_permille", "CurveRadius_m", "InTunnel", "Regime", "TractiveEffort_kgf",
		"AdhesionLimit_kgf", "WheelSlip", "Resistance_kgf", "BrakingForce_kgf",
		"DynamicBrake_kgf", "PneumaticBrake_kgf", "BrakeTemp_C", "CumBrakeHeat_MJ",
		"PowerWheel_kW", "FuelRate_LPH", "CumFuel_L", "CumNetEnergy_kWh", "CumRegen_kWh",
	})

	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }
	for _, pt := range sim.Points {
		_ = w.Write([]string{
			f(pt.TimeS), f(pt.PositionM), f(pt.SpeedKmh), f(pt.SpeedLimitKmh), f(pt.AccelMS2),
			f(pt.GradePermille), f(pt.CurveRadiusM), strconv.FormatBool(pt.InTunnel), string(pt.Regime),
			f(pt.TractiveEffortKgf), f(pt.AdhesionLimitKgf), strconv.FormatBool(pt.WheelSlipActive),
			f(pt.ResistanceKgf), f(pt.BrakingForceKgf), f(pt.DynamicBrakeKgf), f(pt.PneumaticBrakeKgf),
			f(pt.BrakeTempC), f(pt.CumBrakeHeatMJ), f(pt.PowerWheelKW),
			f(pt.FuelRateLPH), f(pt.CumFuelLiters), f(pt.CumEnergyKWh), f(pt.CumRegenKWh),
		})
	}
	w.Flush()

	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="railmotion_tpc_report.csv"`)
	return c.Send(buf.Bytes())
}

func validateTrainAndRoute(train domain.TrainConsist, route domain.TrackRoute) error {
	if train.NumLocomotives <= 0 || train.Locomotive.MassTon <= 0 {
		return fmt.Errorf("invalid train consist: at least one locomotive with positive mass is required")
	}
	if len(route.Segments) == 0 || route.TotalLengthM() <= 0 {
		return fmt.Errorf("invalid route: at least one positive-length track segment is required")
	}
	return nil
}

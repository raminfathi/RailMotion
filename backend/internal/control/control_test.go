package control

import (
	"testing"

	"github.com/raminfathi/railmotion/internal/domain"
	"github.com/raminfathi/railmotion/internal/physics"
)

func makeControlTestTrain() domain.TrainConsist {
	return domain.TrainConsist{
		Name: "ER24PC + 12 Coaches",
		Locomotive: domain.LocomotiveSpec{
			ID:                 "er24pc",
			Name:               "Siemens ER24PC (IranRunner)",
			Propulsion:         domain.PropulsionDieselElectric,
			MassTon:            86.0,
			Axles:              4,
			PoweredAxles:       4,
			EnginePowerHP:      3200.0,
			TransmissionEff:    0.84,
			MaxStartingTEKgf:   30600.0,
			ContinuousTEKgf:    24000.0,
			MaxSpeedKmh:        160.0,
			AdhesionCoeffStart: 0.35,
			Davis:              physics.DefaultDavisCoeffs(domain.CategoryLocomotive),
			DieselProfile: &domain.DieselFuelProfile{
				BSFCOptimalGPerKWh: 205.0,
				BSFCIdleLowGPerKWh: 250.0,
				IdleFuelLPH:        16.0,
				AuxPowerKW:         50.0,
				FuelDensityKgPerL:  0.84,
				CO2KgPerLiter:      2.68,
			},
		},
		NumLocomotives: 1,
		Wagon: domain.WagonSpec{
			ID:       "pass_coach",
			Name:     "Passenger Coach",
			Category: domain.CategoryPassengerWagon,
			MassTon:  48.0,
			Axles:    4,
			Davis:    physics.DefaultDavisCoeffs(domain.CategoryPassengerWagon),
		},
		NumWagons:          12,
		RotatingMassGamma:  0.07,
		ServiceBrakeBeta:   0.09,
		EmergencyBrakeBeta: 0.13,
	}
}

func makeControlTestRoute() domain.TrackRoute {
	return domain.TrackRoute{
		ID:   "corridor-40km",
		Name: "Test Corridor 40km",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 25000, GradePermille: 0, CurveRadiusM: 0, SpeedLimitKmh: 140},
			{StartM: 25000, EndM: 40000, GradePermille: -6, CurveRadiusM: 1200, SpeedLimitKmh: 100},
		},
		Stations: []domain.StationStop{
			{Name: "Midtown", PositionM: 20000, DwellTimeS: 60},
		},
	}
}

func TestATPCurvesOrderAndTargets(t *testing.T) {
	train := makeControlTestTrain()
	route := makeControlTestRoute()

	curves := ComputeATPCurves(train, route, DefaultATPConfig())
	if len(curves) == 0 {
		t.Fatal("expected non-empty ATP curves")
	}

	for i, pt := range curves {
		if pt.PermittedKmh > pt.WarningKmh+1e-6 ||
			pt.WarningKmh > pt.SBIKmh+1e-6 ||
			pt.SBIKmh > pt.EBIKmh+1e-6 {
			t.Fatalf("invalid ATP curve ordering at idx %d (s=%.1fm): Perm=%.2f Warn=%.2f SBI=%.2f EBI=%.2f",
				i, pt.PositionM, pt.PermittedKmh, pt.WarningKmh, pt.SBIKmh, pt.EBIKmh)
		}
	}

	// Verify target speed converges to 0 at intermediate station (20,000 m) and end of route
	midPt := SampleATPCurve(curves, 20000.0)
	if midPt.PermittedKmh > 0.5 || midPt.EBIKmh > 0.5 {
		t.Fatalf("expected ATP ceiling ~0 at station stop, got Perm=%.2f EBI=%.2f", midPt.PermittedKmh, midPt.EBIKmh)
	}

	endPt := curves[len(curves)-1]
	if endPt.EBIKmh != 0 || endPt.PermittedKmh != 0 {
		t.Fatalf("expected zero speed at End-of-Authority, got %+v", endPt)
	}
}

func TestATOEcoOptimizerSavesFuelWithinTimeSlack(t *testing.T) {
	train := makeControlTestTrain()
	route := makeControlTestRoute()

	res := OptimizeEcoDriving(train, route, EcoOptimizerConfig{
		MaxTimeIncreasePct: 6.0,
		TimeStepS:          0.5,
		TripsPerYear:       730,
	})

	if res.FuelSavedLiters <= 0 || res.FuelSavedPct < 5.0 {
		t.Fatalf("expected meaningful eco fuel savings, got %.2f L (%.2f%%)", res.FuelSavedLiters, res.FuelSavedPct)
	}
	if res.TimeAddedPct > 6.2 {
		t.Fatalf("eco optimizer exceeded max time slack: added %.2f%%", res.TimeAddedPct)
	}
	if len(res.OptimalCoastZones) == 0 {
		t.Fatal("expected at least one optimal coast zone")
	}
}

func TestLiveCabATPIntervention(t *testing.T) {
	train := makeControlTestTrain()
	route := domain.TrackRoute{
		ID:   "short-speed-drop",
		Name: "Speed Drop Zone",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 4000, GradePermille: 0, SpeedLimitKmh: 120},
			{StartM: 4000, EndM: 8000, GradePermille: 0, SpeedLimitKmh: 60},
		},
	}

	session := NewCabSession(train, route, nil)
	// Driver holds 100% throttle continuously, ignoring the upcoming 60 km/h drop at 4000 m
	session.SetInput(DriverInput{Mode: CabModeManual, ThrottleNotch: 1.0})

	sawIntervention := false
	for step := 0; step < 800; step++ {
		frame := session.Step(0.5)
		if frame.ATPIntervention {
			sawIntervention = true
			if frame.ActiveThrottle != 0 || frame.ActiveBrake < 0.99 {
				t.Fatalf("expected ATP intervention to cut throttle and apply full brake, got throttle=%.2f brake=%.2f",
					frame.ActiveThrottle, frame.ActiveBrake)
			}
			break
		}
	}

	if !sawIntervention {
		t.Fatal("expected ATP intervention when driver ignored speed limit drop")
	}
}

func TestATPCurvesStretchInLowAdhesion(t *testing.T) {
	train := makeControlTestTrain()
	route := domain.TrackRoute{
		ID:   "stop-test",
		Name: "Braking Distance Weather Test",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 6000, GradePermille: 0, SpeedLimitKmh: 140},
		},
	}

	dryCfg := DefaultATPConfig()
	dryCfg.Environment = domain.EnvironmentConfig{RailCondition: domain.RailDry, UseCurtiusKniffler: true}
	lowCfg := DefaultATPConfig()
	lowCfg.Environment = domain.EnvironmentConfig{RailCondition: domain.RailLowAdhesion, UseCurtiusKniffler: true}

	dryCurves := ComputeATPCurves(train, route, dryCfg)
	lowCurves := ComputeATPCurves(train, route, lowCfg)

	// 1200m before End-of-Authority, low-adhesion must enforce a significantly lower Permitted & EBI ceiling
	pDry := SampleATPCurve(dryCurves, 4800.0)
	pLow := SampleATPCurve(lowCurves, 4800.0)
	if pLow.PermittedKmh >= pDry.PermittedKmh-10.0 || pLow.EBIKmh >= pDry.EBIKmh-10.0 {
		t.Fatalf("expected low-adhesion ATP curves to stretch further upstream: dry=(Perm %.1f, EBI %.1f), low=(Perm %.1f, EBI %.1f)",
			pDry.PermittedKmh, pDry.EBIKmh, pLow.PermittedKmh, pLow.EBIKmh)
	}
}

func TestCabSessionStationDepartureNoEBITrap(t *testing.T) {
	train := makeControlTestTrain()
	route := domain.TrackRoute{
		ID:   "two-leg-cab",
		Name: "Two Leg Cab Route",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 6000, GradePermille: 0, SpeedLimitKmh: 100},
		},
		Stations: []domain.StationStop{
			{Name: "Mid Stop", PositionM: 2500, DwellTimeS: 5},
		},
	}

	session := NewCabSession(train, route, nil)
	session.SetInput(DriverInput{Mode: CabModeATO})

	reachedMid := false
	departedMidCleanly := false
	for step := 0; step < 2500; step++ {
		frame := session.Step(0.5)
		if frame.Telemetry.PositionM >= 2495 && frame.Telemetry.Regime == domain.RegimeDwell {
			reachedMid = true
		}
		if reachedMid && frame.Telemetry.PositionM > 2650 && frame.Telemetry.SpeedKmh > 20.0 {
			departedMidCleanly = true
			if frame.ATPStatus == ATPEBIActive {
				t.Fatalf("false EBI triggered while departing intermediate station at s=%.1fm, v=%.1fkm/h",
					frame.Telemetry.PositionM, frame.Telemetry.SpeedKmh)
			}
			break
		}
	}

	if !reachedMid {
		t.Fatal("expected ATO cab session to stop and dwell at intermediate station")
	}
	if !departedMidCleanly {
		t.Fatal("expected ATO cab session to extend MA and depart intermediate station cleanly without EBI lockup")
	}
}

func TestETCSSubset026NonZeroTargetAndShortTSR(t *testing.T) {
	train := makeControlTestTrain()
	train.Locomotive.LengthM = 20.0
	train.Wagon.LengthM = 25.0 // Total train length = 320 m

	route := domain.TrackRoute{
		ID:   "tsr-subset026",
		Name: "TSR & SUBSET-026 Test",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 12000, GradePermille: 0, SpeedLimitKmh: 160},
		},
		TSRs: []domain.TemporarySpeedRestriction{
			{
				ID:            "tsr-1",
				StartM:        6000,
				EndM:          6300, // Short 300 m TSR
				SpeedLimitKmh: 40,
				Reason:        "Bridge Inspection",
				Active:        true,
			},
		},
	}

	cfg := DefaultATPConfig()
	curves := ComputeATPCurves(train, route, cfg)

	// 1. Verify full ETCS SUBSET-026 hierarchy: Indication <= Permitted <= Warning <= SBI <= EBI <= EBD
	for i, pt := range curves {
		if pt.IndicationKmh > pt.PermittedKmh+1e-6 ||
			pt.PermittedKmh > pt.WarningKmh+1e-6 ||
			pt.WarningKmh > pt.SBIKmh+1e-6 ||
			pt.SBIKmh > pt.EBIKmh+1e-6 ||
			pt.EBIKmh > pt.EBDKmh+1e-6 {
			t.Fatalf("SUBSET-026 order violation at idx %d (s=%.1f): I=%.1f P=%.1f W=%.1f SBI=%.1f EBI=%.1f EBD=%.1f",
				i, pt.PositionM, pt.IndicationKmh, pt.PermittedKmh, pt.WarningKmh, pt.SBIKmh, pt.EBIKmh, pt.EBDKmh)
		}
	}

	// 2. Verify short TSR is NOT skipped and enforces 40 km/h inside AND tail-end clearance until 6300+320=6620m
	atTSR := SampleATPCurve(curves, 6100)
	if atTSR.MRSPKmh != 40.0 || atTSR.PermittedKmh > 40.5 {
		t.Fatalf("expected active TSR 40 km/h at 6100m, got MRSP=%.1f Perm=%.1f", atTSR.MRSPKmh, atTSR.PermittedKmh)
	}
	beforeTailClear := SampleATPCurve(curves, 6500)
	if beforeTailClear.MRSPKmh != 40.0 {
		t.Fatalf("expected tail-end TSR enforcement at 6500m (tail at 6180m), got MRSP=%.1f", beforeTailClear.MRSPKmh)
	}
	afterTailClear := SampleATPCurve(curves, 6700)
	if afterTailClear.MRSPKmh < 150.0 {
		t.Fatalf("expected speed release after tail clears TSR at 6700m, got MRSP=%.1f", afterTailClear.MRSPKmh)
	}

	// 3. Verify SUBSET-026 reaction shift BEFORE 6000m: at 5920m (80m upstream of TSR),
	// 40 km/h * 7.5s = 83.3m -> Permitted must ALREADY be down at ~40 km/h (no reaction-time dilution!)
	upstream := SampleATPCurve(curves, 5920)
	if upstream.PermittedKmh > 42.0 {
		t.Fatalf("expected SUBSET-026 Permitted curve to reach ~40 km/h 80m before TSR, got %.1f km/h", upstream.PermittedKmh)
	}
}

func TestUIC406HeadwayFixedBlockVsETCSMovingBlock(t *testing.T) {
	presets := domain.DefaultPresets()
	train := presets.Trains[0] // ER24PC + 10 coaches
	route := presets.Routes[0] // 80 km Flat Express with 1 hub stop

	cfg := DefaultHeadwayConfig()
	res := ComputeHeadwayCapacity(train, route, cfg)
	if res.Stalled || len(res.Systems) != 4 {
		t.Fatalf("expected 4 signalling systems without stall, got len=%d stalled=%v", len(res.Systems), res.Stalled)
	}

	h3 := res.Systems[0].MinHeadwayS
	h4 := res.Systems[1].MinHeadwayS
	hL2 := res.Systems[2].MinHeadwayS
	hL3 := res.Systems[3].MinHeadwayS

	// Physical monotonicity: Moving Block (ETCS L3) < ETCS L2 < 3-Aspect Fixed Block
	if !(hL3 < hL2 && hL2 < h3 && h4 <= h3) {
		t.Fatalf("unexpected headway ordering: 3-Asp=%.1fs, 4-Asp=%.1fs, ETCS-L2=%.1fs, ETCS-L3=%.1fs",
			h3, h4, hL2, hL3)
	}
	if res.Systems[3].PracticalCapacityTPH <= res.Systems[0].PracticalCapacityTPH {
		t.Fatalf("expected ETCS L3 Moving Block practical capacity (%.1f) > 3-Aspect (%.1f)",
			res.Systems[3].PracticalCapacityTPH, res.Systems[0].PracticalCapacityTPH)
	}
	if len(res.Systems[0].BlockingStairway) == 0 || len(res.Systems[3].StringlineTrains) != 4 {
		t.Fatalf("expected blocking stairway and 4 stringline trains")
	}

	// Verify injecting a severe 30 km/h TSR increases headway / reduces capacity
	routeWithTSR := route
	routeWithTSR.TSRs = []domain.TemporarySpeedRestriction{
		{ID: "tsr-cap", StartM: 12000, EndM: 18000, SpeedLimitKmh: 30, Reason: "Rail Renewal", Active: true},
	}
	resTSR := ComputeHeadwayCapacity(train, routeWithTSR, cfg)
	if resTSR.Systems[0].MinHeadwayS <= h3 {
		t.Fatalf("expected 30 km/h 6km TSR to increase 3-Aspect headway: base=%.1fs, withTSR=%.1fs",
			h3, resTSR.Systems[0].MinHeadwayS)
	}
}

func TestPontryaginMultiLegATOAndParetoKneePoint(t *testing.T) {
	presets := domain.DefaultPresets()
	emu := presets.Trains[3]    // High-Speed EMU
	metro := presets.Routes[2]  // 5-stop Urban Metro corridor (multi-leg!)

	res := OptimizeEcoDriving(emu, metro, EcoOptimizerConfig{
		MaxTimeIncreasePct: 8.0,
		TimeStepS:          0.5,
		TripsPerYear:       730,
	})

	if res.EnergySavedPct < 8.0 {
		t.Fatalf("expected strong multi-leg Pontryagin energy savings on 5-stop metro, got %.2f%%", res.EnergySavedPct)
	}
	if res.TimeAddedPct > 8.5 {
		t.Fatalf("exceeded allowed time slack: added %.2f%%", res.TimeAddedPct)
	}
	// Multi-leg DP must allocate strategies across multiple legs (not starve legs 2..5!)
	totalStrategies := len(res.OptimalCoastZones) + len(res.OptimalCruiseCaps)
	if totalStrategies < 3 {
		t.Fatalf("expected multi-leg strategy allocation across stops, got %d coast zones + %d cruise caps",
			len(res.OptimalCoastZones), len(res.OptimalCruiseCaps))
	}

	// Verify Pareto Frontier structure & Knee Point detection
	if len(res.ParetoFrontier) < 8 {
		t.Fatalf("expected rich Pareto frontier, got %d points", len(res.ParetoFrontier))
	}
	if res.KneePointIndex <= 0 || res.KneePointIndex >= len(res.ParetoFrontier)-1 {
		t.Fatalf("expected interior knee point index, got %d (len=%d)", res.KneePointIndex, len(res.ParetoFrontier))
	}
	if !res.ParetoFrontier[res.KneePointIndex].IsKneePoint {
		t.Fatalf("expected ParetoFrontier[KneePointIndex].IsKneePoint to be true")
	}
	// Energy savings along Pareto frontier should be monotonically non-decreasing
	for i := 1; i < len(res.ParetoFrontier); i++ {
		if res.ParetoFrontier[i].EnergySavedPct+0.1 < res.ParetoFrontier[i-1].EnergySavedPct {
			t.Fatalf("non-monotonic Pareto savings at idx %d: %.2f%% < %.2f%%",
				i, res.ParetoFrontier[i].EnergySavedPct, res.ParetoFrontier[i-1].EnergySavedPct)
		}
	}
}

func TestCrestCoastingOnHillyRoute(t *testing.T) {
	train := makeControlTestTrain()
	hilly := domain.TrackRoute{
		ID:   "hilly-crest",
		Name: "Hilly Crest Corridor",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 12000, GradePermille: 8.0, CurveRadiusM: 1200, SpeedLimitKmh: 120},
			{StartM: 12000, EndM: 24000, GradePermille: -12.0, CurveRadiusM: 1200, SpeedLimitKmh: 120},
		},
	}

	res := OptimizeEcoDriving(train, hilly, EcoOptimizerConfig{
		MaxTimeIncreasePct: 8.0,
		TimeStepS:          0.5,
	})
	if res.FuelSavedPct < 10.0 {
		t.Fatalf("expected substantial Pontryagin + crest savings on hilly route, got %.2f%%", res.FuelSavedPct)
	}
}

func TestCabSessionPlanningAreaLookahead(t *testing.T) {
	train := makeControlTestTrain()
	route := domain.TrackRoute{
		ID:   "planning-test",
		Name: "Planning Area Corridor",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 2500, GradePermille: 10.0, SpeedLimitKmh: 140},
			{StartM: 2500, EndM: 6000, GradePermille: -12.0, SpeedLimitKmh: 80, IsTunnel: true},
		},
		Stations: []domain.StationStop{
			{Name: "Hilltop", PositionM: 5000, DwellTimeS: 45},
		},
		TSRs: []domain.TemporarySpeedRestriction{
			{ID: "tsr-pa", StartM: 1500, EndM: 2000, SpeedLimitKmh: 50, Reason: "Tamping", Active: true},
		},
	}

	session := NewCabSession(train, route, []domain.CoastZone{{StartM: 3800, EndM: 4800, Reason: "approach"}})
	session.SetPlanningRangeM(6000)
	frame := session.Step(0.25)

	pa := frame.PlanningArea
	if len(pa.Gradients) < 2 {
		t.Fatalf("expected at least 2 gradient bands in Planning Area, got %d", len(pa.Gradients))
	}
	if pa.TargetSpeedKmh != 50.0 || pa.TargetDistM > 1600 {
		t.Fatalf("expected nearest restrictive target to be 50 km/h TSR at ~1500m, got %.1f km/h @ %.0fm",
			pa.TargetSpeedKmh, pa.TargetDistM)
	}
	hasCoast := false
	hasStation := false
	for _, ev := range pa.Events {
		if ev.Type == "coast_start" {
			hasCoast = true
		}
		if ev.Type == "station" {
			hasStation = true
		}
	}
	if !hasCoast || !hasStation {
		t.Fatalf("expected coast_start and station events in Planning Area, got %+v", pa.Events)
	}
}

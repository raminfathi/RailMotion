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

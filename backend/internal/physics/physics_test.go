package physics

import (
	"math"
	"testing"

	"github.com/raminfathi/railmotion/internal/domain"
)

// makeSamplePassengerTrain builds a standard test consist (Alstom AD43C + 20 passenger coaches).
func makeSamplePassengerTrain() domain.TrainConsist {
	return domain.TrainConsist{
		Name: "AD43C + 20 Passenger Cars",
		Locomotive: domain.LocomotiveSpec{
			ID:                 "ad43c",
			Name:               "Alstom AD43C",
			Propulsion:         domain.PropulsionDieselElectric,
			MassTon:            120.0,
			Axles:              6,
			PoweredAxles:       6,
			EnginePowerHP:      4300.0,
			TransmissionEff:    0.83,
			MaxStartingTEKgf:   40000.0,
			ContinuousTEKgf:    31000.0,
			MaxSpeedKmh:        150.0,
			AdhesionCoeffStart: 0.33,
			Davis:              DefaultDavisCoeffs(domain.CategoryLocomotive),
			DieselProfile: &domain.DieselFuelProfile{
				BSFCOptimalGPerKWh: 208.0,
				BSFCIdleLowGPerKWh: 255.0,
				IdleFuelLPH:        18.0,
				AuxPowerKW:         60.0,
				FuelDensityKgPerL:  0.84,
				CO2KgPerLiter:      2.68,
			},
		},
		NumLocomotives: 1,
		Wagon: domain.WagonSpec{
			ID:       "pass_coach",
			Name:     "Passenger Coach",
			Category: domain.CategoryPassengerWagon,
			MassTon:  50.0,
			Axles:    4,
			Davis:    DefaultDavisCoeffs(domain.CategoryPassengerWagon),
		},
		NumWagons:          20,
		RotatingMassGamma:  0.07,
		ServiceBrakeBeta:   0.085,
		EmergencyBrakeBeta: 0.125,
	}
}

func TestDavisResistanceConsistency(t *testing.T) {
	train := makeSamplePassengerTrain() // Total mass m = 120 + 1000 = 1120 ton
	vKmh := 100.0
	vMs := KmhToMs(vKmh)

	// Direct calculation from the per-vehicle Davis equation
	rwLoco := VehicleDavisSpecific(train.Locomotive.Davis, 120.0, 6, vKmh)
	rwWagon := VehicleDavisSpecific(train.Wagon.Davis, 50.0, 4, vKmh)
	expectedKgf := 120.0*rwLoco + 1000.0*rwWagon

	// Calculation via lumped q0, q1, q2 coefficients in m/s
	gotKgf := TotalResistanceKgf(train, vMs, 0, 0)

	if math.Abs(expectedKgf-gotKgf) > 1e-6 {
		t.Fatalf("mismatch in Davis resistance: expected %.6f kgf, got %.6f kgf", expectedKgf, gotKgf)
	}
}

func TestBalancingSpeedMatchesCubicEquation(t *testing.T) {
	train := makeSamplePassengerTrain()
	grade := 12.0 // 12 permille uphill grade

	res := SolveBalancingSpeed(train, grade, 600.0)
	if !res.CanClimb || res.BalancingSpeedKmh <= 0 {
		t.Fatalf("expected train to climb grade 12 permille, got %+v", res)
	}

	// Verify equilibrium condition: T_E(V_bal) == R_r(V_bal)
	vBalMs := KmhToMs(res.BalancingSpeedKmh)
	te := TractiveEffortKgf(train, vBalMs, 1.0)
	rr := TotalResistanceKgf(train, vBalMs, grade, 600.0)

	if math.Abs(te-rr) > 1e-3 {
		t.Fatalf("at V_bal=%.4f km/h, TE (%.4f) != R_r (%.4f)", res.BalancingSpeedKmh, te, rr)
	}
}

func TestRulingGradeMaxStartableMass(t *testing.T) {
	train := makeSamplePassengerTrain()
	// 28 permille ruling grade (mountain corridor) with 300 m curve radius
	res := ComputeRulingGradeLoad(train, 28.0, 300.0, 9.0)

	// Verify adhesion force: Psi_K * P * 1000 = 0.33 * 120,000 = 39,600 kgf
	if math.Abs(res.AdhesionForceKgf-39600.0) > 1e-3 {
		t.Fatalf("unexpected adhesion force: %.2f", res.AdhesionForceKgf)
	}
	if res.MaxStartableMassTon <= 0 {
		t.Fatalf("expected positive Q_max, got %.2f", res.MaxStartableMassTon)
	}
	// On a 28 permille grade, 1000 t of wagons cannot start from standstill with a single 120 t locomotive
	if res.PassesStartTest {
		t.Fatalf("1000t wagons should not pass single-loco start test on 28 permille grade (Q_max=%.1f t)", res.MaxStartableMassTon)
	}
}

func TestBrakingDistanceMatchesAnalyticalSlideFormula(t *testing.T) {
	// Compare RK4 braking integration on level tangent track against analytical S = v^2 / (2c)
	train := makeSamplePassengerTrain()
	v0Kmh := 108.0 // 30 m/s
	v0Ms := KmhToMs(v0Kmh)

	c := ComputeResistanceCoeffsMS(train, 0, 0)
	me := train.EffectiveMassKg()
	mKg := train.TotalMassTon() * 1000.0
	beta := train.ServiceBrakeBeta

	dt := 0.05
	st := rk4State{s: 0, v: v0Ms}
	elapsedS := 0.0
	for st.v > 0.01 && elapsedS < 300.0 {
		next, _ := rk4Step(st, dt, func(pos, vel float64) float64 {
			rr := c.Q0 + c.Q1*vel + c.Q2*vel*vel
			return -(GravityMS2 * (mKg*beta + rr)) / me
		})
		st = next
		elapsedS += dt
	}

	// Constant-deceleration analytical approximation using q0 only: S = v^2 / (2 * c_approx)
	cSlide := (GravityMS2 / me) * (mKg*beta + c.Q0)
	sSlideApprox := (v0Ms * v0Ms) / (2.0 * cSlide)

	// Exact RK4 distance should be slightly shorter than the constant-decel approx due to q1*v and q2*v^2 drag
	diffPct := math.Abs(st.s-sSlideApprox) / st.s * 100.0
	if st.s >= sSlideApprox || diffPct > 5.0 {
		t.Fatalf("RK4 braking distance (%.2fm) vs analytical approx (%.2fm) out of expected range (diff=%.2f%%)",
			st.s, sSlideApprox, diffPct)
	}
}

// TestExactAnalyticalBrakingIntegralVsRK4 validates our RK4 solver against the exact closed-form
// analytical integrals for braking time and distance with full quadratic Davis resistance:
//
//	dv/dt = -alpha * (q0' + q1*v + q2*v^2),  Delta = 4*q2*q0' - q1^2 > 0
//	t_exact = (2 / (alpha*sqrt(Delta))) * [atan((2*q2*v0 + q1)/sqrt(Delta)) - atan(q1/sqrt(Delta))]
//	S_exact = (1 / (2*alpha*q2)) * ln((q2*v0^2 + q1*v0 + q0') / q0') - (q1 / (2*q2)) * t_exact
func TestExactAnalyticalBrakingIntegralVsRK4(t *testing.T) {
	train := makeSamplePassengerTrain()
	v0Ms := KmhToMs(144.0) // 40 m/s

	c := ComputeResistanceCoeffsMS(train, 0, 0)
	me := train.EffectiveMassKg()
	mKg := train.TotalMassTon() * 1000.0
	beta := train.ServiceBrakeBeta

	alpha := GravityMS2 / me
	q0p := mKg*beta + c.Q0
	q1 := c.Q1
	q2 := c.Q2

	delta := 4.0*q2*q0p - q1*q1
	if delta <= 0 {
		t.Fatalf("expected positive discriminant Delta = 4*q2*q0' - q1^2, got %.6f", delta)
	}
	sqrtDelta := math.Sqrt(delta)

	tExact := (2.0 / (alpha * sqrtDelta)) * (math.Atan((2.0*q2*v0Ms+q1)/sqrtDelta) - math.Atan(q1/sqrtDelta))
	sExact := (1.0/(2.0*alpha*q2))*math.Log((q2*v0Ms*v0Ms+q1*v0Ms+q0p)/q0p) - (q1/(2.0*q2))*tExact

	// Numerical RK4 integration with dt = 0.05 s
	dt := 0.05
	st := rk4State{s: 0, v: v0Ms}
	elapsedS := 0.0
	for st.v > 1e-4 && elapsedS < 300.0 {
		// Exact final fractional step interpolation if stopping inside dt
		aNow := -alpha * (q0p + q1*st.v + q2*st.v*st.v)
		stepDt := dt
		if st.v+aNow*dt <= 0 {
			stepDt = math.Min(dt, -st.v/aNow)
		}
		next, _ := rk4Step(st, stepDt, func(pos, vel float64) float64 {
			return -alpha * (q0p + q1*vel + q2*vel*vel)
		})
		st = next
		elapsedS += stepDt
		if stepDt < dt {
			break
		}
	}

	timeErrPct := math.Abs(elapsedS-tExact) / tExact * 100.0
	distErrPct := math.Abs(st.s-sExact) / sExact * 100.0
	if timeErrPct > 0.05 || distErrPct > 0.05 {
		t.Fatalf("RK4 deviated from exact analytical quadratic integral: t_rk4=%.4fs vs t_exact=%.4fs (%.4f%%), s_rk4=%.3fm vs s_exact=%.3fm (%.4f%%)",
			elapsedS, tExact, timeErrPct, st.s, sExact, distErrPct)
	}
}

func TestFlatOutVsEcoCoastingSavesFuel(t *testing.T) {
	train := makeSamplePassengerTrain()
	route := domain.TrackRoute{
		ID:   "flat-30km",
		Name: "Flat Corridor 30km",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 30000, GradePermille: 0, CurveRadiusM: 0, SpeedLimitKmh: 120},
		},
	}

	flatOut := SimulateTPC(train, route, domain.SimulationConfig{TimeStepS: 0.5})
	eco := SimulateTPC(train, route, domain.SimulationConfig{
		TimeStepS:  0.5,
		CoastZones: []domain.CoastZone{{StartM: 18000, EndM: 28000}},
	})

	if eco.Summary.TotalFuelLiters >= flatOut.Summary.TotalFuelLiters {
		t.Fatalf("expected eco coasting to use less fuel: flatOut=%.2f L, eco=%.2f L",
			flatOut.Summary.TotalFuelLiters, eco.Summary.TotalFuelLiters)
	}
	if eco.Summary.CoastingDistancePct < 20.0 {
		t.Fatalf("expected significant coasting percentage, got %.2f%%", eco.Summary.CoastingDistancePct)
	}
}

func TestDistributedTrainLengthGradeAndTailSpeedRelease(t *testing.T) {
	route := domain.TrackRoute{
		ID:   "grad-transition",
		Name: "Grade & Speed Transition",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 2000, GradePermille: 0, CurveRadiusM: 0, SpeedLimitKmh: 65},
			{StartM: 2000, EndM: 5000, GradePermille: 20, CurveRadiusM: 400, SpeedLimitKmh: 120, IsTunnel: true, TunnelFactor: 1.8},
		},
	}

	// 600m train halfway across the 2000m boundary: tail=1700m (in seg0), head=2300m (in seg1)
	eff := EffectiveTrackProfile(route, 2300.0, 600.0)
	if math.Abs(eff.GradePermille-10.0) > 1e-6 {
		t.Fatalf("expected integrated effective grade 10.0 permille, got %.4f", eff.GradePermille)
	}
	expectedCurveW := 0.5 * (700.0 / 400.0)
	if math.Abs(eff.CurveResistKgfTon-expectedCurveW) > 1e-6 {
		t.Fatalf("expected integrated curve resistance %.4f, got %.4f", expectedCurveW, eff.CurveResistKgfTon)
	}
	// Tail is still in 65 km/h segment -> Tail-End Speed Release must keep limit at 65 km/h
	if eff.SpeedLimitKmh != 65.0 {
		t.Fatalf("expected tail-restricted speed limit 65 km/h, got %.1f", eff.SpeedLimitKmh)
	}
	if math.Abs(eff.TunnelFraction-0.5) > 1e-6 || !eff.InTunnel {
		t.Fatalf("expected 50%% tunnel overlap, got frac=%.3f inTunnel=%v", eff.TunnelFraction, eff.InTunnel)
	}

	// Once tail clears 2000m (head=2650m, tail=2050m), speed limit releases to 120 km/h
	effCleared := EffectiveTrackProfile(route, 2650.0, 600.0)
	if effCleared.SpeedLimitKmh != 120.0 {
		t.Fatalf("expected speed limit to release to 120 km/h after tail clears, got %.1f", effCleared.SpeedLimitKmh)
	}
	if math.Abs(effCleared.GradePermille-20.0) > 1e-6 {
		t.Fatalf("expected full 20.0 permille grade after entering segment 1, got %.4f", effCleared.GradePermille)
	}
}

func TestCurtiusKnifflerAndWeatherAdhesionWheelSlip(t *testing.T) {
	// Verify Curtius-Kniffler formula decreases monotonically with speed
	mu0 := CurtiusKnifflerMu(0)
	mu80 := CurtiusKnifflerMu(80)
	if math.Abs(mu0-(7.5/44.0+0.161)) > 1e-9 || mu80 >= mu0 {
		t.Fatalf("unexpected Curtius-Kniffler values: mu(0)=%.5f, mu(80)=%.5f", mu0, mu80)
	}

	presets := domain.DefaultPresets()
	train := presets.Trains[0] // ER24PC + 10 coaches

	dryEnv := domain.EnvironmentConfig{RailCondition: domain.RailDry, UseCurtiusKniffler: true}
	lowEnv := domain.EnvironmentConfig{RailCondition: domain.RailLowAdhesion, UseCurtiusKniffler: true}

	qDry := ComputeRulingGradeLoadAdvanced(train, 18.0, 500.0, 9.0, dryEnv)
	qLow := ComputeRulingGradeLoadAdvanced(train, 18.0, 500.0, 9.0, lowEnv)
	if qLow.MaxStartableMassTon >= qDry.MaxStartableMassTon*0.6 {
		t.Fatalf("expected severe Q_max reduction under low adhesion: dry=%.1ft, low=%.1ft",
			qDry.MaxStartableMassTon, qLow.MaxStartableMassTon)
	}

	// Accelerating under low adhesion should trigger wheel-slip clamping
	route := domain.TrackRoute{
		ID:   "slip-test",
		Name: "Slip Test",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 6000, GradePermille: 8.0, CurveRadiusM: 0, SpeedLimitKmh: 120},
		},
	}
	resLow := SimulateTPC(train, route, domain.SimulationConfig{TimeStepS: 0.5, Environment: lowEnv})
	if resLow.Summary.WheelSlipEvents == 0 {
		t.Fatalf("expected wheel-slip events under low adhesion acceleration, got 0")
	}
}

func TestTunnelAndHeadwindResistance(t *testing.T) {
	train := makeSamplePassengerTrain()
	vMs := KmhToMs(140.0)

	openTrack := EffectiveTrackState{GradePermille: 0, TunnelAeroFactor: 1.0}
	tunnelTrack := EffectiveTrackState{GradePermille: 0, TunnelAeroFactor: 1.85, InTunnel: true}
	calm := domain.EnvironmentConfig{RailCondition: domain.RailDry}
	windy := domain.EnvironmentConfig{RailCondition: domain.RailDry, HeadwindKmh: 40.0}

	rOpenCalm := TotalResistanceAdvancedKgf(train, vMs, openTrack, calm)
	rTunnelCalm := TotalResistanceAdvancedKgf(train, vMs, tunnelTrack, calm)
	rOpenWindy := TotalResistanceAdvancedKgf(train, vMs, openTrack, windy)

	if rTunnelCalm <= rOpenCalm*1.15 {
		t.Fatalf("expected tunnel to significantly raise aero resistance: open=%.1f, tunnel=%.1f", rOpenCalm, rTunnelCalm)
	}
	if rOpenWindy <= rOpenCalm*1.10 {
		t.Fatalf("expected 40 km/h headwind to raise resistance: calm=%.1f, windy=%.1f", rOpenCalm, rOpenWindy)
	}
}

func TestDownhillDynamicBrakeAndThermalLoad(t *testing.T) {
	presets := domain.DefaultPresets()
	freight := presets.Trains[2] // 2x GT26CW + 36 freight wagons
	freight.NumWagons = 20       // Realistic mountain consist (~1840 t)

	descent := domain.TrackRoute{
		ID:   "alborz-descent",
		Name: "Steep Descent -22 permille",
		Segments: []domain.TrackSegment{
			{StartM: 0, EndM: 18000, GradePermille: -22.0, CurveRadiusM: 350, SpeedLimitKmh: 70},
		},
	}

	withDyn := SimulateTPC(freight, descent, domain.SimulationConfig{TimeStepS: 0.5})
	if withDyn.Summary.DynamicBrakeSharePct < 40.0 {
		t.Fatalf("expected dynamic brake to carry significant share on -22 permille descent, got %.1f%%",
			withDyn.Summary.DynamicBrakeSharePct)
	}

	// Disable dynamic brake -> pneumatic brakes must absorb all downhill energy and run much hotter
	noDynTrain := freight
	noDynTrain.Locomotive.MaxDynamicBrakeKgf = 0
	noDynTrain.Locomotive.MaxDynamicBrakeKW = 0
	withoutDyn := SimulateTPC(noDynTrain, descent, domain.SimulationConfig{TimeStepS: 0.5})

	if withoutDyn.Summary.MaxBrakeTempC <= withDyn.Summary.MaxBrakeTempC+80.0 {
		t.Fatalf("expected significantly higher brake temperature without dynamic braking: withDyn=%.1fC, noDyn=%.1fC",
			withDyn.Summary.MaxBrakeTempC, withoutDyn.Summary.MaxBrakeTempC)
	}
	if !withoutDyn.Summary.BrakeThermalWarning {
		t.Fatalf("expected brake thermal warning when descending -22 permille without dynamic braking (maxTemp=%.1fC)",
			withoutDyn.Summary.MaxBrakeTempC)
	}
}

func TestStallDetectionOnSteepGrade(t *testing.T) {
	presets := domain.DefaultPresets()
	heavyFreight := presets.Trains[2] // 2x GT26CW + 36 wagons = 3,120t (overloaded for +28‰ Alborz)
	alborz := presets.Routes[1]

	res := SimulateTPC(heavyFreight, alborz, domain.SimulationConfig{TimeStepS: 0.5})
	if !res.Summary.Stalled {
		t.Fatalf("expected overloaded 3,120t freight consist to stall on +28 permille Alborz line")
	}
	if res.Summary.StallPositionM < 7500 || res.Summary.StallPositionM > 14000 {
		t.Fatalf("unexpected stall position on Alborz climb: %.1f m", res.Summary.StallPositionM)
	}
	if res.Summary.TotalTimeS > 1500 {
		t.Fatalf("stall should abort cleanly instead of looping; got TotalTimeS=%.1f", res.Summary.TotalTimeS)
	}
}

func TestMultiStationStopNoOvershootOrBackwardTeleport(t *testing.T) {
	presets := domain.DefaultPresets()
	emu := presets.Trains[3]
	metro := presets.Routes[2]

	res := SimulateTPC(emu, metro, domain.SimulationConfig{TimeStepS: 0.5})
	if res.Summary.Stalled {
		t.Fatalf("EMU should not stall on urban metro corridor: %s", res.Summary.StallReason)
	}
	for i := 1; i < len(res.Points); i++ {
		if res.Points[i].PositionM < res.Points[i-1].PositionM-1e-6 {
			t.Fatalf("backward position teleport detected at idx %d: %.2fm -> %.2fm",
				i, res.Points[i-1].PositionM, res.Points[i].PositionM)
		}
	}
}

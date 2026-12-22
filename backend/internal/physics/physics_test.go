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

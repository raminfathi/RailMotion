package physics

import (
	"math"

	"github.com/raminfathi/railmotion/internal/domain"
)

// WeatherAdhesionFactor returns the rail adhesion multiplier for dry, wet, and low-adhesion conditions.
func WeatherAdhesionFactor(cond domain.RailCondition) float64 {
	switch cond {
	case domain.RailWet:
		return 0.72
	case domain.RailLowAdhesion:
		return 0.45
	default:
		return 1.0
	}
}

// CurtiusKnifflerMu computes the classic Curtius-Kniffler wheel-rail adhesion coefficient:
//
//	mu(v) = 7.5 / (v + 44) + 0.161   (with v in km/h)
func CurtiusKnifflerMu(vKmh float64) float64 {
	if vKmh < 0 {
		vKmh = 0
	}
	return (7.5 / (vKmh + 44.0)) + 0.161
}

// EffectiveAdhesionCoeff computes speed- and weather-dependent wheel-rail adhesion coefficient mu(v).
// Normalized so that at v=0 on dry rail it matches loco.AdhesionCoeffStart.
func EffectiveAdhesionCoeff(loco domain.LocomotiveSpec, vKmh float64, env domain.EnvironmentConfig) float64 {
	psi0 := loco.AdhesionCoeffStart
	if psi0 <= 0 {
		psi0 = 0.33
	}
	weather := WeatherAdhesionFactor(env.EffectiveRailCondition())
	if !env.UseCurtiusKniffler {
		return psi0 * weather
	}
	ck0 := CurtiusKnifflerMu(0)
	return CurtiusKnifflerMu(vKmh) * (psi0 / ck0) * weather
}

// AdhesionForceLimitKgf computes the maximum tractive force transferable through powered axles (kgf).
func AdhesionForceLimitKgf(train domain.TrainConsist, vKmh float64, env domain.EnvironmentConfig) float64 {
	tCon := MaxAdhesionTEKgf(train)
	if !env.UseCurtiusKniffler && env.EffectiveRailCondition() == domain.RailDry {
		return tCon
	}

	loco := train.Locomotive
	poweredRatio := 1.0
	if loco.Axles > 0 && loco.PoweredAxles > 0 && loco.PoweredAxles <= loco.Axles {
		poweredRatio = float64(loco.PoweredAxles) / float64(loco.Axles)
	}
	adhesiveWeightKg := train.TotalLocoMassTon() * 1000.0 * poweredRatio
	mu := EffectiveAdhesionCoeff(loco, vKmh, env)
	adhForce := mu * adhesiveWeightKg

	if tCon > 0 && adhForce > tCon {
		return tCon
	}
	return math.Max(0, adhForce)
}

// TractiveEffortAdvancedKgf computes actual tractive effort with Curtius-Kniffler & weather
// adhesion limits, returning the applied force, current adhesion ceiling, and whether wheel-slip occurred.
func TractiveEffortAdvancedKgf(
	train domain.TrainConsist,
	vMs, throttle float64,
	env domain.EnvironmentConfig,
) (teKgf float64, adhesionLimitKgf float64, wheelSlip bool) {
	vKmh := MsToKmh(math.Max(0, vMs))
	adhesionLimitKgf = AdhesionForceLimitKgf(train, vKmh, env)
	if throttle <= 0 {
		return 0, adhesionLimitKgf, false
	}
	if throttle > 1 {
		throttle = 1
	}

	tCon := MaxAdhesionTEKgf(train)
	ktMs := ComputeKTMs(train)
	var desiredTE float64
	if vMs <= 0.01 {
		desiredTE = tCon * throttle
	} else {
		tePower := ktMs / vMs
		if tePower > tCon {
			desiredTE = tCon * throttle
		} else {
			desiredTE = tePower * throttle
		}
	}

	if desiredTE > adhesionLimitKgf+1.0 {
		return adhesionLimitKgf, adhesionLimitKgf, true
	}
	return desiredTE, adhesionLimitKgf, false
}

// EffectiveBrakeBeta returns the weather-constrained braking ratio (beta) for service or emergency braking.
// Low-adhesion rail directly limits achievable deceleration and stretches braking & ETCS/ATP curves.
func EffectiveBrakeBeta(train domain.TrainConsist, emergency bool, env domain.EnvironmentConfig) float64 {
	beta := train.ServiceBrakeBeta
	if emergency {
		beta = train.EmergencyBrakeBeta
	}
	if beta <= 0 {
		if emergency {
			beta = 0.12
		} else {
			beta = 0.08
		}
	}

	var maxAdhesionBeta float64
	switch env.EffectiveRailCondition() {
	case domain.RailWet:
		if emergency {
			maxAdhesionBeta = 0.105
		} else {
			maxAdhesionBeta = 0.080
		}
	case domain.RailLowAdhesion:
		if emergency {
			maxAdhesionBeta = 0.065
		} else {
			maxAdhesionBeta = 0.048
		}
	default:
		if emergency {
			maxAdhesionBeta = 0.22
		} else {
			maxAdhesionBeta = 0.16
		}
	}

	if beta > maxAdhesionBeta {
		return maxAdhesionBeta
	}
	return beta
}

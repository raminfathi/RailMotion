package physics

import (
	"math"

	"github.com/raminfathi/railmotion/internal/domain"
)

// ComputeKT محاسبه ثابت کشش K_T = 270 * eta * N_e * N_L (برای سرعت بر حسب km/h)
func ComputeKT(train domain.TrainConsist) float64 {
	loco := train.Locomotive
	return HPTractionFactorKmh * loco.TransmissionEff * loco.EnginePowerHP * float64(train.NumLocomotives)
}

// ComputeKTMs محاسبه ثابت کشش در واحد m/s: K_T_ms = 75 * eta * N_e * N_L
func ComputeKTMs(train domain.TrainConsist) float64 {
	return ComputeKT(train) / KmhPerMs
}

// MaxAdhesionTEKgf حداکثر نیروی کشش چسبندگی کل قطار T_con (بر حسب kgf)
func MaxAdhesionTEKgf(train domain.TrainConsist) float64 {
	return train.Locomotive.MaxStartingTEKgf * float64(train.NumLocomotives)
}

// TransitionSpeedKmh سرعت انتقال از رژیم کشش ثابت به توان ثابت (V_con بر حسب km/h)
func TransitionSpeedKmh(train domain.TrainConsist) float64 {
	tCon := MaxAdhesionTEKgf(train)
	if tCon <= 0 {
		return 0
	}
	return ComputeKT(train) / tCon
}

// TractiveEffortKgf نیروی کشش لحظه‌ای T_E (بر حسب kgf) در سرعت vMs (m/s) و سطح گاز throttle in [0, 1]
func TractiveEffortKgf(train domain.TrainConsist, vMs, throttle float64) float64 {
	if throttle <= 0 {
		return 0
	}
	if throttle > 1 {
		throttle = 1
	}
	tCon := MaxAdhesionTEKgf(train)
	ktMs := ComputeKTMs(train)

	if vMs <= 0.01 {
		return tCon * throttle
	}
	tePower := ktMs / vMs
	if tePower > tCon {
		return tCon * throttle
	}
	return tePower * throttle
}

// SolveBalancingSpeed محاسبه سرعت تعادل V_bal از حل معادله درجه ۳ (اسلاید ۶):
// q2*v^3 + q1*v^2 + q0*v - K_T = 0  (با v بر حسب km/h)
func SolveBalancingSpeed(train domain.TrainConsist, gradePermille, curveRadiusM float64) domain.BalancingSpeedResult {
	coeffs := ComputeResistanceCoeffsKmh(train, gradePermille, curveRadiusM)
	kt := ComputeKT(train)
	tCon := MaxAdhesionTEKgf(train)
	vCon := TransitionSpeedKmh(train)

	res := domain.BalancingSpeedResult{
		TransitionSpeedKmh: vCon,
		KT:                 kt,
		Q0:                 coeffs.Q0,
		Q1Kmh:              coeffs.Q1,
		Q2Kmh:              coeffs.Q2,
	}

	// بررسی حالتی که شیب آنقدر تند است که نیروی چسبندگی هم حریف مقاومت استاتیک نمی‌شود
	if tCon < coeffs.Q0 {
		res.CanClimb = false
		res.BalancingSpeedKmh = 0
		res.RegimeAtBalance = "stalled"
		return res
	}

	// بررسی آیا قطار در رژیم کشش ثابت به تعادل می‌رسد (T_con = q0 + q1*v + q2*v^2)
	resAtVCon := coeffs.Q0 + coeffs.Q1*vCon + coeffs.Q2*vCon*vCon
	if resAtVCon >= tCon {
		// حل معادله درجه ۲: q2*v^2 + q1*v + (q0 - T_con) = 0
		a := coeffs.Q2
		b := coeffs.Q1
		c := coeffs.Q0 - tCon
		disc := b*b - 4*a*c
		vBal := 0.0
		if a > 1e-12 && disc >= 0 {
			vBal = (-b + math.Sqrt(disc)) / (2 * a)
		} else if b > 1e-12 {
			vBal = -c / b
		}
		res.CanClimb = true
		res.BalancingSpeedKmh = math.Max(0, vBal)
		res.RegimeAtBalance = "adhesion_limited"
		return res
	}

	// حل ریشه مثبت حقیقی معادله درجه ۳: f(v) = a*v^3 + b*v^2 + c*v + d = 0
	a := coeffs.Q2
	b := coeffs.Q1
	c := coeffs.Q0
	d := -kt

	vBal := solvePositiveCubicRoot(a, b, c, d)
	res.CanClimb = true
	res.BalancingSpeedKmh = vBal
	res.RegimeAtBalance = "constant_power"
	return res
}

// solvePositiveCubicRoot ریشه مثبت یکتای معادله a*v^3 + b*v^2 + c*v + d = 0 (با a>0, b>=0, d<0)
// با دوپینگ دوپارت (Bisection ایمن + Newton-Raphson تا دقت 1e-12)
func solvePositiveCubicRoot(a, b, c, d float64) float64 {
	if a <= 1e-12 {
		// حالت خطی/درجه دو
		if b > 1e-12 {
			disc := c*c - 4*b*d
			if disc >= 0 {
				return (-c + math.Sqrt(disc)) / (2 * b)
			}
		}
		if c > 1e-12 {
			return -d / c
		}
		return 0
	}

	f := func(v float64) float64 {
		return ((a*v+b)*v+c)*v + d
	}
	df := func(v float64) float64 {
		return (3*a*v+2*b)*v + c
	}

	lo := 0.0
	hi := 100.0
	for f(hi) <= 0 && hi < 5000 {
		hi *= 2.0
	}

	v := 0.5 * (lo + hi)
	for i := 0; i < 80; i++ {
		fv := f(v)
		if math.Abs(fv) < 1e-11 {
			break
		}
		if fv < 0 {
			lo = v
		} else {
			hi = v
		}
		dfv := df(v)
		var next float64
		if math.Abs(dfv) > 1e-12 {
			next = v - fv/dfv
		}
		// اگر نیوتن از بازه مطمئن بیرون زد، از دوقطبی استفاده کن
		if next <= lo || next >= hi || math.Abs(dfv) <= 1e-12 {
			next = 0.5 * (lo + hi)
		}
		v = next
	}
	return v
}

// ComputeRulingGradeLoad محاسبه حداکثر وزن قابل راه‌اندازی Q_max از توقف و در کشش مداوم (اسلاید ۱۶)
// Q_max = (Psi_K * sum(pi_i) - P*(W_L + W_i,max + W_s)) / (W_0 + W_i,max + W_s)
func ComputeRulingGradeLoad(train domain.TrainConsist, rulingGradePermille, curveRadiusM, startingResistWs float64) domain.RulingGradeResult {
	return ComputeRulingGradeLoadAdvanced(train, rulingGradePermille, curveRadiusM, startingResistWs, domain.EnvironmentConfig{})
}

// ComputeRulingGradeLoadAdvanced محاسبه حداکثر وزن قابل راه‌اندازی با لحاظ شرایط جوی و چسبندگی موثر
func ComputeRulingGradeLoadAdvanced(
	train domain.TrainConsist,
	rulingGradePermille, curveRadiusM, startingResistWs float64,
	env domain.EnvironmentConfig,
) domain.RulingGradeResult {
	if startingResistWs <= 0 {
		startingResistWs = 9.0 // مقدار استاندارد بین 8 تا 10 kgf/ton
	}

	loco := train.Locomotive
	wagon := train.Wagon

	// مقاومت اصلی در سرعت بسیار پایین (راه‌اندازی، v -> 0): A + B/W
	wL := VehicleDavisSpecific(loco.Davis, loco.MassTon, loco.Axles, 0)
	w0 := VehicleDavisSpecific(wagon.Davis, wagon.MassTon, wagon.Axles, 0)

	wCurve := CurveSpecificResistance(curveRadiusM)
	wIMax := rulingGradePermille + wCurve

	p := train.TotalLocoMassTon()
	qCurrent := train.TotalWagonMassTon()

	// وزن چسبنده کل محورهای محرک بر حسب کیلوگرم: sum(pi_i)
	poweredRatio := 1.0
	if loco.Axles > 0 && loco.PoweredAxles > 0 && loco.PoweredAxles <= loco.Axles {
		poweredRatio = float64(loco.PoweredAxles) / float64(loco.Axles)
	}
	adhesiveWeightKg := p * 1000.0 * poweredRatio
	psiEffective := EffectiveAdhesionCoeff(loco, 0, env)
	adhesionForceKgf := psiEffective * adhesiveWeightKg

	// حداکثر وزن واگن قابل راه‌اندازی از توقف روی فراز حاکم
	denomStart := w0 + wIMax + startingResistWs
	qMaxStart := 0.0
	if denomStart > 0 {
		qMaxStart = (adhesionForceKgf - p*(wL+wIMax+startingResistWs)) / denomStart
	}

	// حداکثر وزن واگن در کشش مداوم لکوموتیو (F_K) با سقف چسبندگی جوی
	fkTotal := loco.ContinuousTEKgf * float64(train.NumLocomotives)
	if adhesionForceKgf < fkTotal {
		fkTotal = adhesionForceKgf
	}
	denomCont := w0 + wIMax
	qMaxCont := 0.0
	if denomCont > 0 {
		qMaxCont = (fkTotal - p*(wL+wIMax)) / denomCont
	}

	return domain.RulingGradeResult{
		RulingGradePermille:   rulingGradePermille,
		CurveRadiusM:          curveRadiusM,
		EffectiveGradeResist:  wIMax,
		StartingResistWs:      startingResistWs,
		LocoSpecificResistWL:  wL,
		WagonSpecificResistW0: w0,
		AdhesionForceKgf:      adhesionForceKgf,
		MaxStartableMassTon:   math.Max(0, qMaxStart),
		MaxContinuousMassTon:  math.Max(0, qMaxCont),
		CurrentWagonMassTon:   qCurrent,
		PassesStartTest:       qCurrent <= qMaxStart,
		PassesContinuousTest:  qCurrent <= qMaxCont,
	}
}

// SolveBalancingSpeedAdvanced محاسبه سرعت تعادل با لحاظ شرایط جوی، Curtius-Kniffler، تونل و باد روبه‌رو
func SolveBalancingSpeedAdvanced(
	train domain.TrainConsist,
	gradePermille, curveRadiusM float64,
	isTunnel bool,
	env domain.EnvironmentConfig,
) domain.BalancingSpeedResult {
	if !env.UseCurtiusKniffler &&
		env.EffectiveRailCondition() == domain.RailDry &&
		env.HeadwindKmh == 0 &&
		!isTunnel {
		return SolveBalancingSpeed(train, gradePermille, curveRadiusM)
	}

	coeffs := ComputeResistanceCoeffsKmh(train, gradePermille, curveRadiusM)
	kt := ComputeKT(train)
	vCon := TransitionSpeedKmh(train)

	tFactor := 1.0
	if isTunnel {
		tFactor = DefaultTunnelAeroFactor
	}
	track := EffectiveTrackState{
		GradePermille:         gradePermille,
		CurveResistKgfTon:     CurveSpecificResistance(curveRadiusM),
		EffectiveCurveRadiusM: curveRadiusM,
		TunnelAeroFactor:      tFactor,
		InTunnel:              isTunnel,
	}

	res := domain.BalancingSpeedResult{
		TransitionSpeedKmh: vCon,
		KT:                 kt,
		Q0:                 coeffs.Q0,
		Q1Kmh:              coeffs.Q1,
		Q2Kmh:              coeffs.Q2 * tFactor,
	}

	netForceAtKmh := func(vKmh float64) (float64, bool) {
		vMs := KmhToMs(vKmh)
		te, _, slip := TractiveEffortAdvancedKgf(train, vMs, 1.0, env)
		rr := TotalResistanceAdvancedKgf(train, vMs, track, env)
		return te - rr, slip
	}

	f0, _ := netForceAtKmh(0.0)
	if f0 < 0 {
		res.CanClimb = false
		res.BalancingSpeedKmh = 0
		res.RegimeAtBalance = "stalled"
		return res
	}

	lo := 0.0
	hi := 100.0
	for hi < 2000.0 {
		fHi, _ := netForceAtKmh(hi)
		if fHi <= 0 {
			break
		}
		hi *= 1.5
	}

	for i := 0; i < 64; i++ {
		mid := 0.5 * (lo + hi)
		fMid, _ := netForceAtKmh(mid)
		if fMid > 0 {
			lo = mid
		} else {
			hi = mid
		}
		if hi-lo < 1e-6 {
			break
		}
	}

	vBal := 0.5 * (lo + hi)
	_, slipAtBal := netForceAtKmh(vBal)
	res.CanClimb = true
	res.BalancingSpeedKmh = vBal
	if slipAtBal || vBal <= vCon {
		res.RegimeAtBalance = "adhesion_limited"
	} else {
		res.RegimeAtBalance = "constant_power"
	}
	return res
}

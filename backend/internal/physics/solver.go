package physics

import (
	"fmt"
	"math"
	"sort"

	"github.com/raminfathi/railmotion/internal/domain"
)

// rk4State بردار حالت [موقعیت (m), سرعت (m/s)]
type rk4State struct {
	s float64
	v float64
}

// SimulateTPC شبیه‌ساز کامل تئوری حرکت قطار با حلگر عددی RK4
// شامل طول واقعی قطار (شیب/قوس/تونل انتگرالی + آزادسازی انتهای قطار)،
// چسبندگی متغیر Curtius-Kniffler و شرایط جوی، تشخیص بکسواد (Wheel-Slip) و Stall،
// تفکیک ترمز دینامیکی و حرارت ترمز بادی، و پروفیل ترمز پیش‌بینی‌کننده دقیق بین ایستگاه‌ها.
func SimulateTPC(
	train domain.TrainConsist,
	route domain.TrackRoute,
	cfg domain.SimulationConfig,
) domain.SimulationResult {
	dt := cfg.TimeStepS
	if dt <= 0 {
		dt = 0.5
	}
	sampleEvery := cfg.SampleEverySteps
	if sampleEvery <= 0 {
		sampleEvery = 1
	}

	totalDist := route.TotalLengthM()
	if totalDist <= 0 || len(route.Segments) == 0 {
		return domain.SimulationResult{}
	}

	env := cfg.Environment
	ambientTempC := env.EffectiveAmbientTempC()
	trainLen := train.TotalLengthM()
	totalAxles := train.TotalAxles()

	brakeBeta := EffectiveBrakeBeta(train, cfg.UseEmergencyBrake, env)
	me := train.EffectiveMassKg()
	mTotalKg := train.TotalMassTon() * 1000.0

	// مرتب‌سازی ایستگاه‌های معتبر میانی به ترتیب موقعیت صعودی (جلوگیری از تلپورت یا اشتباه ترتیب)
	stations := make([]domain.StationStop, 0, len(route.Stations))
	for _, st := range route.Stations {
		if st.PositionM > 1.0 && st.PositionM < totalDist-1.0 {
			stations = append(stations, st)
		}
	}
	sort.Slice(stations, func(i, j int) bool {
		return stations[i].PositionM < stations[j].PositionM
	})

	// ساخت پروفیل سقف ترمز پیش‌بینی‌کننده برای هر لگ بین ایستگاه‌ها (مقاوم در برابر سراشیبی و قله‌ها)
	legTargets := make([]float64, 0, len(stations)+1)
	for _, st := range stations {
		legTargets = append(legTargets, st.PositionM)
	}
	legTargets = append(legTargets, totalDist)

	legEnvelopes := make([]brakeCeilingProfile, len(legTargets))
	legStart := 0.0
	for i, targetM := range legTargets {
		legEnvelopes[i] = buildLegBrakeCeiling(train, route, env, legStart, targetM, brakeBeta)
		legStart = targetM
	}

	s := 0.0
	v := 0.0
	t := 0.0
	brakeTempC := ambientTempC

	var cumFuelL, cumEnergyConsumed, cumEnergyRegen float64
	var cumBrakeHeatMJ, cumDynBrakeMJ float64
	var coastDistM, maxSpeedKmh, maxBrakeTempC float64
	var wheelSlipEvents int
	var wheelSlipDistM float64
	var prevWheelSlip bool
	var stalled bool
	var stallPosM float64
	var stallReason string
	maxBrakeTempC = ambientTempC

	points := make([]domain.TelemetryPoint, 0, int(totalDist/15)+120)

	nextStationIdx := 0
	zeroSpeedStreakS := 0.0
	maxSteps := 300000
	step := 0

	for s < totalDist-0.1 && step < maxSteps {
		effTrack := EffectiveTrackProfile(route, s, trainLen)
		lineLimitKmh := effTrack.SpeedLimitKmh
		if train.Locomotive.MaxSpeedKmh > 0 && train.Locomotive.MaxSpeedKmh < lineLimitKmh {
			lineLimitKmh = train.Locomotive.MaxSpeedKmh
		}

		// بررسی رسیدن به ایستگاه فعال بعدی (فقط ایستگاه بعدی، هرگز ایستگاه‌های قبلی)
		if nextStationIdx < len(stations) {
			st := stations[nextStationIdx]
			if (s >= st.PositionM-2.5 && v <= 0.8) || s >= st.PositionM {
				nextStationIdx++
				v = 0
				s = st.PositionM
				zeroSpeedStreakS = 0
				dwellTrack := EffectiveTrackProfile(route, s, trainLen)
				dwellSteps := int(math.Ceil(st.DwellTimeS / dt))
				for ds := 0; ds < dwellSteps; ds++ {
					e := ComputeInstantEnergyWithDynamic(train, 0, 0, 0, dt)
					cumFuelL += e.FuelConsumedL
					cumEnergyConsumed += e.EnergyConsumedKWh
					brakeTempC, _ = BrakeThermalStep(brakeTempC, 0, 0, dt, totalAxles, ambientTempC)
					if ds%sampleEvery == 0 {
						points = append(points, domain.TelemetryPoint{
							TimeS:          t,
							PositionM:      s,
							SpeedKmh:       0,
							SpeedMS:        0,
							SpeedLimitKmh:  lineLimitKmh,
							GradePermille:  dwellTrack.GradePermille,
							CurveRadiusM:   dwellTrack.EffectiveCurveRadiusM,
							InTunnel:       dwellTrack.InTunnel,
							BrakeTempC:     brakeTempC,
							CumBrakeHeatMJ: cumBrakeHeatMJ,
							Regime:         domain.RegimeDwell,
							FuelRateLPH:    e.FuelRateLPH,
							CumFuelLiters:  cumFuelL,
							CumEnergyKWh:   cumEnergyConsumed - cumEnergyRegen,
							CumRegenKWh:    cumEnergyRegen,
						})
					}
					t += dt
				}
				continue
			}
		}

		// سقف سرعت ترمزگیری برای لگ فعلی
		activeEnv := legEnvelopes[nextStationIdx]
		brakeCeilingMs := activeEnv.speedAt(s)
		targetStopM := legTargets[nextStationIdx]
		targetCruiseKmh := applyCruiseCaps(lineLimitKmh, s, cfg)

		// تعیین رژیم حرکت و نیروهای اعمالی در این گام
		regime, teKgf, brakeKgf, adhLimitKgf, wheelSlip := decideControlAction(
			train, route, cfg, env, effTrack, s, v, targetCruiseKmh, brakeCeilingMs, targetStopM, brakeBeta,
		)

		// تعریف تابع شتاب dv/dt برای حلگر RK4
		accelFunc := func(pos, vel float64) float64 {
			if vel < 0 {
				vel = 0
			}
			tr := EffectiveTrackProfile(route, pos, trainLen)
			rr := TotalResistanceAdvancedKgf(train, vel, tr, env)

			var netKgf float64
			switch regime {
			case domain.RegimeCoast:
				netKgf = -rr
			case domain.RegimeServiceBrake, domain.RegimeEmergencyBrake:
				netKgf = -brakeKgf - rr
			case domain.RegimeCruise:
				limKmh := tr.SpeedLimitKmh
				if train.Locomotive.MaxSpeedKmh > 0 && train.Locomotive.MaxSpeedKmh < limKmh {
					limKmh = train.Locomotive.MaxSpeedKmh
				}
				limKmh = applyCruiseCaps(limKmh, pos, cfg)
				targetMs := KmhToMs(limKmh)
				kp := mTotalKg * 0.25
				reqKgf := rr + kp*(targetMs-vel)
				maxTE, _, _ := TractiveEffortAdvancedKgf(train, vel, 1.0, env)
				maxBrk := mTotalKg * brakeBeta
				if reqKgf > maxTE {
					reqKgf = maxTE
				} else if reqKgf < -maxBrk {
					reqKgf = -maxBrk
				}
				netKgf = reqKgf - rr
			default: // شتاب‌گیری
				te, _, _ := TractiveEffortAdvancedKgf(train, vel, 1.0, env)
				netKgf = te - rr
			}

			return (GravityMS2 * netKgf) / me
		}

		next, accel := rk4Step(rk4State{s: s, v: v}, dt, accelFunc)
		if next.v < 0 {
			next.v = 0
		}
		if next.s > targetStopM && nextStationIdx < len(stations) {
			next.s = targetStopM
		}
		if next.s > totalDist {
			next.s = totalDist
		}

		// تفکیک ترمز دینامیکی و ترمز مکانیکی-بادی + مدل حرارتی ترمز
		vAvg := 0.5 * (v + next.v)
		isEmergency := regime == domain.RegimeEmergencyBrake
		dynBrakeKgf, pneuBrakeKgf := SplitBrakingForce(train, brakeKgf, vAvg, isEmergency, env)

		var stepHeatMJ float64
		brakeTempC, stepHeatMJ = BrakeThermalStep(brakeTempC, pneuBrakeKgf, vAvg, dt, totalAxles, ambientTempC)
		cumBrakeHeatMJ += stepHeatMJ
		cumDynBrakeMJ += (dynBrakeKgf * GravityMS2 * vAvg * dt) / 1e6
		if brakeTempC > maxBrakeTempC {
			maxBrakeTempC = brakeTempC
		}

		// محاسبه مصرف سوخت و انرژی در این گام
		energyStep := ComputeInstantEnergyWithDynamic(train, teKgf, dynBrakeKgf, vAvg, dt)
		cumFuelL += energyStep.FuelConsumedL
		cumEnergyConsumed += energyStep.EnergyConsumedKWh
		cumEnergyRegen += energyStep.EnergyRegenKWh

		ds := next.s - s
		if regime == domain.RegimeCoast {
			coastDistM += ds
		}
		if wheelSlip {
			wheelSlipDistM += ds
			if !prevWheelSlip {
				wheelSlipEvents++
			}
		}
		prevWheelSlip = wheelSlip

		vKmh := MsToKmh(v)
		if vKmh > maxSpeedKmh {
			maxSpeedKmh = vKmh
		}

		rrNow := TotalResistanceAdvancedKgf(train, v, effTrack, env)
		if step%sampleEvery == 0 {
			points = append(points, domain.TelemetryPoint{
				TimeS:             t,
				PositionM:         s,
				SpeedKmh:          vKmh,
				SpeedMS:           v,
				SpeedLimitKmh:     lineLimitKmh,
				AccelMS2:          accel,
				GradePermille:     effTrack.GradePermille,
				CurveRadiusM:      effTrack.EffectiveCurveRadiusM,
				InTunnel:          effTrack.InTunnel,
				TractiveEffortKgf: teKgf,
				AdhesionLimitKgf:  adhLimitKgf,
				WheelSlipActive:   wheelSlip,
				ResistanceKgf:     rrNow,
				BrakingForceKgf:   brakeKgf,
				DynamicBrakeKgf:   dynBrakeKgf,
				PneumaticBrakeKgf: pneuBrakeKgf,
				BrakeTempC:        brakeTempC,
				CumBrakeHeatMJ:    cumBrakeHeatMJ,
				Regime:            regime,
				PowerWheelKW:      energyStep.PowerWheelKW,
				FuelRateLPH:       energyStep.FuelRateLPH,
				CumFuelLiters:     cumFuelL,
				CumEnergyKWh:      cumEnergyConsumed - cumEnergyRegen,
				CumRegenKWh:       cumEnergyRegen,
			})
		}

		// تشخیص واقعی Stall روی فراز تند یا چسبندگی پایین (جلوگیری از چرخش بیهوده تا maxSteps)
		tryingToMove := regime == domain.RegimeAccelAdhesion || regime == domain.RegimeAccelPower || regime == domain.RegimeCruise
		if tryingToMove && next.v < 0.05 && accel <= 1e-4 {
			zeroSpeedStreakS += dt
			if zeroSpeedStreakS >= 5.0 {
				stalled = true
				stallPosM = next.s
				stallReason = fmt.Sprintf(
					"Train stalled at %.2f km on %+.1f‰ grade (TE %.0f kgf < R_r %.0f kgf, rail=%s)",
					next.s/1000.0, effTrack.GradePermille, teKgf, rrNow, env.EffectiveRailCondition(),
				)
				s = next.s
				v = 0
				t += dt
				break
			}
		} else {
			zeroSpeedStreakS = 0
		}

		s = next.s
		v = next.v
		t += dt
		step++
	}

	// ثبت نقطه پایانی
	lastTrack := EffectiveTrackProfile(route, s, trainLen)
	lastLim := lastTrack.SpeedLimitKmh
	if train.Locomotive.MaxSpeedKmh > 0 && train.Locomotive.MaxSpeedKmh < lastLim {
		lastLim = train.Locomotive.MaxSpeedKmh
	}
	points = append(points, domain.TelemetryPoint{
		TimeS:          t,
		PositionM:      s,
		SpeedKmh:       MsToKmh(v),
		SpeedMS:        v,
		SpeedLimitKmh:  lastLim,
		GradePermille:  lastTrack.GradePermille,
		CurveRadiusM:   lastTrack.EffectiveCurveRadiusM,
		InTunnel:       lastTrack.InTunnel,
		BrakeTempC:     brakeTempC,
		CumBrakeHeatMJ: cumBrakeHeatMJ,
		Regime:         domain.RegimeDwell,
		CumFuelLiters:  cumFuelL,
		CumEnergyKWh:   cumEnergyConsumed - cumEnergyRegen,
		CumRegenKWh:    cumEnergyRegen,
	})

	avgSpeedKmh := 0.0
	if t > 0 {
		avgSpeedKmh = MsToKmh(s / t)
	}
	gtkm := train.TotalMassTon() * (s / 1000.0)
	fuelPer1000GTKM := 0.0
	if gtkm > 0 {
		fuelPer1000GTKM = (cumFuelL / gtkm) * 1000.0
	}

	co2 := computeTotalCO2(train, cumFuelL, cumEnergyConsumed-cumEnergyRegen)
	coastPct := 0.0
	if s > 0 {
		coastPct = (coastDistM / s) * 100.0
	}
	dynSharePct := 0.0
	totalBrakeEnergyMJ := cumBrakeHeatMJ + cumDynBrakeMJ
	if totalBrakeEnergyMJ > 1e-6 {
		dynSharePct = (cumDynBrakeMJ / totalBrakeEnergyMJ) * 100.0
	}

	return domain.SimulationResult{
		Points: points,
		Summary: domain.SimulationSummary{
			TotalTimeS:           t,
			TotalDistanceM:       s,
			MaxSpeedReachedKmh:   maxSpeedKmh,
			AvgSpeedKmh:          avgSpeedKmh,
			TotalFuelLiters:      cumFuelL,
			FuelPer1000GTKM:      fuelPer1000GTKM,
			NetEnergyKWh:         cumEnergyConsumed - cumEnergyRegen,
			ConsumedEnergyKWh:    cumEnergyConsumed,
			RegenRecoveredKWh:    cumEnergyRegen,
			CO2EmissionsKg:       co2,
			CoastingDistancePct:  coastPct,
			TrainLengthM:         trainLen,
			TotalBrakeHeatMJ:     cumBrakeHeatMJ,
			DynamicBrakeEnergyMJ: cumDynBrakeMJ,
			DynamicBrakeSharePct: dynSharePct,
			MaxBrakeTempC:        maxBrakeTempC,
			BrakeThermalWarning:  maxBrakeTempC >= BrakeThermalWarningThresholdC,
			WheelSlipEvents:      wheelSlipEvents,
			WheelSlipDistanceM:   wheelSlipDistM,
			Stalled:              stalled,
			StallPositionM:       stallPosM,
			StallReason:          stallReason,
		},
	}
}

// brakeCeilingProfile پروفیل سرعت ترمزگیری پیش‌بینی‌کننده برای یک لگ مشخص (با انتگرال‌گیری به عقب)
type brakeCeilingProfile struct {
	startM float64
	endM   float64
	stepM  float64
	vMaxMs []float64
}

func buildLegBrakeCeiling(
	train domain.TrainConsist,
	route domain.TrackRoute,
	env domain.EnvironmentConfig,
	startM, endM, brakeBeta float64,
) brakeCeilingProfile {
	stepM := 20.0
	span := math.Max(1.0, endM-startM)
	n := int(math.Ceil(span/stepM)) + 1
	vMax := make([]float64, n)
	trainLen := train.TotalLengthM()
	me := train.EffectiveMassKg()
	mTotalKg := train.TotalMassTon() * 1000.0
	fullBrakeKgf := mTotalKg * brakeBeta

	// مقداردهی اولیه با محدودیت سرعت خط (همراه با آزادسازی انتهای قطار)
	for i := 0; i < n; i++ {
		pos := math.Min(endM, startM+float64(i)*stepM)
		tr := EffectiveTrackProfile(route, pos, trainLen)
		lim := tr.SpeedLimitKmh
		if train.Locomotive.MaxSpeedKmh > 0 && train.Locomotive.MaxSpeedKmh < lim {
			lim = train.Locomotive.MaxSpeedKmh
		}
		vMax[i] = KmhToMs(lim)
	}
	vMax[n-1] = 0 // توقف کامل در ایستگاه یا انتهای مسیر

	// انتگرال‌گیری به عقب با لحاظ شیب/قوس توزیع‌شده و حاشیه ایمنی 95% نیروی ترمز سرویس
	for i := n - 2; i >= 0; i-- {
		p0 := math.Min(endM, startM+float64(i)*stepM)
		p1 := math.Min(endM, startM+float64(i+1)*stepM)
		ds := p1 - p0
		if ds <= 0 {
			continue
		}
		midPos := 0.5 * (p0 + p1)
		tr := EffectiveTrackProfile(route, midPos, trainLen)
		vRef := vMax[i+1]
		rr := TotalResistanceAdvancedKgf(train, vRef, tr, env)
		// استفاده از 95% نیروی ترمز برای دقت بالا و توقف بدون عبور از ایستگاه
		decel := (GravityMS2 * (0.95*fullBrakeKgf + rr)) / me
		if decel < 0.12 {
			decel = 0.12
		}
		vAllowed := math.Sqrt(vRef*vRef + 2.0*decel*ds)
		if vAllowed < vMax[i] {
			vMax[i] = vAllowed
		}
	}

	return brakeCeilingProfile{
		startM: startM,
		endM:   endM,
		stepM:  stepM,
		vMaxMs: vMax,
	}
}

func (b brakeCeilingProfile) speedAt(posM float64) float64 {
	if len(b.vMaxMs) == 0 {
		return 0
	}
	if posM <= b.startM {
		return b.vMaxMs[0]
	}
	if posM >= b.endM {
		return 0
	}
	rel := (posM - b.startM) / b.stepM
	idx := int(math.Floor(rel))
	if idx < 0 {
		return b.vMaxMs[0]
	}
	if idx >= len(b.vMaxMs)-1 {
		return b.vMaxMs[len(b.vMaxMs)-1]
	}
	alpha := rel - float64(idx)
	return b.vMaxMs[idx] + alpha*(b.vMaxMs[idx+1]-b.vMaxMs[idx])
}

// rk4Step یک گام کامل رونگه-کوتا مرتبه ۴
func rk4Step(y rk4State, dt float64, accel func(pos, vel float64) float64) (rk4State, float64) {
	k1s := y.v
	k1v := accel(y.s, y.v)

	v2 := math.Max(0, y.v+0.5*dt*k1v)
	k2s := v2
	k2v := accel(y.s+0.5*dt*k1s, v2)

	v3 := math.Max(0, y.v+0.5*dt*k2v)
	k3s := v3
	k3v := accel(y.s+0.5*dt*k2s, v3)

	v4 := math.Max(0, y.v+dt*k3v)
	k4s := v4
	k4v := accel(y.s+dt*k3s, v4)

	nextS := y.s + (dt/6.0)*(k1s+2*k2s+2*k3s+k4s)
	nextV := y.v + (dt/6.0)*(k1v+2*k2v+2*k3v+k4v)
	avgAccel := (k1v + 2*k2v + 2*k3v + k4v) / 6.0

	return rk4State{s: nextS, v: nextV}, avgAccel
}

// decideControlAction انتخاب رژیم حرکت بر اساس پروفیل ترمز پیش‌بینی‌کننده، سیر آزاد و محدودیت چسبندگی
func decideControlAction(
	train domain.TrainConsist,
	route domain.TrackRoute,
	cfg domain.SimulationConfig,
	env domain.EnvironmentConfig,
	effTrack EffectiveTrackState,
	s, v, currentLimitKmh, brakeCeilingMs, targetStopM, brakeBeta float64,
) (regime domain.DrivingRegime, teKgf, brakeKgf, adhLimitKgf float64, wheelSlip bool) {
	mTotalKg := train.TotalMassTon() * 1000.0
	fullBrakeKgf := mTotalKg * brakeBeta
	rr := TotalResistanceAdvancedKgf(train, v, effTrack, env)
	adhLimitKgf = AdhesionForceLimitKgf(train, MsToKmh(v), env)
	vLimitMs := KmhToMs(currentLimitKmh)

	// ۱. پیروی از پروفیل ترمزگیری پیش‌بینی‌کننده برای ایستگاه و کاهش سرعت مجاز
	if v > brakeCeilingMs-0.15 && brakeCeilingMs < vLimitMs-0.3 && v > 0.1 {
		if cfg.UseEmergencyBrake {
			return domain.RegimeEmergencyBrake, 0, fullBrakeKgf, adhLimitKgf, false
		}
		// ترمز نرم متناسب برای پیگیری دقیق منحنی بدون نوسان
		excess := v - (brakeCeilingMs - 0.15)
		frac := math.Min(1.0, math.Max(0.35, 0.85+0.25*excess))
		return domain.RegimeServiceBrake, 0, fullBrakeKgf * frac, adhLimitKgf, false
	}
	if targetStopM-s <= 3.0 && v > 0.1 {
		if cfg.UseEmergencyBrake {
			return domain.RegimeEmergencyBrake, 0, fullBrakeKgf, adhLimitKgf, false
		}
		return domain.RegimeServiceBrake, 0, fullBrakeKgf, adhLimitKgf, false
	}

	// ۲. تجاوز از سرعت مجاز فعلی (مثلاً ورود به سراشیبی تند) -> ترمز متناسب یا سرویس
	if v > vLimitMs+0.35 {
		if rr < 0 && -rr <= fullBrakeKgf {
			holdBrake := math.Min(fullBrakeKgf, -rr+mTotalKg*0.015*(v-vLimitMs))
			return domain.RegimeServiceBrake, 0, holdBrake, adhLimitKgf, false
		}
		return domain.RegimeServiceBrake, 0, fullBrakeKgf, adhLimitKgf, false
	}

	// ۳. ناحیه سیر آزاد (Coasting Zone برای Eco-Driving: Approach و Crest)
	for _, cz := range cfg.CoastZones {
		minCoastMs := 2.0
		if cz.Reason == "crest" {
			minCoastMs = 5.0 // جلوگیری از افت سرعت شدید قبل از قله
		}
		if s >= cz.StartM && s <= cz.EndM && v > minCoastMs {
			// فقط اگر در سراشیبی تند (rr < 0) دقیقاً روی سرعت مجاز هستیم، اجازه نده سرعت از حد مجاز عبور کند
			if !(v >= vLimitMs-0.05 && rr < 0) {
				return domain.RegimeCoast, 0, 0, adhLimitKgf, false
			}
		}
	}

	// ۴. حالت کروز (حفظ سرعت مجاز در هموار/فراز/سراشیبی)
	if v >= vLimitMs-0.15 {
		if rr >= 0 {
			maxTE, adh, slip := TractiveEffortAdvancedKgf(train, v, 1.0, env)
			if rr <= maxTE {
				return domain.RegimeCruise, rr, 0, adh, false
			}
			// در فراز تندتر از توان کروز، تمام کشش اعمال می‌شود
			return domain.RegimeCruise, maxTE, 0, adh, slip
		}
		// در سراشیبی تند، ترمز ملایم نگه‌دارنده سرعت
		return domain.RegimeCruise, 0, math.Min(-rr, fullBrakeKgf), adhLimitKgf, false
	}

	// ۵. شتاب‌گیری با تمام توان (تشخیص رژیم چسبندگی در برابر توان ثابت و بکسواد)
	te, adh, slip := TractiveEffortAdvancedKgf(train, v, 1.0, env)
	vConMs := KmhToMs(TransitionSpeedKmh(train))
	if v <= vConMs || slip {
		return domain.RegimeAccelAdhesion, te, 0, adh, slip
	}
	return domain.RegimeAccelPower, te, 0, adh, slip
}

func applyCruiseCaps(baseLimitKmh, posM float64, cfg domain.SimulationConfig) float64 {
	lim := baseLimitKmh
	if cfg.CruiseSpeedCapKmh > 0 && cfg.CruiseSpeedCapKmh < lim {
		lim = cfg.CruiseSpeedCapKmh
	}
	for _, lc := range cfg.LegCruiseCaps {
		if posM >= lc.StartM && posM <= lc.EndM && lc.MaxSpeedKmh > 0 && lc.MaxSpeedKmh < lim {
			lim = lc.MaxSpeedKmh
		}
	}
	return lim
}

func computeTotalCO2(train domain.TrainConsist, fuelL, netKWh float64) float64 {
	if train.Locomotive.Propulsion == domain.PropulsionDieselElectric {
		factor := DefaultDieselCO2
		if train.Locomotive.DieselProfile != nil && train.Locomotive.DieselProfile.CO2KgPerLiter > 0 {
			factor = train.Locomotive.DieselProfile.CO2KgPerLiter
		}
		return fuelL * factor
	}
	factor := 0.45
	if train.Locomotive.ElectricProfile != nil && train.Locomotive.ElectricProfile.CO2KgPerKWh > 0 {
		factor = train.Locomotive.ElectricProfile.CO2KgPerKWh
	}
	return math.Max(0, netKWh) * factor
}

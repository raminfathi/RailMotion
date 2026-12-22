package physics

import (
	"math"

	"github.com/raminfathi/railmotion/internal/domain"
)

// rk4State بردار حالت [موقعیت (m), سرعت (m/s)]
type rk4State struct {
	s float64
	v float64
}

// SimulateTPC شبیه‌ساز کامل تئوری حرکت قطار با حلگر عددی RK4
// شامل شتاب‌گیری چسبندگی/توان ثابت، سرعت ثابت (کروز)، سیر آزاد (Coasting)،
// ترمز سرویس/اضطراری پیش‌بینی‌کننده برای محدودیت سرعت و ایستگاه‌ها، و توقف ایستگاهی.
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

	brakeBeta := train.ServiceBrakeBeta
	if cfg.UseEmergencyBrake {
		brakeBeta = train.EmergencyBrakeBeta
	}

	me := train.EffectiveMassKg()
	mTotalKg := train.TotalMassTon() * 1000.0

	s := 0.0
	v := 0.0
	t := 0.0

	var cumFuelL, cumEnergyConsumed, cumEnergyRegen float64
	var coastDistM, maxSpeedKmh float64

	points := make([]domain.TelemetryPoint, 0, int(totalDist/10)+100)

	// نگاشت وضعیت ایستگاه‌ها
	stationDone := make([]bool, len(route.Stations))

	maxSteps := 300000 // محافظت در برابر حلقه بی‌نهایت
	step := 0

	for s < totalDist-0.1 && step < maxSteps {
		seg := segmentAt(route, s)
		lineLimitKmh := seg.SpeedLimitKmh
		if train.Locomotive.MaxSpeedKmh > 0 && train.Locomotive.MaxSpeedKmh < lineLimitKmh {
			lineLimitKmh = train.Locomotive.MaxSpeedKmh
		}

		// بررسی رسیدن به ایستگاه بعدی برای توقف ایستگاهی
		dwellHandled := false
		for i, st := range route.Stations {
			if !stationDone[i] && s >= st.PositionM-1.5 && v <= 0.5 {
				stationDone[i] = true
				v = 0
				s = st.PositionM
				// ثبت دوره توقف ایستگاهی (Dwell) با مصرف سوخت درجا / Aux
				dwellSteps := int(math.Ceil(st.DwellTimeS / dt))
				for ds := 0; ds < dwellSteps; ds++ {
					e := ComputeInstantEnergy(train, 0, 0, 0, dt)
					cumFuelL += e.FuelConsumedL
					cumEnergyConsumed += e.EnergyConsumedKWh
					if ds%sampleEvery == 0 {
						points = append(points, domain.TelemetryPoint{
							TimeS:         t,
							PositionM:     s,
							SpeedKmh:      0,
							SpeedMS:       0,
							SpeedLimitKmh: lineLimitKmh,
							GradePermille: seg.GradePermille,
							CurveRadiusM:  seg.CurveRadiusM,
							Regime:        domain.RegimeDwell,
							FuelRateLPH:   e.FuelRateLPH,
							CumFuelLiters: cumFuelL,
							CumEnergyKWh:  cumEnergyConsumed - cumEnergyRegen,
							CumRegenKWh:   cumEnergyRegen,
						})
					}
					t += dt
				}
				dwellHandled = true
				break
			}
		}
		if dwellHandled {
			continue
		}

		// تعیین رژیم حرکت و نیروهای اعمالی در این گام
		regime, teKgf, brakeKgf := decideControlAction(
			train, route, cfg, s, v, lineLimitKmh, brakeBeta, stationDone,
		)

		// تعریف تابع شتاب dv/dt بر اساس RK4
		accelFunc := func(pos, vel float64) float64 {
			if vel < 0 {
				vel = 0
			}
			sg := segmentAt(route, pos)
			rr := TotalResistanceKgf(train, vel, sg.GradePermille, sg.CurveRadiusM)

			var netKgf float64
			switch regime {
			case domain.RegimeCoast:
				netKgf = -rr
			case domain.RegimeServiceBrake, domain.RegimeEmergencyBrake:
				netKgf = -brakeKgf - rr
			case domain.RegimeCruise:
				// نیروی کنترلی کروز برای حفظ دقیق سرعت مجاز
				targetMs := KmhToMs(lineLimitKmh)
				kp := mTotalKg * 0.25 // بهره تنظیمی ملایم برای کروز
				reqKgf := rr + kp*(targetMs-vel)
				maxTE := TractiveEffortKgf(train, vel, 1.0)
				maxBrk := mTotalKg * train.ServiceBrakeBeta
				if reqKgf > maxTE {
					reqKgf = maxTE
				} else if reqKgf < -maxBrk {
					reqKgf = -maxBrk
				}
				netKgf = reqKgf - rr
			default: // شتاب‌گیری
				te := TractiveEffortKgf(train, vel, 1.0)
				netKgf = te - rr
			}

			return (GravityMS2 * netKgf) / me
		}

		// یک گام انتگرال‌گیری RK4
		next, accel := rk4Step(rk4State{s: s, v: v}, dt, accelFunc)
		if next.v < 0 {
			next.v = 0
		}
		if next.s > totalDist {
			next.s = totalDist
		}

		// محاسبه مصرف سوخت و انرژی در این گام
		vAvg := 0.5 * (v + next.v)
		energyStep := ComputeInstantEnergy(train, teKgf, brakeKgf, vAvg, dt)
		cumFuelL += energyStep.FuelConsumedL
		cumEnergyConsumed += energyStep.EnergyConsumedKWh
		cumEnergyRegen += energyStep.EnergyRegenKWh

		ds := next.s - s
		if regime == domain.RegimeCoast {
			coastDistM += ds
		}

		vKmh := MsToKmh(v)
		if vKmh > maxSpeedKmh {
			maxSpeedKmh = vKmh
		}

		rrNow := TotalResistanceKgf(train, v, seg.GradePermille, seg.CurveRadiusM)
		if step%sampleEvery == 0 {
			points = append(points, domain.TelemetryPoint{
				TimeS:             t,
				PositionM:         s,
				SpeedKmh:          vKmh,
				SpeedMS:           v,
				SpeedLimitKmh:     lineLimitKmh,
				AccelMS2:          accel,
				GradePermille:     seg.GradePermille,
				CurveRadiusM:      seg.CurveRadiusM,
				TractiveEffortKgf: teKgf,
				ResistanceKgf:     rrNow,
				BrakingForceKgf:   brakeKgf,
				Regime:            regime,
				PowerWheelKW:      energyStep.PowerWheelKW,
				FuelRateLPH:       energyStep.FuelRateLPH,
				CumFuelLiters:     cumFuelL,
				CumEnergyKWh:      cumEnergyConsumed - cumEnergyRegen,
				CumRegenKWh:       cumEnergyRegen,
			})
		}

		s = next.s
		v = next.v
		t += dt
		step++
	}

	// ثبت نقطه پایانی در انتهای مسیر
	lastSeg := route.Segments[len(route.Segments)-1]
	points = append(points, domain.TelemetryPoint{
		TimeS:         t,
		PositionM:     s,
		SpeedKmh:      MsToKmh(v),
		SpeedMS:       v,
		SpeedLimitKmh: lastSeg.SpeedLimitKmh,
		GradePermille: lastSeg.GradePermille,
		CurveRadiusM:  lastSeg.CurveRadiusM,
		Regime:        domain.RegimeDwell,
		CumFuelLiters: cumFuelL,
		CumEnergyKWh:  cumEnergyConsumed - cumEnergyRegen,
		CumRegenKWh:   cumEnergyRegen,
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

	return domain.SimulationResult{
		Points: points,
		Summary: domain.SimulationSummary{
			TotalTimeS:          t,
			TotalDistanceM:      s,
			MaxSpeedReachedKmh:  maxSpeedKmh,
			AvgSpeedKmh:         avgSpeedKmh,
			TotalFuelLiters:     cumFuelL,
			FuelPer1000GTKM:     fuelPer1000GTKM,
			NetEnergyKWh:        cumEnergyConsumed - cumEnergyRegen,
			ConsumedEnergyKWh:   cumEnergyConsumed,
			RegenRecoveredKWh:   cumEnergyRegen,
			CO2EmissionsKg:      co2,
			CoastingDistancePct: coastPct,
		},
	}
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

// decideControlAction انتخاب رژیم حرکت با نگاه به جلو (Look-ahead braking برای محدودیت سرعت و ایستگاه‌ها)
func decideControlAction(
	train domain.TrainConsist,
	route domain.TrackRoute,
	cfg domain.SimulationConfig,
	s, v, currentLimitKmh, brakeBeta float64,
	stationDone []bool,
) (domain.DrivingRegime, float64, float64) {
	mTotalKg := train.TotalMassTon() * 1000.0
	me := train.EffectiveMassKg()
	fullBrakeKgf := mTotalKg * brakeBeta
	// شتاب ترمزی تقریبی با احتساب مقاومت ثابت
	seg := segmentAt(route, s)
	rr := TotalResistanceKgf(train, v, seg.GradePermille, seg.CurveRadiusM)
	decelEst := math.Max(0.25, (GravityMS2*(fullBrakeKgf+rr))/me)

	// ۱. بررسی نیاز به ترمز برای پایان مسیر یا ایستگاه بعدی
	targetStopM := route.TotalLengthM()
	for i, st := range route.Stations {
		if !stationDone[i] && st.PositionM > s && st.PositionM < targetStopM {
			targetStopM = st.PositionM
		}
	}
	distToStop := targetStopM - s
	stoppingDist := (v * v) / (2.0 * decelEst)
	if distToStop <= stoppingDist+5.0 && v > 0.1 {
		if cfg.UseEmergencyBrake {
			return domain.RegimeEmergencyBrake, 0, fullBrakeKgf
		}
		return domain.RegimeServiceBrake, 0, fullBrakeKgf
	}

	// ۲. بررسی نیاز به ترمز پیش‌دستانه برای کاهش سرعت مجاز در قطعات بعدی
	for _, sg := range route.Segments {
		if sg.StartM > s {
			lim := sg.SpeedLimitKmh
			if train.Locomotive.MaxSpeedKmh > 0 && train.Locomotive.MaxSpeedKmh < lim {
				lim = train.Locomotive.MaxSpeedKmh
			}
			vTarget := KmhToMs(lim)
			if v > vTarget+0.3 {
				reqDist := (v*v - vTarget*vTarget) / (2.0 * decelEst)
				if sg.StartM-s <= reqDist+5.0 {
					return domain.RegimeServiceBrake, 0, fullBrakeKgf
				}
			}
		}
	}

	// ۳. بررسی تجاوز از سرعت مجاز فعلی (مثلاً در سراشیبی)
	vLimitMs := KmhToMs(currentLimitKmh)
	if v > vLimitMs+0.2 {
		return domain.RegimeServiceBrake, 0, fullBrakeKgf
	}

	// ۴. بررسی قرارگیری در ناحیه سیر آزاد (Coasting Zone برای Eco-Driving)
	for _, cz := range cfg.CoastZones {
		if s >= cz.StartM && s <= cz.EndM && v > 2.0 {
			return domain.RegimeCoast, 0, 0
		}
	}

	// ۵. اگر به سرعت مجاز رسیده‌ایم: حالت کروز (سرعت ثابت)
	if v >= vLimitMs-0.15 {
		if rr >= 0 {
			maxTE := TractiveEffortKgf(train, v, 1.0)
			cruiseTE := math.Min(rr, maxTE)
			return domain.RegimeCruise, cruiseTE, 0
		}
		// در سراشیبی تند، ترمز ملایم نگه‌دارنده سرعت
		return domain.RegimeCruise, 0, math.Min(-rr, fullBrakeKgf)
	}

	// ۶. حالت عادی: شتاب‌گیری با تمام توان (تشخیص رژیم چسبندگی در برابر توان ثابت)
	te := TractiveEffortKgf(train, v, 1.0)
	vConMs := KmhToMs(TransitionSpeedKmh(train))
	if v <= vConMs {
		return domain.RegimeAccelAdhesion, te, 0
	}
	return domain.RegimeAccelPower, te, 0
}

func segmentAt(route domain.TrackRoute, s float64) domain.TrackSegment {
	for _, sg := range route.Segments {
		if s >= sg.StartM && s <= sg.EndM {
			return sg
		}
	}
	return route.Segments[len(route.Segments)-1]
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

package physics

import "github.com/raminfathi/railmotion/internal/domain"

// DefaultDavisCoeffs ضرایب استاندارد مرجع دیویس بر اساس جدول اسلاید ۹
func DefaultDavisCoeffs(cat domain.VehicleCategory) domain.DavisCoeffs {
	switch cat {
	case domain.CategoryLocomotive, domain.CategoryEMU:
		return domain.DavisCoeffs{A: 0.65, B: 13.2, C: 0.00931, D: 0.00453, AreaM2: 12.3}
	case domain.CategoryFreightWagon:
		return domain.DavisCoeffs{A: 0.65, B: 13.2, C: 0.01395, D: 0.000944, AreaM2: 8.6}
	case domain.CategoryPassengerWagon:
		return domain.DavisCoeffs{A: 0.65, B: 13.2, C: 0.00931, D: 0.000642, AreaM2: 8.6}
	default:
		return domain.DavisCoeffs{A: 0.65, B: 13.2, C: 0.00931, D: 0.000642, AreaM2: 8.6}
	}
}

// VehicleDavisSpecific محاسبه مقاومت ویژه یک وسیله نقلیه بر حسب kgf/ton در سرعت vKmh
// R_w = A + B/W + C*v + (D*a)/(W*n) * v^2
func VehicleDavisSpecific(d domain.DavisCoeffs, vehicleMassTon float64, axles int, vKmh float64) float64 {
	if vehicleMassTon <= 0 || axles <= 0 {
		return 0
	}
	axleLoadW := vehicleMassTon / float64(axles)
	aeroTerm := (d.D * d.AreaM2) / (axleLoadW * float64(axles))
	return d.A + (d.B / axleLoadW) + d.C*vKmh + aeroTerm*vKmh*vKmh
}

// CurveSpecificResistance مقاومت ویژه قوس بر حسب kgf/ton: w_curve = 700 / R
func CurveSpecificResistance(curveRadiusM float64) float64 {
	if curveRadiusM <= 0 {
		return 0
	}
	return CurveResistNumerator / curveRadiusM
}

// ResistanceCoeffsMS ضرایب q0, q1, q2 در معادله R_r(v, i) = q0 + q1*v + q2*v^2 (با v بر حسب m/s و خروجی kgf)
type ResistanceCoeffsMS struct {
	Q0 float64 // kgf
	Q1 float64 // kgf / (m/s)
	Q2 float64 // kgf / (m/s)^2
}

// ResistanceCoeffsKmh ضرایب q0, q1, q2 با سرعت بر حسب km/h (برای معادله درجه ۳ سرعت تعادل در اسلاید ۶)
type ResistanceCoeffsKmh struct {
	Q0 float64 // kgf
	Q1 float64 // kgf / (km/h)
	Q2 float64 // kgf / (km/h)^2
}

// ComputeResistanceCoeffsKmh محاسبه دقیق ضرایب مقاومت کل قطار بر حسب km/h
func ComputeResistanceCoeffsKmh(train domain.TrainConsist, gradePermille, curveRadiusM float64) ResistanceCoeffsKmh {
	p := train.TotalLocoMassTon()
	q := train.TotalWagonMassTon()
	m := p + q

	nLTotal := float64(train.NumLocomotives * train.Locomotive.Axles)
	nWTotal := float64(train.NumWagons * train.Wagon.Axles)

	wCurve := CurveSpecificResistance(curveRadiusM)

	// ترم ثابت: m*A (با تفکیک A لکوموتیو و واگن) + (N_w*n_w*B_w + N_L*n_L*B_L) + m*(i + w_curve)
	q0 := p*train.Locomotive.Davis.A +
		q*train.Wagon.Davis.A +
		nLTotal*train.Locomotive.Davis.B +
		nWTotal*train.Wagon.Davis.B +
		m*(gradePermille+wCurve)

	// ترم خطی سرعت (بر حسب km/h)
	q1 := p*train.Locomotive.Davis.C + q*train.Wagon.Davis.C

	// ترم درجه دوم آیرودینامیک (بر حسب km/h)
	daL := train.Locomotive.Davis.D * train.Locomotive.Davis.AreaM2
	daW := train.Wagon.Davis.D * train.Wagon.Davis.AreaM2
	q2 := float64(train.NumLocomotives)*daL + float64(train.NumWagons)*daW

	return ResistanceCoeffsKmh{
		Q0: q0,
		Q1: q1,
		Q2: q2,
	}
}

// ComputeResistanceCoeffsMS تبدیل ضرایب مقاومت به واحد m/s با ضرب در 3.6 و 12.96 (مطابق اسلاید ۱)
func ComputeResistanceCoeffsMS(train domain.TrainConsist, gradePermille, curveRadiusM float64) ResistanceCoeffsMS {
	kmh := ComputeResistanceCoeffsKmh(train, gradePermille, curveRadiusM)
	return ResistanceCoeffsMS{
		Q0: kmh.Q0,
		Q1: KmhPerMs * kmh.Q1,
		Q2: KmhPerMsSquared * kmh.Q2,
	}
}

// TotalResistanceKgf محاسبه کل نیروی مقاوم قطار R_r (بر حسب kgf) در سرعت vMs (بر حسب m/s)
func TotalResistanceKgf(train domain.TrainConsist, vMs, gradePermille, curveRadiusM float64) float64 {
	if vMs < 0 {
		vMs = 0
	}
	c := ComputeResistanceCoeffsMS(train, gradePermille, curveRadiusM)
	return c.Q0 + c.Q1*vMs + c.Q2*vMs*vMs
}

// TotalResistanceAdvancedKgf محاسبه نیروی مقاوم پیشرفته با احتساب:
// 1) شیب و مقاومت قوس انتگرالی در طول قطار (EffectiveTrackState)
// 2) ضریب تشدید آیرودینامیک تونل روی ترم q2
// 3) باد روبه‌رو یا موافق (HeadwindKmh)
func TotalResistanceAdvancedKgf(
	train domain.TrainConsist,
	vMs float64,
	track EffectiveTrackState,
	env domain.EnvironmentConfig,
) float64 {
	if vMs < 0 {
		vMs = 0
	}

	p := train.TotalLocoMassTon()
	q := train.TotalWagonMassTon()
	m := p + q

	nLTotal := float64(train.NumLocomotives * train.Locomotive.Axles)
	nWTotal := float64(train.NumWagons * train.Wagon.Axles)

	q0 := p*train.Locomotive.Davis.A +
		q*train.Wagon.Davis.A +
		nLTotal*train.Locomotive.Davis.B +
		nWTotal*train.Wagon.Davis.B +
		m*(track.GradePermille+track.CurveResistKgfTon)

	q1Ms := KmhPerMs * (p*train.Locomotive.Davis.C + q*train.Wagon.Davis.C)

	daL := train.Locomotive.Davis.D * train.Locomotive.Davis.AreaM2
	daW := train.Wagon.Davis.D * train.Wagon.Davis.AreaM2
	q2Ms := KmhPerMsSquared * (float64(train.NumLocomotives)*daL + float64(train.NumWagons)*daW)

	tunnelFactor := track.TunnelAeroFactor
	if tunnelFactor < 1.0 {
		tunnelFactor = 1.0
	}

	vRel := vMs + KmhToMs(env.HeadwindKmh)
	if vRel < 0 {
		vRel = 0
	}

	return q0 + q1Ms*vMs + tunnelFactor*q2Ms*vRel*vRel
}

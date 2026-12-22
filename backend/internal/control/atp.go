package control

import (
	"math"
	"sort"

	"github.com/raminfathi/railmotion/internal/domain"
	"github.com/raminfathi/railmotion/internal/physics"
)

// ATPStatus represents the ETCS/ATP supervision state in the cab DMI.
type ATPStatus string

const (
	ATPNormal    ATPStatus = "normal"
	ATPOverspeed ATPStatus = "overspeed"
	ATPWarning   ATPStatus = "warning"
	ATPSBIActive ATPStatus = "sbi_active"
	ATPEBIActive ATPStatus = "ebi_active"
)

// ATPCurvePoint holds ETCS SUBSET-026 speed supervision ceilings at a given track position.
// Strict monotonic ordering holds at every position:
//
//	Indication <= Permitted <= Warning <= SBI <= EBI <= EBD (on braking approaches)
type ATPCurvePoint struct {
	PositionM     float64 `json:"position_m"`
	MRSPKmh       float64 `json:"mrsp_kmh"`                 // Most Restrictive Speed Profile (incl. active TSRs)
	IndicationKmh float64 `json:"indication_kmh,omitempty"` // I: Driver brake-start advisory curve
	PermittedKmh  float64 `json:"permitted_kmh"`            // P: Driver target ceiling
	WarningKmh    float64 `json:"warning_kmh"`              // W: Audible/visual warning ceiling
	SBIKmh        float64 `json:"sbi_kmh"`                  // SBI: Service Brake Intervention
	EBIKmh        float64 `json:"ebi_kmh"`                  // EBI: Emergency Brake Intervention
	EBDKmh        float64 `json:"ebd_kmh,omitempty"`        // EBD: Physical Emergency Brake Deceleration curve
}

// ATPConfig configures ETCS SUBSET-026 braking curve margins and reaction times.
type ATPConfig struct {
	StepM             float64                  `json:"step_m"`                        // Spatial sampling step (default 25 m)
	EBIBuildupTimeS   float64                  `json:"ebi_buildup_time_s"`            // T_be: emergency brake build-up time (default 2.0 s)
	SBIBuildupTimeS   float64                  `json:"sbi_buildup_time_s"`            // T_bs: service brake intervention margin (default 3.5 s)
	WarningMarginS    float64                  `json:"warning_margin_s,omitempty"`    // T_warning before SBI (default 2.0 s)
	PermittedMarginS  float64                  `json:"permitted_margin_s"`            // T_driver margin before SBI (default 4.0 s)
	IndicationMarginS float64                  `json:"indication_margin_s,omitempty"` // T_ind before Permitted (default 4.0 s)
	WarningMarginKmh  float64                  `json:"warning_margin_kmh"`            // CSM warning offset above MRSP (default 3.0 km/h)
	SBIOffsetKmh      float64                  `json:"sbi_offset_kmh"`                // CSM SBI offset above MRSP (default 5.0 km/h)
	EBIOffsetKmh      float64                  `json:"ebi_offset_kmh"`                // CSM EBI offset above MRSP (default 8.0 km/h)
	Environment       domain.EnvironmentConfig `json:"environment,omitempty"`         // Rail adhesion / weather conditions
}

// DefaultATPConfig returns standard ETCS SUBSET-026–inspired supervision parameters.
func DefaultATPConfig() ATPConfig {
	return ATPConfig{
		StepM:             25.0,
		EBIBuildupTimeS:   2.0,
		SBIBuildupTimeS:   3.5,
		WarningMarginS:    2.0,
		PermittedMarginS:  4.0,
		IndicationMarginS: 4.0,
		WarningMarginKmh:  3.0,
		SBIOffsetKmh:      5.0,
		EBIOffsetKmh:      8.0,
	}
}

// ComputeATPCurves generates ETCS SUBSET-026 braking supervision curves
// (EBD -> EBI -> SBI -> Warning -> Permitted -> Indication) across all station stops,
// speed drops, active TSRs, and End-of-Authority.
func ComputeATPCurves(train domain.TrainConsist, route domain.TrackRoute, cfg ATPConfig) []ATPCurvePoint {
	return computeATPCurvesInternal(train, route, cfg, route.TotalLengthM(), true)
}

// ComputeATPCurvesForEOA computes dynamic Movement Authority (MA) supervision curves
// terminating at a specific End-of-Authority (eoaM), without freezing already-visited stops.
func ComputeATPCurvesForEOA(train domain.TrainConsist, route domain.TrackRoute, cfg ATPConfig, eoaM float64) []ATPCurvePoint {
	totalDist := route.TotalLengthM()
	if eoaM <= 0 || eoaM > totalDist {
		eoaM = totalDist
	}
	return computeATPCurvesInternal(train, route, cfg, eoaM, false)
}

func computeATPCurvesInternal(
	train domain.TrainConsist,
	route domain.TrackRoute,
	cfg ATPConfig,
	eoaM float64,
	includeAllStationStops bool,
) []ATPCurvePoint {
	if cfg.StepM <= 0 {
		cfg.StepM = 25.0
	}
	if cfg.WarningMarginS <= 0 {
		cfg.WarningMarginS = 2.0
	}
	if cfg.IndicationMarginS <= 0 {
		cfg.IndicationMarginS = 4.0
	}

	totalDist := route.TotalLengthM()
	if totalDist <= 0 || len(route.Segments) == 0 {
		return nil
	}

	trainLen := train.TotalLengthM()
	n := int(math.Ceil(totalDist/cfg.StepM)) + 1
	curves := make([]ATPCurvePoint, n)
	mrspMs := make([]float64, n)

	// 1. Static MRSP (includes distributed tail-end speed release + active TSRs)
	for i := 0; i < n; i++ {
		pos := math.Min(float64(i)*cfg.StepM, totalDist)
		eff := physics.EffectiveTrackProfile(route, pos, trainLen)
		mrsp := eff.SpeedLimitKmh
		if train.Locomotive.MaxSpeedKmh > 0 && train.Locomotive.MaxSpeedKmh < mrsp {
			mrsp = train.Locomotive.MaxSpeedKmh
		}
		mrspMs[i] = physics.KmhToMs(mrsp)
		curves[i] = ATPCurvePoint{
			PositionM:     pos,
			MRSPKmh:       mrsp,
			IndicationKmh: mrsp,
			PermittedKmh:  mrsp,
			WarningKmh:    mrsp + cfg.WarningMarginKmh,
			SBIKmh:        mrsp + cfg.SBIOffsetKmh,
			EBIKmh:        mrsp + cfg.EBIOffsetKmh,
			EBDKmh:        mrsp + cfg.EBIOffsetKmh,
		}
	}

	// Determine End-of-Authority index and per-leg stop boundaries
	eoaIdx := int(math.Round(eoaM / cfg.StepM))
	if eoaIdx < 0 {
		eoaIdx = 0
	}
	if eoaIdx >= n {
		eoaIdx = n - 1
	}

	// Zero out everything at and beyond EOA
	for i := eoaIdx; i < n; i++ {
		curves[i].IndicationKmh = 0
		curves[i].PermittedKmh = 0
		curves[i].WarningKmh = 0
		curves[i].SBIKmh = 0
		curves[i].EBIKmh = 0
		curves[i].EBDKmh = 0
	}

	// Build sorted stop boundaries strictly inside (0, eoaIdx)
	legEnds := make([]int, 0, len(route.Stations)+1)
	if includeAllStationStops {
		stopIdxs := make([]int, 0, len(route.Stations))
		for _, st := range route.Stations {
			idx := int(math.Round(st.PositionM / cfg.StepM))
			if idx > 0 && idx < eoaIdx {
				stopIdxs = append(stopIdxs, idx)
			}
		}
		sort.Ints(stopIdxs)
		for _, idx := range stopIdxs {
			if len(legEnds) == 0 || legEnds[len(legEnds)-1] != idx {
				legEnds = append(legEnds, idx)
			}
		}
	}
	legEnds = append(legEnds, eoaIdx)

	me := train.EffectiveMassKg()
	mTotalKg := train.TotalMassTon() * 1000.0
	effServiceBeta := physics.EffectiveBrakeBeta(train, false, cfg.Environment)
	effEmergencyBeta := physics.EffectiveBrakeBeta(train, true, cfg.Environment)

	// Guaranteed braking deceleration (conservative: ignores aero drag at v>0, includes distributed grade/curve)
	brakeDecelAt := func(pos, beta float64) float64 {
		eff := physics.EffectiveTrackProfile(route, pos, trainLen)
		rrZero := physics.TotalResistanceAdvancedKgf(train, 0, eff, domain.EnvironmentConfig{})
		netKgf := mTotalKg*beta + rrZero
		decel := (physics.GravityMS2 * netKgf) / me
		if decel < 0.12 {
			decel = 0.12
		}
		return decel
	}

	// Time shifts per ETCS SUBSET-026 hierarchy:
	// EBD -> shift(tEBI) -> EBI -> shift(tSBI) -> SBI -> shift(tWarn) -> W -> shift(tPerm) -> P -> shift(tInd) -> I
	tEBI := math.Max(0, cfg.EBIBuildupTimeS)
	tSBI := math.Max(tEBI, cfg.SBIBuildupTimeS)
	tWarn := tSBI + math.Min(cfg.WarningMarginS, math.Max(0.5, cfg.PermittedMarginS*0.5))
	tPerm := tSBI + math.Max(cfg.WarningMarginS+0.5, cfg.PermittedMarginS)
	tInd := tPerm + math.Max(1.0, cfg.IndicationMarginS)

	// 2. For each inter-station leg [legStart, legEnd], compute pure kinematic EBD & SBD backward,
	//    then apply exact SUBSET-026 spatial-time shifting (v <= base(s + v * t_shift)).
	legStart := 0
	for _, legEnd := range legEnds {
		if legEnd <= legStart {
			continue
		}
		legLen := legEnd - legStart + 1
		ebdMs := make([]float64, legLen)
		sbdMs := make([]float64, legLen)

		// Initialize kinematic base profiles from MRSP (with zero target at legEnd)
		for k := 0; k < legLen; k++ {
			gi := legStart + k
			ebdMs[k] = mrspMs[gi] + physics.KmhToMs(cfg.EBIOffsetKmh)
			sbdMs[k] = mrspMs[gi]
		}
		ebdMs[legLen-1] = 0
		sbdMs[legLen-1] = 0

		// Pure kinematic backward integration (no reaction-time dilution!)
		for k := legLen - 2; k >= 0; k-- {
			gi := legStart + k
			ds := curves[gi+1].PositionM - curves[gi].PositionM
			if ds <= 0 {
				continue
			}
			midPos := 0.5 * (curves[gi].PositionM + curves[gi+1].PositionM)

			aEB := brakeDecelAt(midPos, effEmergencyBeta)
			vEB := math.Sqrt(ebdMs[k+1]*ebdMs[k+1] + 2.0*aEB*ds)
			if vEB < ebdMs[k] {
				ebdMs[k] = vEB
			}

			aSB := brakeDecelAt(midPos, effServiceBeta)
			vSB := math.Sqrt(sbdMs[k+1]*sbdMs[k+1] + 2.0*aSB*ds)
			if vSB < sbdMs[k] {
				sbdMs[k] = vSB
			}
		}

		// Apply exact ETCS SUBSET-026 time shifts at every point in the leg
		for k := 0; k < legLen; k++ {
			gi := legStart + k
			// Preserve the intermediate station stop (v=0) at the boundary between legs
			if legStart > 0 && k == 0 {
				continue
			}
			if k == legLen-1 {
				curves[gi].EBDKmh = 0
				curves[gi].EBIKmh = 0
				curves[gi].SBIKmh = 0
				curves[gi].WarningKmh = 0
				curves[gi].PermittedKmh = 0
				curves[gi].IndicationKmh = 0
				continue
			}

			mrsp := curves[gi].MRSPKmh
			ceilEBI := physics.KmhToMs(mrsp + cfg.EBIOffsetKmh)
			ceilSBI := physics.KmhToMs(mrsp + cfg.SBIOffsetKmh)
			ceilWarn := physics.KmhToMs(mrsp + cfg.WarningMarginKmh)
			ceilPerm := mrspMs[gi]

			vEBD := ebdMs[k]
			vEBI := solveTimeShiftedCurve(ebdMs, k, cfg.StepM, tEBI, ceilEBI)
			vSBI := math.Min(
				solveTimeShiftedCurve(sbdMs, k, cfg.StepM, tSBI, ceilSBI),
				solveTimeShiftedCurve(ebdMs, k, cfg.StepM, tSBI, ceilSBI),
			)
			vWarn := solveTimeShiftedCurve(sbdMs, k, cfg.StepM, tWarn, ceilWarn)
			vPerm := solveTimeShiftedCurve(sbdMs, k, cfg.StepM, tPerm, ceilPerm)
			vInd := solveTimeShiftedCurve(sbdMs, k, cfg.StepM, tInd, ceilPerm)

			ebdKmh := physics.MsToKmh(vEBD)
			ebiKmh := physics.MsToKmh(vEBI)
			sbiKmh := physics.MsToKmh(vSBI)
			warnKmh := physics.MsToKmh(vWarn)
			permKmh := physics.MsToKmh(vPerm)
			indKmh := physics.MsToKmh(vInd)

			// Preserve strict ETCS hierarchy: Indication <= Permitted <= Warning <= SBI <= EBI <= EBD
			if ebiKmh > ebdKmh {
				ebiKmh = ebdKmh
			}
			if sbiKmh > ebiKmh-0.8 {
				sbiKmh = math.Max(0, ebiKmh-0.8)
			}
			if warnKmh > sbiKmh-0.5 {
				warnKmh = math.Max(0, sbiKmh-0.5)
			}
			if permKmh > warnKmh {
				permKmh = warnKmh
			}
			if permKmh > sbiKmh-1.0 {
				permKmh = math.Max(0, sbiKmh-1.0)
			}
			if indKmh > permKmh {
				indKmh = permKmh
			}

			curves[gi].EBDKmh = ebdKmh
			curves[gi].EBIKmh = ebiKmh
			curves[gi].SBIKmh = sbiKmh
			curves[gi].WarningKmh = warnKmh
			curves[gi].PermittedKmh = permKmh
			curves[gi].IndicationKmh = indKmh
		}

		legStart = legEnd
	}

	return curves
}

// solveTimeShiftedCurve finds the largest v in [0, ceilingMs] satisfying:
//
//	v <= min_{x in [s_k, s_k + v * tShiftS]} baseCurveMs(x)
//
// Taking the minimum across the entire lookahead interval [s_k, s_k + v*tShiftS] guarantees
// monotonicity, preserves full v*tShiftS reaction margins on non-zero speed drops,
// and never skips over short Temporary Speed Restrictions (TSRs).
func solveTimeShiftedCurve(baseCurveMs []float64, k int, stepM, tShiftS, ceilingMs float64) float64 {
	if ceilingMs <= 0 || k >= len(baseCurveMs)-1 {
		return 0
	}
	if tShiftS <= 0 {
		return math.Min(ceilingMs, baseCurveMs[k])
	}

	minAhead := func(distM float64) float64 {
		if distM <= 0 {
			return baseCurveMs[k]
		}
		lastIdx := len(baseCurveMs) - 1
		steps := distM / stepM
		endFloat := float64(k) + steps
		if endFloat >= float64(lastIdx) {
			return 0 // Reaches or crosses leg End-of-Authority (v=0)
		}
		endIdx := int(math.Floor(endFloat))
		frac := endFloat - float64(endIdx)
		endVal := baseCurveMs[endIdx] + frac*(baseCurveMs[endIdx+1]-baseCurveMs[endIdx])

		minV := math.Min(baseCurveMs[k], endVal)
		for idx := k + 1; idx <= endIdx; idx++ {
			if baseCurveMs[idx] < minV {
				minV = baseCurveMs[idx]
			}
		}
		return minV
	}

	// Fast path for flat CSM regions (~90% of track points)
	if minAhead(ceilingMs*tShiftS) >= ceilingMs {
		return ceilingMs
	}

	lo := 0.0
	hi := ceilingMs
	for iter := 0; iter < 20; iter++ {
		mid := 0.5 * (lo + hi)
		if minAhead(mid*tShiftS) >= mid {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

// SampleATPCurve interpolates the ETCS supervision ceilings at any track position s.
func SampleATPCurve(curves []ATPCurvePoint, s float64) ATPCurvePoint {
	if len(curves) == 0 {
		return ATPCurvePoint{}
	}
	if s <= curves[0].PositionM {
		return curves[0]
	}
	last := curves[len(curves)-1]
	if s >= last.PositionM {
		return last
	}

	step := curves[1].PositionM - curves[0].PositionM
	if step <= 0 {
		return curves[0]
	}
	idx := int(math.Floor(s / step))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(curves)-1 {
		return last
	}

	c0 := curves[idx]
	c1 := curves[idx+1]
	span := c1.PositionM - c0.PositionM
	if span <= 0 {
		return c0
	}
	alpha := (s - c0.PositionM) / span

	return ATPCurvePoint{
		PositionM:     s,
		MRSPKmh:       c0.MRSPKmh + alpha*(c1.MRSPKmh-c0.MRSPKmh),
		IndicationKmh: c0.IndicationKmh + alpha*(c1.IndicationKmh-c0.IndicationKmh),
		PermittedKmh:  c0.PermittedKmh + alpha*(c1.PermittedKmh-c0.PermittedKmh),
		WarningKmh:    c0.WarningKmh + alpha*(c1.WarningKmh-c0.WarningKmh),
		SBIKmh:        c0.SBIKmh + alpha*(c1.SBIKmh-c0.SBIKmh),
		EBIKmh:        c0.EBIKmh + alpha*(c1.EBIKmh-c0.EBIKmh),
		EBDKmh:        c0.EBDKmh + alpha*(c1.EBDKmh-c0.EBDKmh),
	}
}

// EvaluateATPSupervision evaluates active ETCS status with hysteresis for brake release.
func EvaluateATPSupervision(point ATPCurvePoint, vKmh float64, prevStatus ATPStatus) ATPStatus {
	// Release hysteresis: once EBI/SBI is active, keep intervention until speed drops below Permitted
	if prevStatus == ATPEBIActive {
		if vKmh > point.PermittedKmh {
			return ATPEBIActive
		}
	}
	if prevStatus == ATPSBIActive {
		if vKmh >= point.EBIKmh {
			return ATPEBIActive
		}
		if vKmh > point.PermittedKmh {
			return ATPSBIActive
		}
	}

	switch {
	case vKmh >= point.EBIKmh && point.EBIKmh > 0:
		return ATPEBIActive
	case vKmh >= point.SBIKmh && point.SBIKmh > 0:
		return ATPSBIActive
	case vKmh >= point.WarningKmh && point.WarningKmh > 0:
		return ATPWarning
	case vKmh > point.PermittedKmh:
		return ATPOverspeed
	default:
		return ATPNormal
	}
}

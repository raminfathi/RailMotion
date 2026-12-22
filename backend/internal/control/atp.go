package control

import (
	"math"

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

// ATPCurvePoint holds ETCS speed supervision ceilings at a given track position.
type ATPCurvePoint struct {
	PositionM    float64 `json:"position_m"`
	MRSPKmh      float64 `json:"mrsp_kmh"`      // Most Restrictive Speed Profile
	PermittedKmh float64 `json:"permitted_kmh"` // V_perm (driver target ceiling)
	WarningKmh   float64 `json:"warning_kmh"`   // V_warn (audible/visual warning)
	SBIKmh       float64 `json:"sbi_kmh"`       // Service Brake Intervention
	EBIKmh       float64 `json:"ebi_kmh"`       // Emergency Brake Intervention
}

// ATPConfig configures ETCS braking curve margins and reaction times.
type ATPConfig struct {
	StepM            float64 `json:"step_m"`             // Spatial sampling step (default 25 m)
	EBIBuildupTimeS  float64 `json:"ebi_buildup_time_s"` // Brake build-up/reaction time for EBI (default 2.0 s)
	SBIBuildupTimeS  float64 `json:"sbi_buildup_time_s"` // Additional reaction margin for SBI (default 3.5 s)
	PermittedMarginS float64 `json:"permitted_margin_s"` // Driver reaction margin before SBI (default 4.0 s)
	WarningMarginKmh float64 `json:"warning_margin_kmh"` // Speed offset above Permitted (default 3.0 km/h)
	SBIOffsetKmh     float64 `json:"sbi_offset_kmh"`     // Ceiling offset above MRSP for SBI (default 5.0 km/h)
	EBIOffsetKmh     float64 `json:"ebi_offset_kmh"`     // Ceiling offset above MRSP for EBI (default 8.0 km/h)
}

// DefaultATPConfig returns standard ETCS-inspired supervision parameters.
func DefaultATPConfig() ATPConfig {
	return ATPConfig{
		StepM:            25.0,
		EBIBuildupTimeS:  2.0,
		SBIBuildupTimeS:  3.5,
		PermittedMarginS: 4.0,
		WarningMarginKmh: 3.0,
		SBIOffsetKmh:     5.0,
		EBIOffsetKmh:     8.0,
	}
}

// ComputeATPCurves generates ETCS/ATP braking supervision curves (Permitted, Warning, SBI, EBI)
// via backward spatial integration from all speed drops, station stops, and end-of-authority.
func ComputeATPCurves(train domain.TrainConsist, route domain.TrackRoute, cfg ATPConfig) []ATPCurvePoint {
	if cfg.StepM <= 0 {
		cfg.StepM = 25.0
	}
	totalDist := route.TotalLengthM()
	if totalDist <= 0 || len(route.Segments) == 0 {
		return nil
	}

	n := int(math.Ceil(totalDist/cfg.StepM)) + 1
	curves := make([]ATPCurvePoint, n)

	// 1. Initialize static MRSP (Most Restrictive Speed Profile) and ceiling offsets
	for i := 0; i < n; i++ {
		pos := math.Min(float64(i)*cfg.StepM, totalDist)
		seg := segmentAt(route, pos)
		mrsp := seg.SpeedLimitKmh
		if train.Locomotive.MaxSpeedKmh > 0 && train.Locomotive.MaxSpeedKmh < mrsp {
			mrsp = train.Locomotive.MaxSpeedKmh
		}
		curves[i] = ATPCurvePoint{
			PositionM:    pos,
			MRSPKmh:      mrsp,
			PermittedKmh: mrsp,
			WarningKmh:   mrsp + cfg.WarningMarginKmh,
			SBIKmh:       mrsp + cfg.SBIOffsetKmh,
			EBIKmh:       mrsp + cfg.EBIOffsetKmh,
		}
	}

	// Set target speed = 0 at End-of-Authority (route end) and station stops
	curves[n-1].PermittedKmh = 0
	curves[n-1].WarningKmh = 0
	curves[n-1].SBIKmh = 0
	curves[n-1].EBIKmh = 0

	for _, st := range route.Stations {
		idx := int(math.Round(st.PositionM / cfg.StepM))
		if idx >= 0 && idx < n {
			curves[idx].PermittedKmh = 0
			curves[idx].WarningKmh = 0
			curves[idx].SBIKmh = 0
			curves[idx].EBIKmh = 0
		}
	}

	me := train.EffectiveMassKg()
	mTotalKg := train.TotalMassTon() * 1000.0

	// Helper to compute backward braking deceleration (m/s^2) at position pos.
	// Uses guaranteed brake force + grade/curve effect (conservative: neglects aerodynamic drag).
	brakeDecelAt := func(pos, beta float64) float64 {
		seg := segmentAt(route, pos)
		// Base static resistance q0 at v=0 already includes grade + curve + bearing resistance
		rrZero := physics.TotalResistanceKgf(train, 0, seg.GradePermille, seg.CurveRadiusM)
		netKgf := mTotalKg*beta + rrZero
		decel := (physics.GravityMS2 * netKgf) / me
		if decel < 0.15 {
			decel = 0.15
		}
		return decel
	}

	// 2. Backward spatial pass for EBI and SBI braking curves
	for i := n - 2; i >= 0; i-- {
		ds := curves[i+1].PositionM - curves[i].PositionM
		if ds <= 0 {
			continue
		}
		midPos := 0.5 * (curves[i].PositionM + curves[i+1].PositionM)

		// EBI curve integration: v_i^2 = v_{i+1}^2 + 2 * a_eb * ds_eff
		// Account for brake build-up reaction distance: v_i * t_eb_buildup
		aEB := brakeDecelAt(midPos, train.EmergencyBrakeBeta)
		vNextEB := physics.KmhToMs(curves[i+1].EBIKmh)
		vEB := solveSpeedWithReaction(vNextEB, aEB, ds, cfg.EBIBuildupTimeS)
		vEBKmh := physics.MsToKmh(vEB)
		if vEBKmh < curves[i].EBIKmh {
			curves[i].EBIKmh = vEBKmh
		}

		// SBI curve integration using service brake beta + SBI reaction margin
		aSB := brakeDecelAt(midPos, train.ServiceBrakeBeta)
		vNextSB := physics.KmhToMs(curves[i+1].SBIKmh)
		vSB := solveSpeedWithReaction(vNextSB, aSB, ds, cfg.SBIBuildupTimeS)
		vSBKmh := physics.MsToKmh(vSB)
		if vSBKmh < curves[i].SBIKmh {
			curves[i].SBIKmh = vSBKmh
		}

		// Permitted curve integration with additional driver warning/indication reaction margin
		vNextPerm := physics.KmhToMs(curves[i+1].PermittedKmh)
		vPerm := solveSpeedWithReaction(vNextPerm, aSB, ds, cfg.SBIBuildupTimeS+cfg.PermittedMarginS)
		vPermKmh := physics.MsToKmh(vPerm)
		if vPermKmh < curves[i].PermittedKmh {
			curves[i].PermittedKmh = vPermKmh
		}

		// Enforce strict monotonic ordering: Permitted <= Warning <= SBI <= EBI
		if curves[i].SBIKmh > curves[i].EBIKmh-1.0 {
			curves[i].SBIKmh = math.Max(0, curves[i].EBIKmh-1.0)
		}
		if curves[i].PermittedKmh > curves[i].SBIKmh-1.0 {
			curves[i].PermittedKmh = math.Max(0, curves[i].SBIKmh-1.0)
		}
		warn := curves[i].PermittedKmh + cfg.WarningMarginKmh
		if warn > curves[i].SBIKmh-0.5 {
			warn = math.Max(curves[i].PermittedKmh, curves[i].SBIKmh-0.5)
		}
		curves[i].WarningKmh = warn
	}

	return curves
}

// solveSpeedWithReaction solves the backward kinematic equation over spatial step ds
// including reaction/build-up time tReact:
//
//	(v^2 - vNext^2) / (2 * a) + (v - vNext) * tReact_step = ds  (bounded smoothly)
//
// Using local effective reaction scaling so each ds step stays consistent with total reaction distance.
func solveSpeedWithReaction(vNextMs, decelMS2, ds, tReactS float64) float64 {
	// Direct braking step without reaction dilution when approaching target speed
	// Total braking + reaction distance from speed v to 0 is v^2/(2a) + v*tReact.
	// Differentiating wrt v gives: (v/a + tReact) * dv = ds => we solve v^2/(2a) + v*tReact = dNext + ds
	dNext := (vNextMs*vNextMs)/(2.0*decelMS2) + vNextMs*tReactS
	dTotal := dNext + ds

	// Solve quadratic: (1/(2a))*v^2 + tReact*v - dTotal = 0
	aCoeff := 0.5 / decelMS2
	disc := tReactS*tReactS + 4.0*aCoeff*dTotal
	if disc < 0 {
		return vNextMs
	}
	v := (-tReactS + math.Sqrt(disc)) / (2.0 * aCoeff)
	if v < vNextMs {
		return vNextMs
	}
	return v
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
		PositionM:    s,
		MRSPKmh:      c0.MRSPKmh + alpha*(c1.MRSPKmh-c0.MRSPKmh),
		PermittedKmh: c0.PermittedKmh + alpha*(c1.PermittedKmh-c0.PermittedKmh),
		WarningKmh:   c0.WarningKmh + alpha*(c1.WarningKmh-c0.WarningKmh),
		SBIKmh:       c0.SBIKmh + alpha*(c1.SBIKmh-c0.SBIKmh),
		EBIKmh:       c0.EBIKmh + alpha*(c1.EBIKmh-c0.EBIKmh),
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

func segmentAt(route domain.TrackRoute, s float64) domain.TrackSegment {
	for _, sg := range route.Segments {
		if s >= sg.StartM && s <= sg.EndM {
			return sg
		}
	}
	return route.Segments[len(route.Segments)-1]
}

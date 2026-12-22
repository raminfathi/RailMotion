package physics

import (
	"math"

	"github.com/raminfathi/railmotion/internal/domain"
)

const DefaultTunnelAeroFactor = 1.8

// EffectiveTrackState represents spatially integrated track geometry and speed limits
// distributed across the full physical train length [s - L_train, s].
type EffectiveTrackState struct {
	GradePermille         float64
	CurveResistKgfTon     float64
	EffectiveCurveRadiusM float64
	SpeedLimitKmh         float64
	TunnelFraction        float64
	TunnelAeroFactor      float64
	InTunnel              bool
	TSRActive             bool
}

// SegmentAt returns the track segment containing longitudinal position s (meters).
func SegmentAt(route domain.TrackRoute, s float64) domain.TrackSegment {
	if len(route.Segments) == 0 {
		return domain.TrackSegment{}
	}
	if s <= route.Segments[0].StartM {
		return route.Segments[0]
	}
	for _, sg := range route.Segments {
		if s >= sg.StartM && s <= sg.EndM {
			return sg
		}
	}
	return route.Segments[len(route.Segments)-1]
}

// EffectiveTrackProfile computes the exact piecewise-integrated grade, curve resistance,
// tunnel aerodynamic factor, and tail-cleared speed limit over [headPosM - trainLengthM, headPosM].
//
// Tail-End Speed Release: when moving from a lower to a higher speed limit, SpeedLimitKmh
// stays restricted until the tail of the train (headPosM - trainLengthM) clears the slower segment.
func EffectiveTrackProfile(route domain.TrackRoute, headPosM, trainLengthM float64) EffectiveTrackState {
	if len(route.Segments) == 0 {
		return EffectiveTrackState{TunnelAeroFactor: 1.0}
	}

	// Point-mass fallback when trainLengthM is not configured
	if trainLengthM <= 1e-3 {
		seg := SegmentAt(route, headPosM)
		wCurve := CurveSpecificResistance(seg.CurveRadiusM)
		tFactor := 1.0
		tFrac := 0.0
		if seg.IsTunnel {
			tFrac = 1.0
			tFactor = segmentTunnelFactor(seg)
		}
		effSpeed, tsrActive := applyTSRs(route.TSRs, headPosM, headPosM, seg.SpeedLimitKmh)
		return EffectiveTrackState{
			GradePermille:         seg.GradePermille,
			CurveResistKgfTon:     wCurve,
			EffectiveCurveRadiusM: seg.CurveRadiusM,
			SpeedLimitKmh:         effSpeed,
			TunnelFraction:        tFrac,
			TunnelAeroFactor:      tFactor,
			InTunnel:              seg.IsTunnel,
			TSRActive:             tsrActive,
		}
	}

	totalDist := route.TotalLengthM()
	head := math.Max(0, math.Min(headPosM, totalDist))
	tail := head - trainLengthM

	var gradeWeighted float64
	var curveWeighted float64
	var tunnelFracWeighted float64
	var tunnelFactorWeighted float64
	minSpeed := math.Inf(1)

	accumulate := func(seg domain.TrackSegment, overlapLen float64) {
		if overlapLen <= 0 {
			return
		}
		gradeWeighted += seg.GradePermille * overlapLen
		curveWeighted += CurveSpecificResistance(seg.CurveRadiusM) * overlapLen
		if seg.IsTunnel {
			tunnelFracWeighted += overlapLen
			tunnelFactorWeighted += segmentTunnelFactor(seg) * overlapLen
		} else {
			tunnelFactorWeighted += 1.0 * overlapLen
		}
		if seg.SpeedLimitKmh > 0 && seg.SpeedLimitKmh < minSpeed {
			minSpeed = seg.SpeedLimitKmh
		}
	}

	// Any portion of the train behind route start (tail < 0) sits on the initial approach segment
	firstSeg := route.Segments[0]
	if tail < firstSeg.StartM {
		preOverlap := math.Min(head, firstSeg.StartM) - tail
		if preOverlap > 0 {
			accumulate(firstSeg, preOverlap)
		}
	}

	for _, seg := range route.Segments {
		if seg.EndM <= tail {
			continue
		}
		if seg.StartM >= head {
			break
		}
		ovStart := math.Max(tail, seg.StartM)
		ovEnd := math.Min(head, seg.EndM)
		if ovEnd > ovStart {
			accumulate(seg, ovEnd-ovStart)
		}
	}

	// Guard against tiny floating gaps at route end
	if math.IsInf(minSpeed, 1) {
		seg := SegmentAt(route, head)
		minSpeed = seg.SpeedLimitKmh
	}

	// Apply active Temporary Speed Restrictions (TSRs) with Tail-End Speed Release:
	// the restriction stays enforced until the train tail clears tsr.EndM.
	minSpeed, tsrActive := applyTSRs(route.TSRs, tail, head, minSpeed)

	effGrade := gradeWeighted / trainLengthM
	effCurveResist := curveWeighted / trainLengthM
	effCurveRadius := 0.0
	if effCurveResist > 1e-6 {
		effCurveRadius = CurveResistNumerator / effCurveResist
	}
	tunnelFrac := math.Max(0, math.Min(1, tunnelFracWeighted/trainLengthM))
	tunnelFactor := tunnelFactorWeighted / trainLengthM
	if tunnelFactor < 1.0 {
		tunnelFactor = 1.0
	}

	return EffectiveTrackState{
		GradePermille:         effGrade,
		CurveResistKgfTon:     effCurveResist,
		EffectiveCurveRadiusM: effCurveRadius,
		SpeedLimitKmh:         minSpeed,
		TunnelFraction:        tunnelFrac,
		TunnelAeroFactor:      tunnelFactor,
		InTunnel:              tunnelFrac > 0.05,
		TSRActive:             tsrActive,
	}
}

func applyTSRs(tsrs []domain.TemporarySpeedRestriction, tailM, headM, baseLimitKmh float64) (float64, bool) {
	eff := baseLimitKmh
	active := false
	for _, tsr := range tsrs {
		if !tsr.Active || tsr.SpeedLimitKmh <= 0 || tsr.EndM <= tsr.StartM {
			continue
		}
		// Overlap check on [tailM, headM] vs [tsr.StartM, tsr.EndM]
		if headM >= tsr.StartM && tailM <= tsr.EndM {
			if tsr.SpeedLimitKmh < eff || eff <= 0 {
				eff = tsr.SpeedLimitKmh
				active = true
			}
		}
	}
	return eff, active
}

func segmentTunnelFactor(seg domain.TrackSegment) float64 {
	if !seg.IsTunnel {
		return 1.0
	}
	if seg.TunnelFactor > 1.0 {
		return seg.TunnelFactor
	}
	return DefaultTunnelAeroFactor
}

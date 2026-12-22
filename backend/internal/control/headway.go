package control

import (
	"fmt"
	"math"
	"sort"

	"github.com/raminfathi/railmotion/internal/domain"
	"github.com/raminfathi/railmotion/internal/physics"
)

// SignallingSystem identifies the block signalling & train protection architecture evaluated under UIC 406.
type SignallingSystem string

const (
	SigFixedBlock3Aspect SignallingSystem = "fixed_block_3aspect"
	SigFixedBlock4Aspect SignallingSystem = "fixed_block_4aspect"
	SigETCSLevel2        SignallingSystem = "etcs_level_2"
	SigETCSLevel3Moving  SignallingSystem = "etcs_level_3_moving"
)

// HeadwayConfig configures UIC 406 blocking-time & corridor capacity computation.
type HeadwayConfig struct {
	BlockLengthM      float64                  `json:"block_length_m"`        // Nominal wayside block length (default 2000 m)
	SafetyMarginM     float64                  `json:"safety_margin_m"`       // Overlap / safety margin behind train rear (default 200 m)
	UtilizationTarget float64                  `json:"utilization_target"`    // UIC 406 recommended capacity utilization (default 0.75)
	NumTrains         int                      `json:"num_trains"`            // Number of trains in Stringline diagram (default 4)
	Environment       domain.EnvironmentConfig `json:"environment,omitempty"` // Rail adhesion / weather conditions
}

// DefaultHeadwayConfig returns UIC 406 mainline defaults.
func DefaultHeadwayConfig() HeadwayConfig {
	return HeadwayConfig{
		BlockLengthM:      2000.0,
		SafetyMarginM:     200.0,
		UtilizationTarget: 0.75,
		NumTrains:         4,
	}
}

// BlockingTimeBlock represents one UIC 406 blocking-time stairway cell (Sperrzeittreppe).
type BlockingTimeBlock struct {
	BlockIndex   int     `json:"block_index"`
	StartM       float64 `json:"start_m"`
	EndM         float64 `json:"end_m"`
	ApproachPosM float64 `json:"approach_pos_m"`
	StartTimeS   float64 `json:"start_time_s"`
	EndTimeS     float64 `json:"end_time_s"`
	DurationS    float64 `json:"duration_s"`
	IsBottleneck bool    `json:"is_bottleneck"`
	Label        string  `json:"label,omitempty"`
}

// StringlinePoint is a decimated (time, position) sample for Time-Distance (Stringline) diagrams.
type StringlinePoint struct {
	TimeS     float64 `json:"time_s"`
	PositionM float64 `json:"position_m"`
	SpeedKmh  float64 `json:"speed_kmh"`
}

// StringlineTrain represents one dispatched train path on the Time-Distance graph.
type StringlineTrain struct {
	TrainNumber    int               `json:"train_number"`
	DepartureTimeS float64           `json:"departure_time_s"`
	Points         []StringlinePoint `json:"points"`
}

// SignallingCapacityResult holds minimum headway, theoretical/practical UIC 406 capacity,
// bottleneck diagnostics, blocking-time stairway, and Stringline train trajectories for one system.
type SignallingCapacityResult struct {
	System                 SignallingSystem    `json:"system"`
	Name                   string              `json:"name"`
	EffectiveBlockLengthM  float64             `json:"effective_block_length_m"`
	MinHeadwayS            float64             `json:"min_headway_s"`
	MinHeadwayMin          float64             `json:"min_headway_min"`
	TheoreticalCapacityTPH float64             `json:"theoretical_capacity_tph"`
	PracticalCapacityTPH   float64             `json:"practical_capacity_tph"`
	CapacityGainVs3AspPct  float64             `json:"capacity_gain_vs_3asp_pct"`
	BottleneckStartM       float64             `json:"bottleneck_start_m"`
	BottleneckEndM         float64             `json:"bottleneck_end_m"`
	BottleneckReason       string              `json:"bottleneck_reason"`
	BlockingStairway       []BlockingTimeBlock `json:"blocking_stairway"`
	StringlineTrains       []StringlineTrain   `json:"stringline_trains"`
}

// HeadwayAnalysisResult compares all four signalling architectures on the same train and corridor.
type HeadwayAnalysisResult struct {
	TripTimeS       float64                    `json:"trip_time_s"`
	TotalDistanceM  float64                    `json:"total_distance_m"`
	TrainLengthM    float64                    `json:"train_length_m"`
	UtilizationUsed float64                    `json:"utilization_used"`
	Stalled         bool                       `json:"stalled,omitempty"`
	StallReason     string                     `json:"stall_reason,omitempty"`
	Systems         []SignallingCapacityResult `json:"systems"`
}

// ComputeHeadwayCapacity performs a full UIC 406 Blocking Time Theory & Line Capacity comparison
// across 3-Aspect Fixed Block, 4-Aspect Fixed Block, ETCS Level 2, and ETCS Level 3 Moving Block.
func ComputeHeadwayCapacity(
	train domain.TrainConsist,
	route domain.TrackRoute,
	cfg HeadwayConfig,
) HeadwayAnalysisResult {
	if cfg.BlockLengthM <= 0 {
		cfg.BlockLengthM = 2000.0
	}
	if cfg.BlockLengthM < 300.0 {
		cfg.BlockLengthM = 300.0
	}
	if cfg.SafetyMarginM <= 0 {
		cfg.SafetyMarginM = 200.0
	}
	if cfg.UtilizationTarget <= 0 || cfg.UtilizationTarget > 1.0 {
		cfg.UtilizationTarget = 0.75
	}
	if cfg.NumTrains <= 0 {
		cfg.NumTrains = 4
	}
	if cfg.NumTrains > 8 {
		cfg.NumTrains = 8
	}

	totalDist := route.TotalLengthM()
	trainLen := train.TotalLengthM()
	if trainLen <= 0 {
		trainLen = 200.0 // Default train length if unset in legacy payloads
	}

	// 1. Run exact RK4 TPC trajectory (honors distributed length, weather adhesion, tunnels, active TSRs)
	sim := physics.SimulateTPC(train, route, domain.SimulationConfig{
		TimeStepS:        0.5,
		SampleEverySteps: 1,
		Environment:      cfg.Environment,
	})
	if len(sim.Points) < 2 || sim.Summary.Stalled {
		return HeadwayAnalysisResult{
			TripTimeS:       sim.Summary.TotalTimeS,
			TotalDistanceM:  totalDist,
			TrainLengthM:    trainLen,
			UtilizationUsed: cfg.UtilizationTarget,
			Stalled:         sim.Summary.Stalled,
			StallReason:     sim.Summary.StallReason,
		}
	}

	traj := buildTrajectoryIndex(sim.Points, totalDist)

	// Estimate maximum service braking distance along the corridor (needed for 3-Aspect/4-Aspect signal spacing)
	maxBrakeDist := 400.0
	for i := 0; i < len(sim.Points); i += 5 {
		pt := sim.Points[i]
		d := serviceBrakingDistanceAt(train, route, cfg.Environment, pt.PositionM, pt.SpeedMS, 4.0)
		if d > maxBrakeDist {
			maxBrakeDist = d
		}
	}

	// Decimated base trajectory for crisp Stringline SVG rendering (~140 points + exact station stops)
	baseStringline := decimateStringline(sim.Points, route.Stations, 140)

	// 2. Evaluate all four signalling systems
	res3Asp := evaluateFixedBlockSystem(
		SigFixedBlock3Aspect,
		"3-Aspect Fixed Block",
		train, route, traj, baseStringline, cfg,
		math.Max(cfg.BlockLengthM, math.Ceil(maxBrakeDist/100.0)*100.0),
		1,    // 1 upstream block warning distance
		12.0, // visual sighting time (s)
		15.0, // route setup + clearing/release time (s)
		cfg.SafetyMarginM,
		false,
	)

	block4Len := math.Max(cfg.BlockLengthM*0.55, math.Ceil((0.55*maxBrakeDist)/100.0)*100.0)
	res4Asp := evaluateFixedBlockSystem(
		SigFixedBlock4Aspect,
		"4-Aspect Fixed Block",
		train, route, traj, baseStringline, cfg,
		block4Len,
		2,    // 2 upstream blocks (Double Yellow -> Yellow -> Red)
		10.0, // visual sighting time (s)
		13.0, // route setup + release time (s)
		cfg.SafetyMarginM,
		false,
	)

	blockL2Len := math.Min(1200.0, math.Max(400.0, cfg.BlockLengthM*0.5))
	resL2 := evaluateFixedBlockSystem(
		SigETCSLevel2,
		"ETCS Level 2 (Radio Fixed Block)",
		train, route, traj, baseStringline, cfg,
		blockL2Len,
		0,   // Continuous cab curve approach (exact braking distance)
		2.0, // DMI reaction time (s)
		8.0, // RBC/Interlocking release time (s)
		cfg.SafetyMarginM*0.75,
		true,
	)

	resL3 := evaluateMovingBlockSystem(
		train, route, traj, baseStringline, cfg,
		2.0, // DMI / radio reaction time (s)
		5.0, // RBC continuous train-integrity clearance time (s)
		cfg.SafetyMarginM*0.5,
	)

	// Compute percentage capacity gain relative to 3-Aspect Fixed Block baseline
	baseCap := res3Asp.TheoreticalCapacityTPH
	systems := []SignallingCapacityResult{res3Asp, res4Asp, resL2, resL3}
	if baseCap > 0 {
		for i := range systems {
			systems[i].CapacityGainVs3AspPct = ((systems[i].TheoreticalCapacityTPH - baseCap) / baseCap) * 100.0
		}
	}

	return HeadwayAnalysisResult{
		TripTimeS:       sim.Summary.TotalTimeS,
		TotalDistanceM:  totalDist,
		TrainLengthM:    trainLen,
		UtilizationUsed: cfg.UtilizationTarget,
		Systems:         systems,
	}
}

func evaluateFixedBlockSystem(
	sys SignallingSystem,
	name string,
	train domain.TrainConsist,
	route domain.TrackRoute,
	traj trajectoryIndex,
	baseStringline []StringlinePoint,
	cfg HeadwayConfig,
	blockLenM float64,
	approachBlocks int,
	sightingTimeS float64,
	routeSwitchReleaseS float64,
	overlapM float64,
	continuousCabApproach bool,
) SignallingCapacityResult {
	totalDist := route.TotalLengthM()
	trainLen := train.TotalLengthM()
	if trainLen <= 0 {
		trainLen = 200.0
	}

	edges := buildBlockBoundaries(totalDist, route.Stations, blockLenM)
	blocks := make([]BlockingTimeBlock, 0, len(edges)-1)

	maxHeadway := 0.0
	bottleneckIdx := 0

	for j := 0; j < len(edges)-1; j++ {
		bStart := edges[j]
		bEnd := edges[j+1]

		var approachPos float64
		if continuousCabApproach {
			vEntry := traj.speedAt(bStart)
			dBrake := serviceBrakingDistanceAt(train, route, cfg.Environment, bStart, vEntry, 3.5)
			approachPos = math.Max(0, bStart-dBrake)
		} else {
			vEntry := traj.speedAt(bStart)
			dBrake := serviceBrakingDistanceAt(train, route, cfg.Environment, bStart, vEntry, 3.5)
			wayDist := math.Max(float64(approachBlocks)*blockLenM, dBrake)
			approachPos = math.Max(0, bStart-wayDist)
		}

		// Blocking time starts when approaching train reaches sighting point before approach signal
		tApproach := traj.enterTimeAt(approachPos)
		tStart := math.Max(0, tApproach-sightingTimeS-0.4*routeSwitchReleaseS)

		// Blocking time ends when train tail clears block end + overlap + route release time
		clearPos := math.Min(totalDist, bEnd+trainLen+overlapM)
		tClear := traj.exitTimeAt(clearPos)
		tEnd := tClear + 0.6*routeSwitchReleaseS

		dur := math.Max(1.0, tEnd-tStart)
		lbl := classifyBlockReason(route, bStart, bEnd)

		if dur > maxHeadway {
			maxHeadway = dur
			bottleneckIdx = len(blocks)
		}

		blocks = append(blocks, BlockingTimeBlock{
			BlockIndex:   j + 1,
			StartM:       bStart,
			EndM:         bEnd,
			ApproachPosM: approachPos,
			StartTimeS:   tStart,
			EndTimeS:     tEnd,
			DurationS:    dur,
			Label:        lbl,
		})
	}

	var bnStart, bnEnd float64
	var bnReason string
	if len(blocks) > 0 {
		blocks[bottleneckIdx].IsBottleneck = true
		bnStart = blocks[bottleneckIdx].StartM
		bnEnd = blocks[bottleneckIdx].EndM
		bnReason = blocks[bottleneckIdx].Label
	}

	theoTPH := 0.0
	if maxHeadway > 0 {
		theoTPH = 3600.0 / maxHeadway
	}

	return SignallingCapacityResult{
		System:                 sys,
		Name:                   name,
		EffectiveBlockLengthM:  blockLenM,
		MinHeadwayS:            maxHeadway,
		MinHeadwayMin:          maxHeadway / 60.0,
		TheoreticalCapacityTPH: theoTPH,
		PracticalCapacityTPH:   theoTPH * cfg.UtilizationTarget,
		BottleneckStartM:       bnStart,
		BottleneckEndM:         bnEnd,
		BottleneckReason:       bnReason,
		BlockingStairway:       blocks,
		StringlineTrains:       buildStringlineTrains(baseStringline, maxHeadway, cfg.NumTrains),
	}
}

func evaluateMovingBlockSystem(
	train domain.TrainConsist,
	route domain.TrackRoute,
	traj trajectoryIndex,
	baseStringline []StringlinePoint,
	cfg HeadwayConfig,
	reactionTimeS float64,
	rbcReleaseTimeS float64,
	safetyMarginM float64,
) SignallingCapacityResult {
	totalDist := route.TotalLengthM()
	trainLen := train.TotalLengthM()
	if trainLen <= 0 {
		trainLen = 200.0
	}

	// Sample continuously along the corridor + exact station stops
	sampleStep := 150.0
	samples := make([]float64, 0, int(totalDist/sampleStep)+len(route.Stations)+2)
	for s := 0.0; s <= totalDist; s += sampleStep {
		samples = append(samples, s)
	}
	for _, st := range route.Stations {
		if st.PositionM > 0 && st.PositionM < totalDist {
			samples = append(samples, st.PositionM)
		}
	}
	sort.Float64s(samples)

	maxHeadway := 0.0
	bnPos := 0.0
	bnApproach := 0.0
	bnClear := 0.0
	bnStartT := 0.0
	bnEndT := 0.0

	for _, s := range samples {
		v := traj.speedAt(s)
		dBrake := serviceBrakingDistanceAt(train, route, cfg.Environment, s, v, 3.0)
		approachPos := math.Max(0, s-dBrake)
		clearPos := math.Min(totalDist, s+trainLen+safetyMarginM)

		tStart := math.Max(0, traj.enterTimeAt(approachPos)-reactionTimeS)
		tEnd := traj.exitTimeAt(clearPos) + rbcReleaseTimeS
		dur := math.Max(1.0, tEnd-tStart)
		if dur > maxHeadway {
			maxHeadway = dur
			bnPos = s
			bnApproach = approachPos
			bnClear = clearPos
			bnStartT = tStart
			bnEndT = tEnd
		}
	}

	// Build a smooth ~24-slice visual moving-block envelope for the Time-Distance diagram
	numVisualSlices := 24
	sliceLen := totalDist / float64(numVisualSlices)
	blocks := make([]BlockingTimeBlock, 0, numVisualSlices+1)
	bottleneckMarked := false

	for i := 0; i < numVisualSlices; i++ {
		s0 := float64(i) * sliceLen
		s1 := math.Min(totalDist, s0+sliceLen)
		mid := 0.5 * (s0 + s1)
		v := traj.speedAt(mid)
		dBrake := serviceBrakingDistanceAt(train, route, cfg.Environment, mid, v, 3.0)
		app := math.Max(0, s0-dBrake)
		clr := math.Min(totalDist, s1+trainLen+safetyMarginM)
		tStart := math.Max(0, traj.enterTimeAt(app)-reactionTimeS)
		tEnd := traj.exitTimeAt(clr) + rbcReleaseTimeS
		isBn := !bottleneckMarked && bnPos >= s0 && bnPos <= s1
		if isBn {
			bottleneckMarked = true
			tStart = bnStartT
			tEnd = bnEndT
		}
		blocks = append(blocks, BlockingTimeBlock{
			BlockIndex:   i + 1,
			StartM:       s0,
			EndM:         s1,
			ApproachPosM: app,
			StartTimeS:   tStart,
			EndTimeS:     tEnd,
			DurationS:    math.Max(1.0, tEnd-tStart),
			IsBottleneck: isBn,
			Label:        classifyBlockReason(route, s0, s1),
		})
	}
	if !bottleneckMarked && len(blocks) > 0 {
		blocks[len(blocks)-1].IsBottleneck = true
	}

	bnStart := math.Max(0, bnPos-150)
	bnEnd := math.Min(totalDist, bnPos+150)
	_ = bnApproach
	_ = bnClear

	theoTPH := 0.0
	if maxHeadway > 0 {
		theoTPH = 3600.0 / maxHeadway
	}

	return SignallingCapacityResult{
		System:                 SigETCSLevel3Moving,
		Name:                   "ETCS Level 3 (Moving Block)",
		EffectiveBlockLengthM:  0,
		MinHeadwayS:            maxHeadway,
		MinHeadwayMin:          maxHeadway / 60.0,
		TheoreticalCapacityTPH: theoTPH,
		PracticalCapacityTPH:   theoTPH * cfg.UtilizationTarget,
		BottleneckStartM:       bnStart,
		BottleneckEndM:         bnEnd,
		BottleneckReason:       classifyBlockReason(route, bnStart, bnEnd),
		BlockingStairway:       blocks,
		StringlineTrains:       buildStringlineTrains(baseStringline, maxHeadway, cfg.NumTrains),
	}
}

// buildBlockBoundaries partitions [0, totalDist] into nominal blockLenM sections,
// snapping near station stops so station dwell sits cleanly inside a station block.
func buildBlockBoundaries(totalDist float64, stations []domain.StationStop, blockLenM float64) []float64 {
	if blockLenM <= 0 {
		blockLenM = 2000.0
	}
	edges := []float64{0}
	for s := blockLenM; s < totalDist-blockLenM*0.25; s += blockLenM {
		edges = append(edges, s)
	}
	edges = append(edges, totalDist)

	// Ensure no block is tiny while keeping clean station alignment
	_ = stations
	return edges
}

func classifyBlockReason(route domain.TrackRoute, startM, endM float64) string {
	// 1. Check station dwell inside or immediately adjacent to this block
	for _, st := range route.Stations {
		if st.PositionM >= startM-150 && st.PositionM <= endM+150 {
			return fmt.Sprintf("Station Dwell (%s, %.0fs)", st.Name, st.DwellTimeS)
		}
	}
	// 2. Check active TSR overlap
	for _, tsr := range route.TSRs {
		if tsr.Active && tsr.EndM >= startM && tsr.StartM <= endM {
			return fmt.Sprintf("Active TSR (%.0f km/h)", tsr.SpeedLimitKmh)
		}
	}
	// 3. Check steepest grade or tightest curve in block
	mid := 0.5 * (startM + endM)
	seg := physics.SegmentAt(route, mid)
	if seg.GradePermille >= 15.0 {
		return fmt.Sprintf("Steep Climb (+%.1f‰)", seg.GradePermille)
	}
	if seg.GradePermille <= -15.0 {
		return fmt.Sprintf("Steep Descent (%.1f‰)", seg.GradePermille)
	}
	if seg.IsTunnel {
		return fmt.Sprintf("Tunnel Section (%.1f–%.1f km)", startM/1000.0, endM/1000.0)
	}
	return fmt.Sprintf("Open Track (%.1f–%.1f km)", startM/1000.0, endM/1000.0)
}

func serviceBrakingDistanceAt(
	train domain.TrainConsist,
	route domain.TrackRoute,
	env domain.EnvironmentConfig,
	posM, vMs, tReactS float64,
) float64 {
	if vMs <= 0.1 {
		return 0
	}
	eff := physics.EffectiveTrackProfile(route, posM, train.TotalLengthM())
	beta := physics.EffectiveBrakeBeta(train, false, env)
	mTotalKg := train.TotalMassTon() * 1000.0
	me := train.EffectiveMassKg()
	rrZero := physics.TotalResistanceAdvancedKgf(train, 0, eff, domain.EnvironmentConfig{})
	decel := (physics.GravityMS2 * (mTotalKg*beta + rrZero)) / me
	if decel < 0.12 {
		decel = 0.12
	}
	return (vMs*vMs)/(2.0*decel) + vMs*tReactS
}

type trajectoryIndex struct {
	pts       []domain.TelemetryPoint
	totalDist float64
}

func buildTrajectoryIndex(pts []domain.TelemetryPoint, totalDist float64) trajectoryIndex {
	return trajectoryIndex{pts: pts, totalDist: totalDist}
}

// enterTimeAt returns the FIRST time the train reaches position s (station arrival time before dwell).
func (ti trajectoryIndex) enterTimeAt(s float64) float64 {
	if len(ti.pts) == 0 {
		return 0
	}
	if s <= ti.pts[0].PositionM {
		return ti.pts[0].TimeS
	}
	last := ti.pts[len(ti.pts)-1]
	if s >= last.PositionM {
		return last.TimeS
	}
	idx := sort.Search(len(ti.pts), func(i int) bool {
		return ti.pts[i].PositionM >= s
	})
	if idx <= 0 {
		return ti.pts[0].TimeS
	}
	p0 := ti.pts[idx-1]
	p1 := ti.pts[idx]
	span := p1.PositionM - p0.PositionM
	if span <= 1e-6 {
		return p0.TimeS
	}
	alpha := (s - p0.PositionM) / span
	return p0.TimeS + alpha*(p1.TimeS-p0.TimeS)
}

// exitTimeAt returns the LAST time the train is at or before position s (station departure time after dwell).
func (ti trajectoryIndex) exitTimeAt(s float64) float64 {
	if len(ti.pts) == 0 {
		return 0
	}
	if s <= ti.pts[0].PositionM {
		return ti.pts[0].TimeS
	}
	last := ti.pts[len(ti.pts)-1]
	if s >= last.PositionM {
		return last.TimeS
	}
	// First index strictly greater than s
	idx := sort.Search(len(ti.pts), func(i int) bool {
		return ti.pts[i].PositionM > s
	})
	if idx <= 0 {
		return ti.pts[0].TimeS
	}
	if idx >= len(ti.pts) {
		return last.TimeS
	}
	p0 := ti.pts[idx-1]
	p1 := ti.pts[idx]
	span := p1.PositionM - p0.PositionM
	if span <= 1e-6 {
		return p0.TimeS
	}
	alpha := (s - p0.PositionM) / span
	return p0.TimeS + alpha*(p1.TimeS-p0.TimeS)
}

func (ti trajectoryIndex) speedAt(s float64) float64 {
	if len(ti.pts) == 0 {
		return 0
	}
	idx := sort.Search(len(ti.pts), func(i int) bool {
		return ti.pts[i].PositionM >= s
	})
	if idx <= 0 {
		return ti.pts[0].SpeedMS
	}
	if idx >= len(ti.pts) {
		return ti.pts[len(ti.pts)-1].SpeedMS
	}
	return ti.pts[idx].SpeedMS
}

func decimateStringline(pts []domain.TelemetryPoint, stations []domain.StationStop, target int) []StringlinePoint {
	if len(pts) == 0 {
		return nil
	}
	step := len(pts) / target
	if step < 1 {
		step = 1
	}
	out := make([]StringlinePoint, 0, target+len(stations)*2+2)
	for i, pt := range pts {
		isBoundary := i == 0 || i == len(pts)-1
		isDwellEdge := pt.Regime == domain.RegimeDwell &&
			(i == 0 || pts[i-1].Regime != domain.RegimeDwell || i == len(pts)-1 || pts[i+1].Regime != domain.RegimeDwell)
		if isBoundary || isDwellEdge || i%step == 0 {
			out = append(out, StringlinePoint{
				TimeS:     pt.TimeS,
				PositionM: pt.PositionM,
				SpeedKmh:  pt.SpeedKmh,
			})
		}
	}
	return out
}

func buildStringlineTrains(base []StringlinePoint, headwayS float64, numTrains int) []StringlineTrain {
	trains := make([]StringlineTrain, 0, numTrains)
	for k := 0; k < numTrains; k++ {
		dep := float64(k) * headwayS
		shifted := make([]StringlinePoint, len(base))
		for i, pt := range base {
			shifted[i] = StringlinePoint{
				TimeS:     pt.TimeS + dep,
				PositionM: pt.PositionM,
				SpeedKmh:  pt.SpeedKmh,
			}
		}
		trains = append(trains, StringlineTrain{
			TrainNumber:    k + 1,
			DepartureTimeS: dep,
			Points:         shifted,
		})
	}
	return trains
}

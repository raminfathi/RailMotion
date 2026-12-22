package control

import (
	"math"
	"sort"

	"github.com/raminfathi/railmotion/internal/domain"
	"github.com/raminfathi/railmotion/internal/physics"
)

// EcoOptimizerConfig configures the Pontryagin 4-phase ATO Eco-Driving optimizer.
type EcoOptimizerConfig struct {
	MaxTimeIncreasePct float64                  `json:"max_time_increase_pct"` // Max allowed trip time slack (e.g. 6.0%)
	TimeStepS          float64                  `json:"time_step_s"`           // RK4 step for final verification (default 0.5 s)
	TripsPerYear       int                      `json:"trips_per_year"`        // Used for annual fleet projection (default 730)
	Environment        domain.EnvironmentConfig `json:"environment,omitempty"` // Rail adhesion, weather, headwind
}

// ParetoPoint represents one Pareto-optimal operating point on the Time vs Fuel/Energy frontier.
type ParetoPoint struct {
	TimeSlackTargetPct float64              `json:"time_slack_target_pct"`
	TimeAddedS         float64              `json:"time_added_s"`
	TimeAddedPct       float64              `json:"time_added_pct"`
	TotalTimeS         float64              `json:"total_time_s"`
	FuelLiters         float64              `json:"fuel_liters"`
	FuelSavedPct       float64              `json:"fuel_saved_pct"`
	NetEnergyKWh       float64              `json:"net_energy_kwh"`
	EnergySavedPct     float64              `json:"energy_saved_pct"`
	CO2SavedKg         float64              `json:"co2_saved_kg"`
	IsKneePoint        bool                 `json:"is_knee_point,omitempty"`
	CoastZones         []domain.CoastZone   `json:"coast_zones,omitempty"`
	CruiseCaps         []domain.LegSpeedCap `json:"cruise_caps,omitempty"`
}

// EcoOptimizationResult compares Flat-Out baseline vs Pontryagin multi-leg ATO Eco-Driving strategy,
// alongside the complete Time-vs-Fuel/Energy Pareto Frontier and detected Knee Point.
type EcoOptimizationResult struct {
	FlatOut           domain.SimulationResult `json:"flat_out"`
	Eco               domain.SimulationResult `json:"eco"`
	OptimalCoastZones []domain.CoastZone      `json:"optimal_coast_zones"`
	OptimalCruiseCaps []domain.LegSpeedCap    `json:"optimal_cruise_caps,omitempty"`
	ParetoFrontier    []ParetoPoint           `json:"pareto_frontier,omitempty"`
	KneePointIndex    int                     `json:"knee_point_index"`
	FuelSavedLiters   float64                 `json:"fuel_saved_liters"`
	FuelSavedPct      float64                 `json:"fuel_saved_pct"`
	EnergySavedKWh    float64                 `json:"energy_saved_kwh"`
	EnergySavedPct    float64                 `json:"energy_saved_pct"`
	CO2SavedKg        float64                 `json:"co2_saved_kg"`
	TimeAddedS        float64                 `json:"time_added_s"`
	TimeAddedPct      float64                 `json:"time_added_pct"`
	AnnualFuelSavedL  float64                 `json:"annual_fuel_saved_l"`
	AnnualCO2SavedKg  float64                 `json:"annual_co2_saved_kg"`
}

// legStrategyCandidate represents one evaluated (Cruise Cap + Crest/Approach Coasting) option on one leg.
type legStrategyCandidate struct {
	extraTimeS  float64
	energyCost  float64
	fuelLiters  float64
	netEnergyKW float64
	co2Kg       float64
	coastZones  []domain.CoastZone
	cruiseCap   *domain.LegSpeedCap
}

// OptimizeEcoDriving solves the multi-leg Pontryagin Optimal Train Control problem:
//
//	Max Accel -> Optimal Cruise Speed Cap -> Crest & Approach Coasting -> Service Brake
//
// It evaluates each inter-station leg independently, builds exact per-leg Pareto curves,
// then solves global cross-leg time-budget allocation via Dynamic Programming so every leg
// receives optimal eco allocation (fixing greedy Leg-0 starvation) and generates the full
// 0%–15% Pareto Frontier with automatic Knee Point detection in a single pass.
func OptimizeEcoDriving(
	train domain.TrainConsist,
	route domain.TrackRoute,
	optCfg EcoOptimizerConfig,
) EcoOptimizationResult {
	if optCfg.MaxTimeIncreasePct < 0 {
		optCfg.MaxTimeIncreasePct = 6.0
	}
	if optCfg.TimeStepS <= 0 {
		optCfg.TimeStepS = 0.5
	}
	if optCfg.TripsPerYear <= 0 {
		optCfg.TripsPerYear = 730
	}

	// 1. High-resolution Flat-Out baseline
	flatOut := physics.SimulateTPC(train, route, domain.SimulationConfig{
		TimeStepS:        optCfg.TimeStepS,
		SampleEverySteps: 2,
		Environment:      optCfg.Environment,
	})

	totalDist := route.TotalLengthM()
	if totalDist <= 0 || flatOut.Summary.Stalled {
		return EcoOptimizationResult{
			FlatOut:           flatOut,
			Eco:               flatOut,
			OptimalCoastZones: make([]domain.CoastZone, 0),
			OptimalCruiseCaps: make([]domain.LegSpeedCap, 0),
			ParetoFrontier:    make([]ParetoPoint, 0),
		}
	}

	// 2. Partition route into inter-station legs and build independent per-leg Pareto frontiers
	legs := buildRouteLegs(route)
	if len(legs) == 0 {
		return EcoOptimizationResult{FlatOut: flatOut, Eco: flatOut}
	}

	searchDt := math.Max(optCfg.TimeStepS, 1.0)
	legFrontiers := make([][]legStrategyCandidate, len(legs))
	var baseCoarseTimeS, baseCoarseFuelL, baseCoarseEnergyKWh, baseCoarseCO2 float64

	for i, leg := range legs {
		front, base := optimizeSingleLegCandidates(train, route, leg, optCfg.Environment, searchDt)
		legFrontiers[i] = front
		baseCoarseTimeS += base.extraTimeS // base.extraTimeS stores raw leg baseline time here
		baseCoarseFuelL += base.fuelLiters
		baseCoarseEnergyKWh += base.netEnergyKW
		baseCoarseCO2 += base.co2Kg
	}

	// Include station dwell times in baseline ratio scaling (dwell is invariant to driving strategy)
	totalDwellS := 0.0
	for _, st := range route.Stations {
		if st.PositionM > 10 && st.PositionM < totalDist-10 {
			totalDwellS += st.DwellTimeS
		}
	}
	_ = baseCoarseTimeS + totalDwellS

	// 3. Build complete Pareto Frontier across 0%..15% time slack via exact multi-leg DP
	slackTargets := []float64{0, 1, 2, 3, 4, 5, 6, 8, 10, 12, 15}
	pareto := make([]ParetoPoint, 0, len(slackTargets))

	for _, slackPct := range slackTargets {
		budgetS := flatOut.Summary.TotalTimeS * (slackPct / 100.0)
		alloc := solveMultiLegDP(legFrontiers, budgetS)

		// Scale coarse-leg energy deltas cleanly onto exact flatOut baseline so 0% aligns exactly
		fuelDelta := math.Max(0, baseCoarseFuelL-alloc.fuelLiters)
		energyDelta := math.Max(0, baseCoarseEnergyKWh-alloc.netEnergyKW)
		co2Delta := math.Max(0, baseCoarseCO2-alloc.co2Kg)

		estFuel := math.Max(0, flatOut.Summary.TotalFuelLiters-fuelDelta)
		estEnergy := flatOut.Summary.NetEnergyKWh - energyDelta
		fuelSavedPct := 0.0
		if flatOut.Summary.TotalFuelLiters > 0 {
			fuelSavedPct = (fuelDelta / flatOut.Summary.TotalFuelLiters) * 100.0
		}
		energySavedPct := 0.0
		if flatOut.Summary.NetEnergyKWh > 0 {
			energySavedPct = (energyDelta / flatOut.Summary.NetEnergyKWh) * 100.0
		}
		timeAddedPct := 0.0
		if flatOut.Summary.TotalTimeS > 0 {
			timeAddedPct = (alloc.extraTimeS / flatOut.Summary.TotalTimeS) * 100.0
		}

		pareto = append(pareto, ParetoPoint{
			TimeSlackTargetPct: slackPct,
			TimeAddedS:         alloc.extraTimeS,
			TimeAddedPct:       timeAddedPct,
			TotalTimeS:         flatOut.Summary.TotalTimeS + alloc.extraTimeS,
			FuelLiters:         estFuel,
			FuelSavedPct:       fuelSavedPct,
			NetEnergyKWh:       estEnergy,
			EnergySavedPct:     energySavedPct,
			CO2SavedKg:         co2Delta,
			CoastZones:         alloc.coastZones,
			CruiseCaps:         alloc.cruiseCaps,
		})
	}

	kneeIdx := detectParetoKneePoint(train, pareto)
	if kneeIdx >= 0 && kneeIdx < len(pareto) {
		pareto[kneeIdx].IsKneePoint = true
	}

	// 4. Select globally optimal multi-leg strategy for the user's requested MaxTimeIncreasePct
	maxBudgetS := flatOut.Summary.TotalTimeS * (optCfg.MaxTimeIncreasePct / 100.0)
	maxTotalTime := flatOut.Summary.TotalTimeS + maxBudgetS

	coastZones := make([]domain.CoastZone, 0)
	cruiseCaps := make([]domain.LegSpeedCap, 0)
	if optCfg.MaxTimeIncreasePct > 0 {
		chosen := solveMultiLegDP(legFrontiers, maxBudgetS)
		if len(chosen.coastZones) > 0 {
			coastZones = chosen.coastZones
		}
		if len(chosen.cruiseCaps) > 0 {
			cruiseCaps = chosen.cruiseCaps
		}
	}

	// 5. High-resolution full-route verification run
	eco := physics.SimulateTPC(train, route, domain.SimulationConfig{
		TimeStepS:        optCfg.TimeStepS,
		SampleEverySteps: 2,
		CoastZones:       coastZones,
		LegCruiseCaps:    cruiseCaps,
		Environment:      optCfg.Environment,
	})

	// Safety guard: if fine-dt verification slightly exceeds requested slack (or stalled), step back gently
	for iter := 0; iter < 6 && (eco.Summary.Stalled || eco.Summary.TotalTimeS > maxTotalTime+0.5); iter++ {
		shrinkBudget := maxBudgetS * (0.85 - float64(iter)*0.12)
		if shrinkBudget <= 0 {
			coastZones = make([]domain.CoastZone, 0)
			cruiseCaps = make([]domain.LegSpeedCap, 0)
		} else {
			fallback := solveMultiLegDP(legFrontiers, shrinkBudget)
			coastZones = append(make([]domain.CoastZone, 0), fallback.coastZones...)
			cruiseCaps = append(make([]domain.LegSpeedCap, 0), fallback.cruiseCaps...)
		}
		eco = physics.SimulateTPC(train, route, domain.SimulationConfig{
			TimeStepS:        optCfg.TimeStepS,
			SampleEverySteps: 2,
			CoastZones:       coastZones,
			LegCruiseCaps:    cruiseCaps,
			Environment:      optCfg.Environment,
		})
	}

	// Guard: never return worse energy than Flat-Out
	if energyCostMetric(train, eco.Summary) > energyCostMetric(train, flatOut.Summary) {
		eco = flatOut
		coastZones = make([]domain.CoastZone, 0)
		cruiseCaps = make([]domain.LegSpeedCap, 0)
	}

	fuelSaved := math.Max(0, flatOut.Summary.TotalFuelLiters-eco.Summary.TotalFuelLiters)
	fuelSavedPct := 0.0
	if flatOut.Summary.TotalFuelLiters > 0 {
		fuelSavedPct = (fuelSaved / flatOut.Summary.TotalFuelLiters) * 100.0
	}

	energySaved := math.Max(0, flatOut.Summary.NetEnergyKWh-eco.Summary.NetEnergyKWh)
	energySavedPct := 0.0
	if flatOut.Summary.NetEnergyKWh > 0 {
		energySavedPct = (energySaved / flatOut.Summary.NetEnergyKWh) * 100.0
	}

	co2Saved := math.Max(0, flatOut.Summary.CO2EmissionsKg-eco.Summary.CO2EmissionsKg)
	timeAdded := math.Max(0, eco.Summary.TotalTimeS-flatOut.Summary.TotalTimeS)
	timeAddedPct := 0.0
	if flatOut.Summary.TotalTimeS > 0 {
		timeAddedPct = (timeAdded / flatOut.Summary.TotalTimeS) * 100.0
	}

	return EcoOptimizationResult{
		FlatOut:           flatOut,
		Eco:               eco,
		OptimalCoastZones: coastZones,
		OptimalCruiseCaps: cruiseCaps,
		ParetoFrontier:    pareto,
		KneePointIndex:    kneeIdx,
		FuelSavedLiters:   fuelSaved,
		FuelSavedPct:      fuelSavedPct,
		EnergySavedKWh:    energySaved,
		EnergySavedPct:    energySavedPct,
		CO2SavedKg:        co2Saved,
		TimeAddedS:        timeAdded,
		TimeAddedPct:      timeAddedPct,
		AnnualFuelSavedL:  fuelSaved * float64(optCfg.TripsPerYear),
		AnnualCO2SavedKg:  co2Saved * float64(optCfg.TripsPerYear),
	}
}

// optimizeSingleLegCandidates builds the Pareto-optimal strategy frontier for one inter-station leg,
// jointly optimizing Pontryagin Cruise Speed Cap + Approach Coasting + Crest Coasting before downhills.
func optimizeSingleLegCandidates(
	train domain.TrainConsist,
	route domain.TrackRoute,
	leg routeLeg,
	env domain.EnvironmentConfig,
	searchDt float64,
) (frontier []legStrategyCandidate, baseline legStrategyCandidate) {
	subRoute := extractLegSubRoute(route, leg.StartM, leg.EndM)
	legLen := leg.EndM - leg.StartM

	baseSim := physics.SimulateTPC(train, subRoute, domain.SimulationConfig{
		TimeStepS:        searchDt,
		SampleEverySteps: 4,
		Environment:      env,
	})
	baseCost := energyCostMetric(train, baseSim.Summary)
	baseline = legStrategyCandidate{
		extraTimeS:  baseSim.Summary.TotalTimeS, // raw baseline time for caller
		energyCost:  baseCost,
		fuelLiters:  baseSim.Summary.TotalFuelLiters,
		netEnergyKW: baseSim.Summary.NetEnergyKWh,
		co2Kg:       baseSim.Summary.CO2EmissionsKg,
	}

	baseZero := legStrategyCandidate{
		extraTimeS:  0,
		energyCost:  baseCost,
		fuelLiters:  baseSim.Summary.TotalFuelLiters,
		netEnergyKW: baseSim.Summary.NetEnergyKWh,
		co2Kg:       baseSim.Summary.CO2EmissionsKg,
	}

	if legLen < 1200.0 || baseSim.Summary.Stalled {
		return []legStrategyCandidate{baseZero}, baseline
	}

	candidates := []legStrategyCandidate{baseZero}
	vPeak := baseSim.Summary.MaxSpeedReachedKmh
	coastEndLocal := legLen - 150.0

	// Detect crest-coasting opportunities inside this leg (transition into downhill <= -5‰)
	crests := detectCrestPositions(subRoute, legLen)

	cruiseRatios := []float64{1.0, 0.94, 0.88, 0.82, 0.75}
	approachFracs := []float64{1.0, 0.85, 0.72, 0.58, 0.44, 0.32}

	evalCandidate := func(capKmh float64, localZones []domain.CoastZone) {
		var globalCaps []domain.LegSpeedCap
		var capPtr *domain.LegSpeedCap
		if capKmh > 0 {
			c := domain.LegSpeedCap{StartM: leg.StartM, EndM: leg.EndM, MaxSpeedKmh: capKmh}
			capPtr = &c
			globalCaps = []domain.LegSpeedCap{{StartM: 0, EndM: legLen, MaxSpeedKmh: capKmh}}
		}
		res := physics.SimulateTPC(train, subRoute, domain.SimulationConfig{
			TimeStepS:        searchDt,
			SampleEverySteps: 4,
			CoastZones:       localZones,
			LegCruiseCaps:    globalCaps,
			Environment:      env,
		})
		if res.Summary.Stalled {
			return
		}
		cost := energyCostMetric(train, res.Summary)
		dt := math.Max(0, res.Summary.TotalTimeS-baseSim.Summary.TotalTimeS)
		if cost >= baseCost-1e-4 {
			return
		}

		// Shift coast zones back to global route coordinates
		var globalZones []domain.CoastZone
		for _, z := range localZones {
			globalZones = append(globalZones, domain.CoastZone{
				StartM: leg.StartM + z.StartM,
				EndM:   leg.StartM + z.EndM,
				Reason: z.Reason,
			})
		}

		candidates = append(candidates, legStrategyCandidate{
			extraTimeS:  dt,
			energyCost:  cost,
			fuelLiters:  res.Summary.TotalFuelLiters,
			netEnergyKW: res.Summary.NetEnergyKWh,
			co2Kg:       res.Summary.CO2EmissionsKg,
			coastZones:  globalZones,
			cruiseCap:   capPtr,
		})
	}

	// 2D Pontryagin grid: Cruise Speed Cap x Approach Coasting
	for _, r := range cruiseRatios {
		capKmh := 0.0
		if r < 0.999 {
			capKmh = math.Round(vPeak * r)
			if capKmh < 30.0 {
				continue
			}
		}
		for _, frac := range approachFracs {
			if r >= 0.999 && frac >= 0.999 {
				continue // baseline already recorded
			}
			var zones []domain.CoastZone
			if frac < 0.999 {
				startLocal := frac * legLen
				if startLocal < coastEndLocal-150 {
					zones = append(zones, domain.CoastZone{
						StartM: startLocal,
						EndM:   coastEndLocal,
						Reason: "approach",
					})
				}
			}
			evalCandidate(capKmh, zones)
		}
	}

	// Crest Coasting candidates before steep downhills (optionally combined with approach coasting)
	for _, crestM := range crests {
		leads := []float64{math.Min(1500, crestM*0.5), math.Min(3000, crestM*0.75)}
		for _, lead := range leads {
			if lead < 300 {
				continue
			}
			crestZone := domain.CoastZone{
				StartM: crestM - lead,
				EndM:   math.Min(legLen-200, crestM+300),
				Reason: "crest",
			}
			evalCandidate(0, []domain.CoastZone{crestZone})
			// Combine crest coasting with moderate cruise cap + approach coasting
			if vPeak*0.88 >= 35 {
				zones := []domain.CoastZone{crestZone}
				appStart := 0.72 * legLen
				if appStart > crestZone.EndM+200 && appStart < coastEndLocal-150 {
					zones = append(zones, domain.CoastZone{
						StartM: appStart,
						EndM:   coastEndLocal,
						Reason: "approach",
					})
				}
				evalCandidate(math.Round(vPeak*0.88), zones)
			}
		}
	}

	// Prune dominated candidates -> strictly increasing extraTimeS, strictly decreasing energyCost
	sort.Slice(candidates, func(i, j int) bool {
		if math.Abs(candidates[i].extraTimeS-candidates[j].extraTimeS) < 0.25 {
			return candidates[i].energyCost < candidates[j].energyCost
		}
		return candidates[i].extraTimeS < candidates[j].extraTimeS
	})

	frontier = make([]legStrategyCandidate, 0, len(candidates))
	bestCostSoFar := math.Inf(1)
	for _, c := range candidates {
		if c.energyCost < bestCostSoFar-1e-4 {
			frontier = append(frontier, c)
			bestCostSoFar = c.energyCost
		}
	}
	return frontier, baseline
}

type multiLegAllocation struct {
	extraTimeS  float64
	energyCost  float64
	fuelLiters  float64
	netEnergyKW float64
	co2Kg       float64
	coastZones  []domain.CoastZone
	cruiseCaps  []domain.LegSpeedCap
}

// solveMultiLegDP finds the globally optimal choice of strategy across all inter-station legs
// within total extra time budget maxExtraTimeS using exact bucketed Dynamic Programming.
func solveMultiLegDP(legFrontiers [][]legStrategyCandidate, maxExtraTimeS float64) multiLegAllocation {
	numLegs := len(legFrontiers)
	if numLegs == 0 {
		return multiLegAllocation{}
	}

	if maxExtraTimeS <= 0.1 {
		chosen := make([]int, numLegs)
		return combineChosenStrategies(legFrontiers, chosen)
	}

	const maxBuckets = 160
	bucketSize := maxExtraTimeS / float64(maxBuckets)
	if bucketSize < 0.5 {
		bucketSize = 0.5
	}
	numBuckets := int(math.Floor(maxExtraTimeS/bucketSize)) + 1
	if numBuckets > maxBuckets+1 {
		numBuckets = maxBuckets + 1
	}

	// dp[leg][b] = minimum cumulative energyCost across legs 0..leg using at most b time buckets
	dp := make([][]float64, numLegs)
	choice := make([][]int, numLegs)
	prevB := make([][]int, numLegs)

	for l := 0; l < numLegs; l++ {
		dp[l] = make([]float64, numBuckets)
		choice[l] = make([]int, numBuckets)
		prevB[l] = make([]int, numBuckets)
		for b := 0; b < numBuckets; b++ {
			dp[l][b] = math.Inf(1)
		}
	}

	// Initialize leg 0
	for cIdx, cand := range legFrontiers[0] {
		bNeed := int(math.Ceil(cand.extraTimeS / bucketSize))
		if bNeed >= numBuckets {
			continue
		}
		if cand.energyCost < dp[0][bNeed] {
			dp[0][bNeed] = cand.energyCost
			choice[0][bNeed] = cIdx
		}
	}
	// Prefix minimum across buckets for leg 0
	for b := 1; b < numBuckets; b++ {
		if dp[0][b-1] < dp[0][b] {
			dp[0][b] = dp[0][b-1]
			choice[0][b] = choice[0][b-1]
		}
	}

	// Transition for legs 1..numLegs-1
	for l := 1; l < numLegs; l++ {
		for bPrev := 0; bPrev < numBuckets; bPrev++ {
			if math.IsInf(dp[l-1][bPrev], 1) {
				continue
			}
			for cIdx, cand := range legFrontiers[l] {
				bNeed := int(math.Ceil(cand.extraTimeS / bucketSize))
				bTot := bPrev + bNeed
				if bTot >= numBuckets {
					continue
				}
				cost := dp[l-1][bPrev] + cand.energyCost
				if cost < dp[l][bTot] {
					dp[l][bTot] = cost
					choice[l][bTot] = cIdx
					prevB[l][bTot] = bPrev
				}
			}
		}
	}

	// Find best valid final bucket whose exact (un-bucketed) extraTimeS <= maxExtraTimeS
	bestB := 0
	bestCost := math.Inf(1)
	for b := 0; b < numBuckets; b++ {
		if dp[numLegs-1][b] < bestCost {
			// Verify exact time constraint
			exactT := 0.0
			curB := b
			for l := numLegs - 1; l >= 0; l-- {
				exactT += legFrontiers[l][choice[l][curB]].extraTimeS
				if l > 0 {
					curB = prevB[l][curB]
				}
			}
			if exactT <= maxExtraTimeS+0.5 {
				bestCost = dp[numLegs-1][b]
				bestB = b
			}
		}
	}

	if math.IsInf(bestCost, 1) {
		chosen := make([]int, numLegs)
		return combineChosenStrategies(legFrontiers, chosen)
	}

	chosen := make([]int, numLegs)
	curB := bestB
	for l := numLegs - 1; l >= 0; l-- {
		chosen[l] = choice[l][curB]
		if l > 0 {
			curB = prevB[l][curB]
		}
	}
	return combineChosenStrategies(legFrontiers, chosen)
}

func combineChosenStrategies(legFrontiers [][]legStrategyCandidate, chosen []int) multiLegAllocation {
	var out multiLegAllocation
	for l, idx := range chosen {
		cand := legFrontiers[l][idx]
		out.extraTimeS += cand.extraTimeS
		out.energyCost += cand.energyCost
		out.fuelLiters += cand.fuelLiters
		out.netEnergyKW += cand.netEnergyKW
		out.co2Kg += cand.co2Kg
		out.coastZones = append(out.coastZones, cand.coastZones...)
		if cand.cruiseCap != nil {
			out.cruiseCaps = append(out.cruiseCaps, *cand.cruiseCap)
		}
	}
	return out
}

// detectParetoKneePoint identifies the elbow/knee point with maximum perpendicular distance
// above the chord connecting the 0% Flat-Out point and the maximum slack point.
func detectParetoKneePoint(train domain.TrainConsist, pareto []ParetoPoint) int {
	n := len(pareto)
	if n < 3 {
		return 0
	}
	isDiesel := train.Locomotive.Propulsion == domain.PropulsionDieselElectric
	savedOf := func(p ParetoPoint) float64 {
		if isDiesel {
			return p.FuelSavedPct
		}
		return p.EnergySavedPct
	}

	x0, y0 := pareto[0].TimeAddedPct, savedOf(pareto[0])
	x1, y1 := pareto[n-1].TimeAddedPct, savedOf(pareto[n-1])
	dx := x1 - x0
	dy := y1 - y0
	if dx <= 1e-6 || dy <= 1e-6 {
		return 0
	}

	bestIdx := 1
	bestDist := -1.0
	for i := 1; i < n-1; i++ {
		nx := (pareto[i].TimeAddedPct - x0) / dx
		ny := (savedOf(pareto[i]) - y0) / dy
		// Signed distance above the unit diagonal (0,0)-(1,1) is (ny - nx) / sqrt(2)
		dist := ny - nx
		if dist > bestDist {
			bestDist = dist
			bestIdx = i
		}
	}
	return bestIdx
}

func extractLegSubRoute(route domain.TrackRoute, startM, endM float64) domain.TrackRoute {
	segs := make([]domain.TrackSegment, 0, len(route.Segments))
	for _, sg := range route.Segments {
		if sg.EndM <= startM || sg.StartM >= endM {
			continue
		}
		ovStart := math.Max(startM, sg.StartM) - startM
		ovEnd := math.Min(endM, sg.EndM) - startM
		if ovEnd > ovStart+0.1 {
			segs = append(segs, domain.TrackSegment{
				StartM:        ovStart,
				EndM:          ovEnd,
				GradePermille: sg.GradePermille,
				CurveRadiusM:  sg.CurveRadiusM,
				SpeedLimitKmh: sg.SpeedLimitKmh,
				IsTunnel:      sg.IsTunnel,
				TunnelFactor:  sg.TunnelFactor,
			})
		}
	}

	tsrs := make([]domain.TemporarySpeedRestriction, 0, len(route.TSRs))
	for _, tsr := range route.TSRs {
		if !tsr.Active || tsr.EndM <= startM || tsr.StartM >= endM {
			continue
		}
		tsrs = append(tsrs, domain.TemporarySpeedRestriction{
			ID:            tsr.ID,
			StartM:        math.Max(startM, tsr.StartM) - startM,
			EndM:          math.Min(endM, tsr.EndM) - startM,
			SpeedLimitKmh: tsr.SpeedLimitKmh,
			Reason:        tsr.Reason,
			Active:        true,
		})
	}

	return domain.TrackRoute{
		ID:       route.ID + "-leg",
		Name:     route.Name,
		Segments: segs,
		TSRs:     tsrs,
	}
}

func detectCrestPositions(subRoute domain.TrackRoute, legLen float64) []float64 {
	var crests []float64
	for i := 0; i < len(subRoute.Segments)-1; i++ {
		cur := subRoute.Segments[i]
		next := subRoute.Segments[i+1]
		crestM := cur.EndM
		if crestM < 0.15*legLen || crestM > 0.85*legLen {
			continue
		}
		// Significant transition from uphill/level into a downhill segment
		if cur.GradePermille >= -1.0 && next.GradePermille <= -4.0 && (next.EndM-next.StartM) >= 1200 {
			crests = append(crests, crestM)
			if len(crests) >= 2 {
				break
			}
		}
	}
	return crests
}

type routeLeg struct {
	StartM float64
	EndM   float64
}

func buildRouteLegs(route domain.TrackRoute) []routeLeg {
	total := route.TotalLengthM()
	if total <= 0 {
		return nil
	}
	stops := make([]float64, 0, len(route.Stations)+2)
	stops = append(stops, 0)
	for _, st := range route.Stations {
		if st.PositionM > 10 && st.PositionM < total-10 {
			stops = append(stops, st.PositionM)
		}
	}
	stops = append(stops, total)
	sort.Float64s(stops)

	legs := make([]routeLeg, 0, len(stops)-1)
	for i := 0; i < len(stops)-1; i++ {
		if stops[i+1]-stops[i] > 1.0 {
			legs = append(legs, routeLeg{StartM: stops[i], EndM: stops[i+1]})
		}
	}
	return legs
}

func energyCostMetric(train domain.TrainConsist, s domain.SimulationSummary) float64 {
	if train.Locomotive.Propulsion == domain.PropulsionDieselElectric {
		return s.TotalFuelLiters
	}
	return s.NetEnergyKWh
}

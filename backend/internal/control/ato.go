package control

import (
	"math"
	"sort"

	"github.com/raminfathi/railmotion/internal/domain"
	"github.com/raminfathi/railmotion/internal/physics"
)

// EcoOptimizerConfig configures the ATO Eco-Driving coasting optimizer.
type EcoOptimizerConfig struct {
	MaxTimeIncreasePct float64                  `json:"max_time_increase_pct"` // Max allowed trip time slack (e.g. 6.0%)
	TimeStepS          float64                  `json:"time_step_s"`           // RK4 step for final verification (default 0.5 s)
	TripsPerYear       int                      `json:"trips_per_year"`        // Used for annual fleet projection (default 730)
	Environment        domain.EnvironmentConfig `json:"environment,omitempty"` // Rail adhesion, weather, headwind
}

// EcoOptimizationResult compares Flat-Out baseline vs ATO Eco-Driving strategy.
type EcoOptimizationResult struct {
	FlatOut           domain.SimulationResult `json:"flat_out"`
	Eco               domain.SimulationResult `json:"eco"`
	OptimalCoastZones []domain.CoastZone      `json:"optimal_coast_zones"`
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

// OptimizeEcoDriving finds optimal coasting start points for each inter-station leg
// to minimize fuel/energy consumption while respecting MaxTimeIncreasePct.
func OptimizeEcoDriving(
	train domain.TrainConsist,
	route domain.TrackRoute,
	optCfg EcoOptimizerConfig,
) EcoOptimizationResult {
	if optCfg.MaxTimeIncreasePct <= 0 {
		optCfg.MaxTimeIncreasePct = 6.0
	}
	if optCfg.TimeStepS <= 0 {
		optCfg.TimeStepS = 0.5
	}
	if optCfg.TripsPerYear <= 0 {
		optCfg.TripsPerYear = 730
	}

	// 1. Baseline Flat-Out simulation (no coasting)
	flatOut := physics.SimulateTPC(train, route, domain.SimulationConfig{
		TimeStepS:        optCfg.TimeStepS,
		SampleEverySteps: 2,
		Environment:      optCfg.Environment,
	})

	totalDist := route.TotalLengthM()
	if totalDist <= 0 || flatOut.Summary.Stalled {
		return EcoOptimizationResult{FlatOut: flatOut, Eco: flatOut}
	}

	// 2. Partition route into inter-station legs
	legs := buildRouteLegs(route)
	if len(legs) == 0 {
		return EcoOptimizationResult{FlatOut: flatOut, Eco: flatOut}
	}

	// Allocate allowed time budget proportionally across legs
	maxTotalTime := flatOut.Summary.TotalTimeS * (1.0 + optCfg.MaxTimeIncreasePct/100.0)
	searchDt := math.Max(optCfg.TimeStepS, 1.0) // Coarser dt during search for millisecond execution

	coastZones := make([]domain.CoastZone, 0, len(legs))
	for legIdx, leg := range legs {
		legLen := leg.EndM - leg.StartM
		if legLen < 1500.0 {
			continue // Too short for meaningful coasting
		}

		// Search coasting start fraction in [0.35, 0.90] of the leg, ending near target stop
		coastEnd := leg.EndM - 200.0
		bestStart := coastEnd
		bestMetric := math.Inf(1)

		// Coarse grid search (12 candidates) followed by local refinement
		bestFrac := 1.0
		for step := 0; step <= 11; step++ {
			frac := 0.35 + float64(step)*0.05
			startM := leg.StartM + frac*legLen
			if startM >= coastEnd {
				continue
			}

			candidateZones := append(append([]domain.CoastZone(nil), coastZones...), domain.CoastZone{
				StartM: startM,
				EndM:   coastEnd,
			})
			res := physics.SimulateTPC(train, route, domain.SimulationConfig{
				TimeStepS:        searchDt,
				SampleEverySteps: 4,
				CoastZones:       candidateZones,
				Environment:      optCfg.Environment,
			})

			// Check time slack constraint scaled to remaining legs
			if !res.Summary.Stalled && res.Summary.TotalTimeS <= maxTotalTime {
				metric := energyCostMetric(train, res.Summary)
				if metric < bestMetric {
					bestMetric = metric
					bestFrac = frac
					bestStart = startM
				}
			}
		}

		// Local fine refinement around bestFrac (+/- 0.04)
		if bestFrac < 1.0 {
			for delta := -0.04; delta <= 0.04; delta += 0.01 {
				frac := math.Max(0.25, math.Min(0.92, bestFrac+delta))
				startM := leg.StartM + frac*legLen
				if startM >= coastEnd {
					continue
				}
				candidateZones := append(append([]domain.CoastZone(nil), coastZones...), domain.CoastZone{
					StartM: startM,
					EndM:   coastEnd,
				})
				res := physics.SimulateTPC(train, route, domain.SimulationConfig{
					TimeStepS:        searchDt,
					SampleEverySteps: 4,
					CoastZones:       candidateZones,
					Environment:      optCfg.Environment,
				})
				if !res.Summary.Stalled && res.Summary.TotalTimeS <= maxTotalTime {
					metric := energyCostMetric(train, res.Summary)
					if metric < bestMetric {
						bestMetric = metric
						bestStart = startM
					}
				}
			}
		}

		if bestStart < coastEnd {
			coastZones = append(coastZones, domain.CoastZone{
				StartM: bestStart,
				EndM:   coastEnd,
			})
		}
		_ = legIdx
	}

	// 3. High-resolution verification run for final Eco-Driving telemetry
	eco := physics.SimulateTPC(train, route, domain.SimulationConfig{
		TimeStepS:        optCfg.TimeStepS,
		SampleEverySteps: 2,
		CoastZones:       coastZones,
		Environment:      optCfg.Environment,
	})

	// Guard: if fine dt slightly exceeded time limit, trim coasting slightly
	for iter := 0; iter < 5 && eco.Summary.TotalTimeS > maxTotalTime && len(coastZones) > 0; iter++ {
		for i := range coastZones {
			span := coastZones[i].EndM - coastZones[i].StartM
			coastZones[i].StartM += 0.12 * span
		}
		eco = physics.SimulateTPC(train, route, domain.SimulationConfig{
			TimeStepS:        optCfg.TimeStepS,
			SampleEverySteps: 2,
			CoastZones:       coastZones,
			Environment:      optCfg.Environment,
		})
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
	timeAdded := eco.Summary.TotalTimeS - flatOut.Summary.TotalTimeS
	timeAddedPct := 0.0
	if flatOut.Summary.TotalTimeS > 0 {
		timeAddedPct = (timeAdded / flatOut.Summary.TotalTimeS) * 100.0
	}

	return EcoOptimizationResult{
		FlatOut:           flatOut,
		Eco:               eco,
		OptimalCoastZones: coastZones,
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

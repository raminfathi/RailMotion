package control

import (
	"testing"

	"github.com/raminfathi/railmotion/internal/domain"
)

func BenchmarkComputeATPCurves_SUBSET026_80km(b *testing.B) {
	presets := domain.DefaultPresets()
	train := presets.Trains[0]
	route := presets.Routes[0]
	cfg := DefaultATPConfig()
	cfg.Environment = domain.EnvironmentConfig{
		RailCondition:      domain.RailWet,
		UseCurtiusKniffler: true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ComputeATPCurves(train, route, cfg)
	}
}

func BenchmarkOptimizeEcoDriving_MultiLegDP_80km(b *testing.B) {
	presets := domain.DefaultPresets()
	train := presets.Trains[0]
	route := presets.Routes[0]
	cfg := EcoOptimizerConfig{
		MaxTimeIncreasePct: 6.0,
		TimeStepS:          0.5,
		TripsPerYear:       730,
		Environment: domain.EnvironmentConfig{
			RailCondition:      domain.RailDry,
			UseCurtiusKniffler: true,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = OptimizeEcoDriving(train, route, cfg)
	}
}

func BenchmarkComputeHeadwayCapacity_UIC406_80km(b *testing.B) {
	presets := domain.DefaultPresets()
	train := presets.Trains[0]
	route := presets.Routes[0]
	cfg := DefaultHeadwayConfig()
	cfg.Environment = domain.EnvironmentConfig{
		RailCondition:      domain.RailDry,
		UseCurtiusKniffler: true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ComputeHeadwayCapacity(train, route, cfg)
	}
}

package physics

import (
	"testing"

	"github.com/raminfathi/railmotion/internal/domain"
)

func BenchmarkSimulateTPC_Flat80km(b *testing.B) {
	presets := domain.DefaultPresets()
	train := presets.Trains[0] // ER24PC + 10 Passenger Coaches (284m)
	route := presets.Routes[0] // Flat High-Speed Corridor (80 km)
	cfg := domain.SimulationConfig{
		TimeStepS:        0.5,
		SampleEverySteps: 2,
		Environment: domain.EnvironmentConfig{
			RailCondition:      domain.RailDry,
			UseCurtiusKniffler: true,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SimulateTPC(train, route, cfg)
	}
}

func BenchmarkSimulateTPC_Alborz45km(b *testing.B) {
	presets := domain.DefaultPresets()
	train := presets.Trains[1] // Alstom AD43C + 14 Coaches (391m)
	route := presets.Routes[1] // Alborz Mountain Line (+28‰, tunnels, 45 km)
	cfg := domain.SimulationConfig{
		TimeStepS:        0.5,
		SampleEverySteps: 2,
		Environment: domain.EnvironmentConfig{
			RailCondition:      domain.RailWet,
			UseCurtiusKniffler: true,
			HeadwindKmh:        20.0,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SimulateTPC(train, route, cfg)
	}
}

func BenchmarkSolveBalancingSpeed(b *testing.B) {
	presets := domain.DefaultPresets()
	train := presets.Trains[2]
	env := domain.EnvironmentConfig{
		RailCondition:      domain.RailDry,
		UseCurtiusKniffler: true,
		HeadwindKmh:        15.0,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SolveBalancingSpeedAdvanced(train, 18.0, 400.0, true, env)
	}
}

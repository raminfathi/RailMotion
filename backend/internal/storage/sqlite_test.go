package storage

import (
	"testing"

	"github.com/raminfathi/railmotion/internal/domain"
)

func TestSQLiteScenarioCRUD(t *testing.T) {
	store, err := NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("failed to open in-memory sqlite store: %v", err)
	}
	defer store.Close()

	presets := domain.DefaultPresets()
	route := presets.Routes[1]
	route.TSRs = []domain.TemporarySpeedRestriction{
		{ID: "tsr-1", StartM: 10000, EndM: 12000, SpeedLimitKmh: 40, Reason: "Maintenance", Active: true},
	}

	saved, err := store.Save(ScenarioRecord{
		Name:         "Alborz Wet Run",
		Train:        presets.Trains[0],
		Route:        route,
		Environment:  domain.EnvironmentConfig{RailCondition: domain.RailWet, UseCurtiusKniffler: true, HeadwindKmh: 20},
		TimeSlackPct: 6.0,
		Summary:      domain.SimulationSummary{TotalTimeS: 2450, TotalFuelLiters: 312.5, MaxBrakeTempC: 240},
	})
	if err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if saved.ID == "" || saved.CreatedAt == "" {
		t.Fatalf("expected auto-populated ID and CreatedAt")
	}

	list, err := store.List()
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(list) != 1 || list[0].Name != "Alborz Wet Run" || len(list[0].Route.TSRs) != 1 {
		t.Fatalf("unexpected scenario list: %+v", list)
	}
	if list[0].Environment.RailCondition != domain.RailWet || list[0].Summary.TotalFuelLiters != 312.5 {
		t.Fatalf("round-trip data mismatch: %+v", list[0])
	}

	if err := store.Delete(saved.ID); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	listAfter, _ := store.List()
	if len(listAfter) != 0 {
		t.Fatalf("expected empty list after delete, got %d", len(listAfter))
	}
}

package api

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/raminfathi/railmotion/internal/control"
	"github.com/raminfathi/railmotion/internal/domain"
)

// CabWSMessage represents incoming WebSocket messages from the frontend cab DMI.
type CabWSMessage struct {
	Type       string              `json:"type"` // "init", "input", "reset"
	Train      *domain.TrainConsist `json:"train,omitempty"`
	Route      *domain.TrackRoute   `json:"route,omitempty"`
	CoastZones []domain.CoastZone   `json:"coast_zones,omitempty"`
	Input      *control.DriverInput `json:"input,omitempty"`
}

// RegisterWebSocket configures the live cab driving WebSocket endpoint at /ws/cab.
func RegisterWebSocket(app *fiber.App) {
	app.Use("/ws", func(c *fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	})

	app.Get("/ws/cab", websocket.New(handleLiveCabWS))
}

func handleLiveCabWS(conn *websocket.Conn) {
	defer conn.Close()

	presets := domain.DefaultPresets()
	currentTrain := presets.Trains[0]
	currentRoute := presets.Routes[0]
	var currentCoast []domain.CoastZone

	session := control.NewCabSession(currentTrain, currentRoute, currentCoast)

	var writeMu sync.Mutex
	sendJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(v)
	}

	done := make(chan struct{})

	// Reader goroutine for real-time driver commands and session reconfiguration
	go func() {
		defer close(done)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg CabWSMessage
			if err := json.Unmarshal(raw, &msg); err != nil {
				continue
			}

			switch msg.Type {
			case "init":
				if msg.Train != nil {
					currentTrain = *msg.Train
				}
				if msg.Route != nil {
					currentRoute = *msg.Route
				}
				currentCoast = msg.CoastZones
				session = control.NewCabSession(currentTrain, currentRoute, currentCoast)
				if msg.Input != nil {
					session.SetInput(*msg.Input)
				}
			case "reset":
				session = control.NewCabSession(currentTrain, currentRoute, currentCoast)
			case "input":
				if msg.Input != nil {
					session.SetInput(*msg.Input)
				}
			}
		}
	}()

	// Simulation tick at 4 Hz (dt = 0.25 s) for responsive live cab feedback
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			frame := session.Step(0.25)
			if err := sendJSON(frame); err != nil {
				return
			}
		}
	}
}
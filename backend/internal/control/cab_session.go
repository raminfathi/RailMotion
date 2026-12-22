package control

import (
	"math"
	"sync"

	"github.com/raminfathi/railmotion/internal/domain"
	"github.com/raminfathi/railmotion/internal/physics"
)

// CabMode switches between human manual driving and automated ATO driving.
type CabMode string

const (
	CabModeManual CabMode = "manual"
	CabModeATO    CabMode = "ato"
)

// DriverInput represents live cab lever commands from the WebSocket client.
type DriverInput struct {
	Mode          CabMode `json:"mode"`
	ThrottleNotch float64 `json:"throttle_notch"` // 0.0 to 1.0
	BrakeCommand  float64 `json:"brake_command"`  // 0.0 to 1.0 (service brake)
	EmergencyStop bool    `json:"emergency_stop"` // Driver emergency mushroom button
}

// CabTelemetryFrame is streamed to the frontend DMI at each simulation tick.
type CabTelemetryFrame struct {
	Telemetry          domain.TelemetryPoint `json:"telemetry"`
	ATPStatus          ATPStatus             `json:"atp_status"`
	ATPIntervention    bool                  `json:"atp_intervention"`
	PermittedSpeedKmh  float64               `json:"permitted_speed_kmh"`
	WarningSpeedKmh    float64               `json:"warning_speed_kmh"`
	SBISpeedKmh        float64               `json:"sbi_speed_kmh"`
	EBISpeedKmh        float64               `json:"ebi_speed_kmh"`
	Mode               CabMode               `json:"mode"`
	ActiveThrottle     float64               `json:"active_throttle"`
	ActiveBrake        float64               `json:"active_brake"`
	NextStationName    string                `json:"next_station_name"`
	DistToNextStationM float64               `json:"dist_to_next_station_m"`
	Finished           bool                  `json:"finished"`
}

// CabSession maintains thread-safe live train physics + ATP supervision state.
type CabSession struct {
	mu           sync.Mutex
	train        domain.TrainConsist
	route        domain.TrackRoute
	atpCurves    []ATPCurvePoint
	coastZones   []domain.CoastZone
	input        DriverInput
	s            float64
	v            float64
	t            float64
	cumFuelL     float64
	cumEnergyKWh float64
	cumRegenKWh  float64
	atpStatus    ATPStatus
	stationDone  []bool
	dwellRemainS float64
	finished     bool
}

// NewCabSession initializes a live driving session at s=0, v=0 with precomputed ATP curves.
func NewCabSession(train domain.TrainConsist, route domain.TrackRoute, coastZones []domain.CoastZone) *CabSession {
	curves := ComputeATPCurves(train, route, DefaultATPConfig())
	return &CabSession{
		train:       train,
		route:       route,
		atpCurves:   curves,
		coastZones:  coastZones,
		input:       DriverInput{Mode: CabModeManual},
		atpStatus:   ATPNormal,
		stationDone: make([]bool, len(route.Stations)),
	}
}

// SetInput updates driver commands or switches between Manual and ATO modes.
func (c *CabSession) SetInput(in DriverInput) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if in.ThrottleNotch < 0 {
		in.ThrottleNotch = 0
	} else if in.ThrottleNotch > 1 {
		in.ThrottleNotch = 1
	}
	if in.BrakeCommand < 0 {
		in.BrakeCommand = 0
	} else if in.BrakeCommand > 1 {
		in.BrakeCommand = 1
	}
	c.input = in
}

// Step advances the live train simulation by dtS seconds and enforces ETCS/ATP supervision.
func (c *CabSession) Step(dtS float64) CabTelemetryFrame {
	c.mu.Lock()
	defer c.mu.Unlock()

	if dtS <= 0 {
		dtS = 0.25
	}

	totalDist := c.route.TotalLengthM()
	seg := segmentAt(c.route, c.s)
	atpPt := SampleATPCurve(c.atpCurves, c.s)
	vKmh := physics.MsToKmh(c.v)

	c.atpStatus = EvaluateATPSupervision(atpPt, vKmh, c.atpStatus)
	atpIntervention := c.atpStatus == ATPSBIActive || c.atpStatus == ATPEBIActive

	// Handle end of route
	if c.s >= totalDist-0.5 && c.v <= 0.2 {
		c.finished = true
		c.v = 0
	}

	// Handle active station dwell timer
	if c.dwellRemainS > 0 {
		c.dwellRemainS -= dtS
		e := physics.ComputeInstantEnergy(c.train, 0, 0, 0, dtS)
		c.cumFuelL += e.FuelConsumedL
		c.cumEnergyKWh += e.EnergyConsumedKWh
		c.t += dtS
		return c.buildFrame(seg, atpPt, 0, 0, 0, domain.RegimeDwell, e, atpIntervention, 0, 0)
	}

	// Check station arrival
	for i, st := range c.route.Stations {
		if !c.stationDone[i] && c.s >= st.PositionM-2.0 && c.v <= 0.6 {
			c.stationDone[i] = true
			c.s = st.PositionM
			c.v = 0
			c.dwellRemainS = st.DwellTimeS
			break
		}
	}

	// Determine effective throttle and brake commands
	throttle := c.input.ThrottleNotch
	brake := c.input.BrakeCommand
	if c.input.Mode == CabModeATO {
		throttle, brake = c.computeATOCommands(atpPt.PermittedKmh, vKmh)
	}

	// ATP / Emergency overrides driver throttle completely
	if c.input.EmergencyStop || c.atpStatus == ATPEBIActive {
		throttle = 0
		brake = 1.0
	} else if c.atpStatus == ATPSBIActive {
		throttle = 0
		brake = 1.0
	}

	if c.finished {
		throttle = 0
		brake = 1.0
	}

	mTotalKg := c.train.TotalMassTon() * 1000.0
	me := c.train.EffectiveMassKg()

	var teKgf, brakeKgf float64
	var regime domain.DrivingRegime

	if c.input.EmergencyStop || c.atpStatus == ATPEBIActive {
		brakeKgf = mTotalKg * c.train.EmergencyBrakeBeta
		regime = domain.RegimeEmergencyBrake
	} else if brake > 0.01 {
		brakeKgf = mTotalKg * c.train.ServiceBrakeBeta * brake
		regime = domain.RegimeServiceBrake
	} else if throttle > 0.01 {
		teKgf = physics.TractiveEffortKgf(c.train, c.v, throttle)
		if vKmh <= TransitionSpeedProxy(c.train) {
			regime = domain.RegimeAccelAdhesion
		} else {
			regime = domain.RegimeAccelPower
		}
	} else {
		regime = domain.RegimeCoast
	}

	// Single-step RK4 integration for smooth real-time dynamics
	rr := physics.TotalResistanceKgf(c.train, c.v, seg.GradePermille, seg.CurveRadiusM)
	accelFunc := func(vel float64) float64 {
		if vel < 0 {
			vel = 0
		}
		r := physics.TotalResistanceKgf(c.train, vel, seg.GradePermille, seg.CurveRadiusM)
		teLocal := 0.0
		if throttle > 0.01 && brake <= 0.01 && !atpIntervention && !c.input.EmergencyStop {
			teLocal = physics.TractiveEffortKgf(c.train, vel, throttle)
		}
		return (physics.GravityMS2 * (teLocal - brakeKgf - r)) / me
	}

	k1v := accelFunc(c.v)
	k1s := c.v
	v2 := math.Max(0, c.v+0.5*dtS*k1v)
	k2v := accelFunc(v2)
	k2s := v2
	v3 := math.Max(0, c.v+0.5*dtS*k2v)
	k3v := accelFunc(v3)
	k3s := v3
	v4 := math.Max(0, c.v+dtS*k3v)
	k4v := accelFunc(v4)
	k4s := v4

	nextS := math.Min(totalDist, c.s+(dtS/6.0)*(k1s+2*k2s+2*k3s+k4s))
	nextV := math.Max(0, c.v+(dtS/6.0)*(k1v+2*k2v+2*k3v+k4v))
	avgAccel := (k1v + 2*k2v + 2*k3v + k4v) / 6.0

	energyStep := physics.ComputeInstantEnergy(c.train, teKgf, brakeKgf, 0.5*(c.v+nextV), dtS)
	c.cumFuelL += energyStep.FuelConsumedL
	c.cumEnergyKWh += energyStep.EnergyConsumedKWh
	c.cumRegenKWh += energyStep.EnergyRegenKWh

	c.s = nextS
	c.v = nextV
	c.t += dtS

	return c.buildFrame(seg, atpPt, teKgf, rr, brakeKgf, regime, energyStep, atpIntervention, throttle, brake, avgAccel)
}

func (c *CabSession) computeATOCommands(permittedKmh, vKmh float64) (throttle, brake float64) {
	// Check if currently inside an Eco-Driving coasting zone
	for _, cz := range c.coastZones {
		if c.s >= cz.StartM && c.s <= cz.EndM && vKmh > 15.0 && vKmh <= permittedKmh-1.0 {
			return 0, 0
		}
	}

	errKmh := permittedKmh - vKmh
	switch {
	case errKmh < -1.5:
		return 0, math.Min(1.0, (-errKmh)/8.0)
	case errKmh < 0:
		return 0, 0.15
	case errKmh < 2.0:
		return math.Max(0.1, errKmh/2.0*0.4), 0
	default:
		return 1.0, 0
	}
}

func (c *CabSession) buildFrame(
	seg domain.TrackSegment,
	atpPt ATPCurvePoint,
	teKgf, rrKgf, brakeKgf float64,
	regime domain.DrivingRegime,
	e physics.InstantEnergyStep,
	atpIntervention bool,
	throttle, brake float64,
	accelOpt ...float64,
) CabTelemetryFrame {
	accel := 0.0
	if len(accelOpt) > 0 {
		accel = accelOpt[0]
	}
	nextName := "Route End"
	distNext := math.Max(0, c.route.TotalLengthM()-c.s)
	for i, st := range c.route.Stations {
		if !c.stationDone[i] && st.PositionM >= c.s {
			nextName = st.Name
			distNext = st.PositionM - c.s
			break
		}
	}

	return CabTelemetryFrame{
		Telemetry: domain.TelemetryPoint{
			TimeS:             c.t,
			PositionM:         c.s,
			SpeedKmh:          physics.MsToKmh(c.v),
			SpeedMS:           c.v,
			SpeedLimitKmh:     atpPt.MRSPKmh,
			AccelMS2:          accel,
			GradePermille:     seg.GradePermille,
			CurveRadiusM:      seg.CurveRadiusM,
			TractiveEffortKgf: teKgf,
			ResistanceKgf:     rrKgf,
			BrakingForceKgf:   brakeKgf,
			Regime:            regime,
			PowerWheelKW:      e.PowerWheelKW,
			FuelRateLPH:       e.FuelRateLPH,
			CumFuelLiters:     c.cumFuelL,
			CumEnergyKWh:      c.cumEnergyKWh - c.cumRegenKWh,
			CumRegenKWh:       c.cumRegenKWh,
		},
		ATPStatus:          c.atpStatus,
		ATPIntervention:    atpIntervention,
		PermittedSpeedKmh:  atpPt.PermittedKmh,
		WarningSpeedKmh:    atpPt.WarningKmh,
		SBISpeedKmh:        atpPt.SBIKmh,
		EBISpeedKmh:        atpPt.EBIKmh,
		Mode:               c.input.Mode,
		ActiveThrottle:     throttle,
		ActiveBrake:        brake,
		NextStationName:    nextName,
		DistToNextStationM: distNext,
		Finished:           c.finished,
	}
}

func TransitionSpeedProxy(train domain.TrainConsist) float64 {
	return physics.TransitionSpeedKmh(train)
}

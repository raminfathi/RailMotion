package control

import (
	"math"
	"sort"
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
	IndicationSpeedKmh float64               `json:"indication_speed_kmh,omitempty"`
	PermittedSpeedKmh  float64               `json:"permitted_speed_kmh"`
	WarningSpeedKmh    float64               `json:"warning_speed_kmh"`
	SBISpeedKmh        float64               `json:"sbi_speed_kmh"`
	EBISpeedKmh        float64               `json:"ebi_speed_kmh"`
	TSRActive          bool                  `json:"tsr_active,omitempty"`
	Mode               CabMode               `json:"mode"`
	ActiveThrottle     float64               `json:"active_throttle"`
	ActiveBrake        float64               `json:"active_brake"`
	NextStationName    string                `json:"next_station_name"`
	DistToNextStationM float64               `json:"dist_to_next_station_m"`
	Finished           bool                  `json:"finished"`
}

// CabSession maintains thread-safe live train physics + dynamic Movement Authority ATP supervision.
type CabSession struct {
	mu             sync.Mutex
	train          domain.TrainConsist
	route          domain.TrackRoute
	env            domain.EnvironmentConfig
	atpCfg         ATPConfig
	atpCurves      []ATPCurvePoint
	coastZones     []domain.CoastZone
	stations       []domain.StationStop
	nextStationIdx int
	input          DriverInput
	s              float64
	v              float64
	t              float64
	brakeTempC     float64
	cumBrakeHeatMJ float64
	cumFuelL       float64
	cumEnergyKWh   float64
	cumRegenKWh    float64
	atpStatus      ATPStatus
	dwellRemainS   float64
	finished       bool
}

// NewCabSession initializes a live driving session at s=0, v=0 with default dry environment.
func NewCabSession(train domain.TrainConsist, route domain.TrackRoute, coastZones []domain.CoastZone) *CabSession {
	return NewCabSessionWithEnv(train, route, coastZones, domain.EnvironmentConfig{})
}

// NewCabSessionWithEnv initializes a live driving session with full weather/adhesion & dynamic MA.
func NewCabSessionWithEnv(
	train domain.TrainConsist,
	route domain.TrackRoute,
	coastZones []domain.CoastZone,
	env domain.EnvironmentConfig,
) *CabSession {
	totalDist := route.TotalLengthM()
	stations := make([]domain.StationStop, 0, len(route.Stations))
	for _, st := range route.Stations {
		if st.PositionM > 1.0 && st.PositionM < totalDist-1.0 {
			stations = append(stations, st)
		}
	}
	sort.Slice(stations, func(i, j int) bool {
		return stations[i].PositionM < stations[j].PositionM
	})

	atpCfg := DefaultATPConfig()
	atpCfg.Environment = env

	session := &CabSession{
		train:      train,
		route:      route,
		env:        env,
		atpCfg:     atpCfg,
		coastZones: coastZones,
		stations:   stations,
		input:      DriverInput{Mode: CabModeManual},
		brakeTempC: env.EffectiveAmbientTempC(),
		atpStatus:  ATPNormal,
	}
	session.refreshMovementAuthority()
	return session
}

// refreshMovementAuthority updates ETCS curves up to the next unvisited station (or route end),
// preventing false EBI intervention when departing an intermediate station after dwell.
func (c *CabSession) refreshMovementAuthority() {
	eoaM := c.route.TotalLengthM()
	if c.nextStationIdx < len(c.stations) {
		eoaM = c.stations[c.nextStationIdx].PositionM
	}
	c.atpCurves = ComputeATPCurvesForEOA(c.train, c.route, c.atpCfg, eoaM)
}

// UpdateTSRs injects or clears Temporary Speed Restrictions mid-run and immediately
// recomputes the active ETCS SUBSET-026 braking supervision curves.
func (c *CabSession) UpdateTSRs(tsrs []domain.TemporarySpeedRestriction) {
	c.mu.Lock()
	defer c.mu.Unlock()
	copied := make([]domain.TemporarySpeedRestriction, len(tsrs))
	copy(copied, tsrs)
	c.route.TSRs = copied
	c.refreshMovementAuthority()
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
	if in.Mode != CabModeATO {
		in.Mode = CabModeManual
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
	trainLen := c.train.TotalLengthM()
	totalAxles := c.train.TotalAxles()
	ambientTempC := c.env.EffectiveAmbientTempC()

	effTrack := physics.EffectiveTrackProfile(c.route, c.s, trainLen)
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
		e := physics.ComputeInstantEnergyWithDynamic(c.train, 0, 0, 0, dtS)
		c.cumFuelL += e.FuelConsumedL
		c.cumEnergyKWh += e.EnergyConsumedKWh
		c.brakeTempC, _ = physics.BrakeThermalStep(c.brakeTempC, 0, 0, dtS, totalAxles, ambientTempC)
		c.t += dtS
		if c.dwellRemainS <= 0 {
			c.dwellRemainS = 0
			// Dwell finished: extend Movement Authority to the next station / EOA
			c.refreshMovementAuthority()
			atpPt = SampleATPCurve(c.atpCurves, c.s)
			c.atpStatus = ATPNormal
		}
		return c.buildFrame(effTrack, atpPt, 0, 0, false, 0, 0, 0, 0, domain.RegimeDwell, e, false, 0, 0, 0)
	}

	// Check arrival at the active target station only (monotonic index)
	if c.nextStationIdx < len(c.stations) {
		st := c.stations[c.nextStationIdx]
		if c.s >= st.PositionM-2.5 && c.v <= 0.8 {
			c.nextStationIdx++
			c.s = st.PositionM
			c.v = 0
			c.dwellRemainS = st.DwellTimeS
			if c.dwellRemainS <= 0 {
				c.refreshMovementAuthority()
			}
			e := physics.ComputeInstantEnergyWithDynamic(c.train, 0, 0, 0, dtS)
			c.t += dtS
			return c.buildFrame(effTrack, atpPt, 0, 0, false, 0, 0, 0, 0, domain.RegimeDwell, e, false, 0, 0, 0)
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
	serviceBeta := physics.EffectiveBrakeBeta(c.train, false, c.env)
	emergencyBeta := physics.EffectiveBrakeBeta(c.train, true, c.env)

	var teKgf, brakeKgf, adhLimitKgf float64
	var wheelSlip bool
	var regime domain.DrivingRegime

	adhLimitKgf = physics.AdhesionForceLimitKgf(c.train, vKmh, c.env)
	isEmergency := c.input.EmergencyStop || c.atpStatus == ATPEBIActive

	if isEmergency {
		brakeKgf = mTotalKg * emergencyBeta
		regime = domain.RegimeEmergencyBrake
	} else if brake > 0.01 {
		brakeKgf = mTotalKg * serviceBeta * brake
		regime = domain.RegimeServiceBrake
	} else if throttle > 0.01 {
		teKgf, adhLimitKgf, wheelSlip = physics.TractiveEffortAdvancedKgf(c.train, c.v, throttle, c.env)
		if vKmh <= TransitionSpeedProxy(c.train) || wheelSlip {
			regime = domain.RegimeAccelAdhesion
		} else {
			regime = domain.RegimeAccelPower
		}
	} else {
		regime = domain.RegimeCoast
	}

	// Single-step RK4 integration with distributed track state and advanced adhesion/resistance
	rr := physics.TotalResistanceAdvancedKgf(c.train, c.v, effTrack, c.env)
	accelFunc := func(pos, vel float64) float64 {
		if vel < 0 {
			vel = 0
		}
		tr := physics.EffectiveTrackProfile(c.route, pos, trainLen)
		r := physics.TotalResistanceAdvancedKgf(c.train, vel, tr, c.env)
		teLocal := 0.0
		if throttle > 0.01 && brake <= 0.01 && !atpIntervention && !c.input.EmergencyStop {
			teLocal, _, _ = physics.TractiveEffortAdvancedKgf(c.train, vel, throttle, c.env)
		}
		return (physics.GravityMS2 * (teLocal - brakeKgf - r)) / me
	}

	k1v := accelFunc(c.s, c.v)
	k1s := c.v
	v2 := math.Max(0, c.v+0.5*dtS*k1v)
	k2v := accelFunc(c.s+0.5*dtS*k1s, v2)
	k2s := v2
	v3 := math.Max(0, c.v+0.5*dtS*k2v)
	k3v := accelFunc(c.s+0.5*dtS*k2s, v3)
	k3s := v3
	v4 := math.Max(0, c.v+dtS*k3v)
	k4v := accelFunc(c.s+dtS*k3s, v4)
	k4s := v4

	nextS := math.Min(totalDist, c.s+(dtS/6.0)*(k1s+2*k2s+2*k3s+k4s))
	nextV := math.Max(0, c.v+(dtS/6.0)*(k1v+2*k2v+2*k3v+k4v))
	avgAccel := (k1v + 2*k2v + 2*k3v + k4v) / 6.0

	vAvg := 0.5 * (c.v + nextV)
	dynBrakeKgf, pneuBrakeKgf := physics.SplitBrakingForce(c.train, brakeKgf, vAvg, isEmergency, c.env)
	var stepHeatMJ float64
	c.brakeTempC, stepHeatMJ = physics.BrakeThermalStep(c.brakeTempC, pneuBrakeKgf, vAvg, dtS, totalAxles, ambientTempC)
	c.cumBrakeHeatMJ += stepHeatMJ

	energyStep := physics.ComputeInstantEnergyWithDynamic(c.train, teKgf, dynBrakeKgf, vAvg, dtS)
	c.cumFuelL += energyStep.FuelConsumedL
	c.cumEnergyKWh += energyStep.EnergyConsumedKWh
	c.cumRegenKWh += energyStep.EnergyRegenKWh

	c.s = nextS
	c.v = nextV
	c.t += dtS

	return c.buildFrame(
		effTrack, atpPt, teKgf, adhLimitKgf, wheelSlip, rr, brakeKgf, dynBrakeKgf, pneuBrakeKgf,
		regime, energyStep, atpIntervention, throttle, brake, avgAccel,
	)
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
	effTrack physics.EffectiveTrackState,
	atpPt ATPCurvePoint,
	teKgf, adhLimitKgf float64,
	wheelSlip bool,
	rrKgf, brakeKgf, dynBrakeKgf, pneuBrakeKgf float64,
	regime domain.DrivingRegime,
	e physics.InstantEnergyStep,
	atpIntervention bool,
	throttle, brake, accel float64,
) CabTelemetryFrame {
	nextName := "Route End"
	distNext := math.Max(0, c.route.TotalLengthM()-c.s)
	if c.nextStationIdx < len(c.stations) {
		st := c.stations[c.nextStationIdx]
		nextName = st.Name
		distNext = math.Max(0, st.PositionM-c.s)
	}

	return CabTelemetryFrame{
		Telemetry: domain.TelemetryPoint{
			TimeS:             c.t,
			PositionM:         c.s,
			SpeedKmh:          physics.MsToKmh(c.v),
			SpeedMS:           c.v,
			SpeedLimitKmh:     atpPt.MRSPKmh,
			AccelMS2:          accel,
			GradePermille:     effTrack.GradePermille,
			CurveRadiusM:      effTrack.EffectiveCurveRadiusM,
			InTunnel:          effTrack.InTunnel,
			TractiveEffortKgf: teKgf,
			AdhesionLimitKgf:  adhLimitKgf,
			WheelSlipActive:   wheelSlip,
			ResistanceKgf:     rrKgf,
			BrakingForceKgf:   brakeKgf,
			DynamicBrakeKgf:   dynBrakeKgf,
			PneumaticBrakeKgf: pneuBrakeKgf,
			BrakeTempC:        c.brakeTempC,
			CumBrakeHeatMJ:    c.cumBrakeHeatMJ,
			Regime:            regime,
			PowerWheelKW:      e.PowerWheelKW,
			FuelRateLPH:       e.FuelRateLPH,
			CumFuelLiters:     c.cumFuelL,
			CumEnergyKWh:      c.cumEnergyKWh - c.cumRegenKWh,
			CumRegenKWh:       c.cumRegenKWh,
		},
		ATPStatus:          c.atpStatus,
		ATPIntervention:    atpIntervention,
		IndicationSpeedKmh: atpPt.IndicationKmh,
		PermittedSpeedKmh:  atpPt.PermittedKmh,
		WarningSpeedKmh:    atpPt.WarningKmh,
		SBISpeedKmh:        atpPt.SBIKmh,
		EBISpeedKmh:        atpPt.EBIKmh,
		TSRActive:          effTrack.TSRActive,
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

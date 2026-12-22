package domain

// PresetCatalog groups built-in train consists and track corridors for the UI and API.
type PresetCatalog struct {
	Trains []TrainConsist `json:"trains"`
	Routes []TrackRoute   `json:"routes"`
}

func davisForCategory(cat VehicleCategory) DavisCoeffs {
	switch cat {
	case CategoryLocomotive, CategoryEMU:
		return DavisCoeffs{A: 0.65, B: 13.2, C: 0.00931, D: 0.00453, AreaM2: 12.3}
	case CategoryFreightWagon:
		return DavisCoeffs{A: 0.65, B: 13.2, C: 0.01395, D: 0.000944, AreaM2: 8.6}
	default:
		return DavisCoeffs{A: 0.65, B: 13.2, C: 0.00931, D: 0.000642, AreaM2: 8.6}
	}
}

// DefaultPresets returns realistic Iranian & international rolling stock and route profiles.
func DefaultPresets() PresetCatalog {
	passengerCoach := WagonSpec{
		ID:       "pass_coach_48t",
		Name:     "Passenger Coach (4-Axle, 48t)",
		Category: CategoryPassengerWagon,
		MassTon:  48.0,
		LengthM:  26.4,
		Axles:    4,
		Davis:    davisForCategory(CategoryPassengerWagon),
	}

	freightGondola := WagonSpec{
		ID:       "freight_80t",
		Name:     "Heavy Freight Wagon (4-Axle, 80t)",
		Category: CategoryFreightWagon,
		MassTon:  80.0,
		LengthM:  14.5,
		Axles:    4,
		Davis:    davisForCategory(CategoryFreightWagon),
	}

	metroTrailer := WagonSpec{
		ID:       "emu_trailer_42t",
		Name:     "EMU Trailer Car (4-Axle, 42t)",
		Category: CategoryPassengerWagon,
		MassTon:  42.0,
		LengthM:  25.0,
		Axles:    4,
		Davis:    davisForCategory(CategoryPassengerWagon),
	}

	er24pc := LocomotiveSpec{
		ID:                 "er24pc",
		Name:               "Siemens ER24PC (IranRunner)",
		Propulsion:         PropulsionDieselElectric,
		MassTon:            86.0,
		LengthM:            19.9,
		Axles:              4,
		PoweredAxles:       4,
		EnginePowerHP:      3200.0,
		TransmissionEff:    0.84,
		MaxStartingTEKgf:   30600.0,
		ContinuousTEKgf:    24000.0,
		MaxDynamicBrakeKgf: 15500.0,
		MaxDynamicBrakeKW:  2400.0,
		MaxSpeedKmh:        160.0,
		AdhesionCoeffStart: 0.35,
		Davis:              davisForCategory(CategoryLocomotive),
		DieselProfile: &DieselFuelProfile{
			BSFCOptimalGPerKWh: 205.0,
			BSFCIdleLowGPerKWh: 250.0,
			IdleFuelLPH:        16.0,
			AuxPowerKW:         50.0,
			FuelDensityKgPerL:  0.84,
			CO2KgPerLiter:      2.68,
		},
	}

	ad43c := LocomotiveSpec{
		ID:                 "ad43c",
		Name:               "Alstom AD43C",
		Propulsion:         PropulsionDieselElectric,
		MassTon:            120.0,
		LengthM:            21.2,
		Axles:              6,
		PoweredAxles:       6,
		EnginePowerHP:      4300.0,
		TransmissionEff:    0.83,
		MaxStartingTEKgf:   40000.0,
		ContinuousTEKgf:    31000.0,
		MaxDynamicBrakeKgf: 20500.0,
		MaxDynamicBrakeKW:  3000.0,
		MaxSpeedKmh:        150.0,
		AdhesionCoeffStart: 0.33,
		Davis:              davisForCategory(CategoryLocomotive),
		DieselProfile: &DieselFuelProfile{
			BSFCOptimalGPerKWh: 208.0,
			BSFCIdleLowGPerKWh: 255.0,
			IdleFuelLPH:        18.0,
			AuxPowerKW:         60.0,
			FuelDensityKgPerL:  0.84,
			CO2KgPerLiter:      2.68,
		},
	}

	gt26cw := LocomotiveSpec{
		ID:                 "gt26cw",
		Name:               "EMD GT26CW (Heavy Freight)",
		Propulsion:         PropulsionDieselElectric,
		MassTon:            120.0,
		LengthM:            19.5,
		Axles:              6,
		PoweredAxles:       6,
		EnginePowerHP:      3300.0,
		TransmissionEff:    0.82,
		MaxStartingTEKgf:   36000.0,
		ContinuousTEKgf:    28500.0,
		MaxDynamicBrakeKgf: 22000.0,
		MaxDynamicBrakeKW:  2600.0,
		MaxSpeedKmh:        120.0,
		AdhesionCoeffStart: 0.32,
		Davis:              davisForCategory(CategoryLocomotive),
		DieselProfile: &DieselFuelProfile{
			BSFCOptimalGPerKWh: 214.0,
			BSFCIdleLowGPerKWh: 265.0,
			IdleFuelLPH:        19.0,
			AuxPowerKW:         25.0,
			FuelDensityKgPerL:  0.84,
			CO2KgPerLiter:      2.68,
		},
	}

	hsEMU := LocomotiveSpec{
		ID:                 "hs_emu_power",
		Name:               "High-Speed EMU Power Unit (25kV AC)",
		Propulsion:         PropulsionElectric,
		MassTon:            55.0,
		LengthM:            25.0,
		Axles:              4,
		PoweredAxles:       4,
		EnginePowerHP:      2400.0, // ~1765 kW per motor car
		TransmissionEff:    0.90,
		MaxStartingTEKgf:   16500.0,
		ContinuousTEKgf:    12000.0,
		MaxDynamicBrakeKgf: 11500.0,
		MaxDynamicBrakeKW:  1800.0,
		MaxSpeedKmh:        250.0,
		AdhesionCoeffStart: 0.30,
		Davis:              davisForCategory(CategoryEMU),
		ElectricProfile: &ElectricEnergyProfile{
			CatenaryEfficiency: 0.89,
			RegenEfficiency:    0.75,
			MaxRegenPowerKW:    1500.0,
			AuxPowerKW:         35.0,
			CO2KgPerKWh:        0.45,
		},
	}

	trains := []TrainConsist{
		{
			Name:               "ER24PC IranRunner + 10 Passenger Coaches",
			Locomotive:         er24pc,
			NumLocomotives:     1,
			Wagon:              passengerCoach,
			NumWagons:          10,
			RotatingMassGamma:  0.07,
			ServiceBrakeBeta:   0.09,
			EmergencyBrakeBeta: 0.13,
		},
		{
			Name:               "Alstom AD43C + 14 Passenger Coaches",
			Locomotive:         ad43c,
			NumLocomotives:     1,
			Wagon:              passengerCoach,
			NumWagons:          14,
			RotatingMassGamma:  0.07,
			ServiceBrakeBeta:   0.085,
			EmergencyBrakeBeta: 0.125,
		},
		{
			Name:               "2x EMD GT26CW + 36 Freight Wagons (3,120t)",
			Locomotive:         gt26cw,
			NumLocomotives:     2,
			Wagon:              freightGondola,
			NumWagons:          36,
			RotatingMassGamma:  0.06,
			ServiceBrakeBeta:   0.065,
			EmergencyBrakeBeta: 0.10,
		},
		{
			Name:               "High-Speed EMU (4 Motor + 4 Trailer Cars)",
			Locomotive:         hsEMU,
			NumLocomotives:     4,
			Wagon:              metroTrailer,
			NumWagons:          4,
			RotatingMassGamma:  0.08,
			ServiceBrakeBeta:   0.105,
			EmergencyBrakeBeta: 0.145,
		},
	}

	routes := []TrackRoute{
		{
			ID:   "flat-express",
			Name: "Flat High-Speed Corridor (80 km)",
			Segments: []TrackSegment{
				{StartM: 0, EndM: 35000, GradePermille: 0.0, CurveRadiusM: 0, SpeedLimitKmh: 160},
				{StartM: 35000, EndM: 50000, GradePermille: 3.0, CurveRadiusM: 2500, SpeedLimitKmh: 140},
				{StartM: 50000, EndM: 80000, GradePermille: -2.0, CurveRadiusM: 0, SpeedLimitKmh: 160},
			},
			Stations: []StationStop{
				{Name: "Intermediate Hub", PositionM: 40000, DwellTimeS: 90},
			},
		},
		{
			ID:   "alborz-mountain",
			Name: "Alborz Mountain Line (+28‰ Ruling Grade & Tunnels, 45 km)",
			Segments: []TrackSegment{
				{StartM: 0, EndM: 8000, GradePermille: 10.0, CurveRadiusM: 800, SpeedLimitKmh: 100},
				{StartM: 8000, EndM: 16500, GradePermille: 28.0, CurveRadiusM: 300, SpeedLimitKmh: 65},
				{StartM: 16500, EndM: 22000, GradePermille: 28.0, CurveRadiusM: 350, SpeedLimitKmh: 65, IsTunnel: true, TunnelFactor: 1.85},
				{StartM: 22000, EndM: 27000, GradePermille: 4.0, CurveRadiusM: 600, SpeedLimitKmh: 85},
				{StartM: 27000, EndM: 33000, GradePermille: -22.0, CurveRadiusM: 350, SpeedLimitKmh: 70, IsTunnel: true, TunnelFactor: 1.8},
				{StartM: 33000, EndM: 45000, GradePermille: -22.0, CurveRadiusM: 350, SpeedLimitKmh: 70},
			},
			Stations: []StationStop{
				{Name: "Summit Pass (Gaduk)", PositionM: 24500, DwellTimeS: 120},
			},
		},
		{
			ID:   "urban-metro",
			Name: "Urban Metro Corridor (16 km, 5 Stops, Underground)",
			Segments: []TrackSegment{
				{StartM: 0, EndM: 4000, GradePermille: 2.0, CurveRadiusM: 500, SpeedLimitKmh: 85, IsTunnel: true, TunnelFactor: 1.9},
				{StartM: 4000, EndM: 9000, GradePermille: -4.0, CurveRadiusM: 400, SpeedLimitKmh: 80, IsTunnel: true, TunnelFactor: 1.9},
				{StartM: 9000, EndM: 16000, GradePermille: 5.0, CurveRadiusM: 600, SpeedLimitKmh: 85},
			},
			Stations: []StationStop{
				{Name: "Station B", PositionM: 3200, DwellTimeS: 30},
				{Name: "Station C", PositionM: 6800, DwellTimeS: 30},
				{Name: "Station D", PositionM: 10500, DwellTimeS: 35},
				{Name: "Station E", PositionM: 13400, DwellTimeS: 30},
			},
		},
	}

	return PresetCatalog{Trains: trains, Routes: routes}
}

package domain

// VehicleCategory نوع وسیله نقلیه برای انتخاب ضرایب دیویس یا کاربری
type VehicleCategory string

const (
	CategoryLocomotive     VehicleCategory = "locomotive"
	CategoryFreightWagon   VehicleCategory = "freight_wagon"
	CategoryPassengerWagon VehicleCategory = "passenger_wagon"
	CategoryEMU            VehicleCategory = "emu"
)

// PropulsionType نوع سیستم رانش قطار
type PropulsionType string

const (
	PropulsionDieselElectric PropulsionType = "diesel_electric"
	PropulsionElectric       PropulsionType = "electric"
)

// DavisCoeffs ضرایب معادله مقاومت اصلی دیویس (واحد نهایی kgf/ton با سرعت km/h)
type DavisCoeffs struct {
	A      float64 `json:"a"`       // ثابت مقاومت یاتاقان و غلتش
	B      float64 `json:"b"`       // ضریب بار محوری
	C      float64 `json:"c"`       // مقاومت فلنج و نوسان (ضریب v)
	D      float64 `json:"d"`       // ضریب آیرودینامیک (ضریب v^2)
	AreaM2 float64 `json:"area_m2"` // سطح مقطع موثر a (متر مربع)
}

// DieselFuelProfile مشخصات مصرف سوخت موتور دیزل-الکتریک
type DieselFuelProfile struct {
	BSFCOptimalGPerKWh float64 `json:"bsfc_optimal_g_per_kwh"`  // مثلاً 208 g/kWh در بار بهینه
	BSFCIdleLowGPerKWh float64 `json:"bsfc_idle_low_g_per_kwh"` // مثلاً 255 g/kWh در بار بسیار کم
	IdleFuelLPH        float64 `json:"idle_fuel_lph"`           // مصرف درجا در حالت Coast/Brake/Stop (L/h)
	AuxPowerKW         float64 `json:"aux_power_kw"`            // بار کمکی + HEP واگن‌های مسافری (kW)
	FuelDensityKgPerL  float64 `json:"fuel_density_kg_per_l"`   // چگالی گازوئیل (پیش‌فرض 0.84)
	CO2KgPerLiter      float64 `json:"co2_kg_per_liter"`        // انتشار CO2 (پیش‌فرض 2.68 kg/L)
}

// ElectricEnergyProfile مشخصات مصرف انرژی و ترمز احیایی قطار برقی
type ElectricEnergyProfile struct {
	CatenaryEfficiency float64 `json:"catenary_efficiency"` // راندمان شبکه بالاسری و مبدل (مثلاً 0.88)
	RegenEfficiency    float64 `json:"regen_efficiency"`    // راندمان بازیابی انرژی در ترمز احیایی (مثلاً 0.72)
	MaxRegenPowerKW    float64 `json:"max_regen_power_kw"`  // سقف توان قابل تزریق به شبکه (kW)
	AuxPowerKW         float64 `json:"aux_power_kw"`        // تهویه و بار کمکی (kW)
	CO2KgPerKWh        float64 `json:"co2_kg_per_kwh"`      // شدت کربن شبکه برق (مثلاً 0.45 kg/kWh)
}

// RailCondition وضعیت ریل و شرایط جوی برای محاسبه ضریب چسبندگی
type RailCondition string

const (
	RailDry         RailCondition = "dry"          // ریل خشک (ضریب 1.00)
	RailWet         RailCondition = "wet"          // ریل خیس / بارانی (ضریب 0.72)
	RailLowAdhesion RailCondition = "low_adhesion" // برف / برگ‌ریزان / چسبندگی پایین (ضریب 0.45)
)

// EnvironmentConfig شرایط محیطی و جوی اجرای شبیه‌سازی
type EnvironmentConfig struct {
	RailCondition      RailCondition `json:"rail_condition,omitempty"`       // dry | wet | low_adhesion
	UseCurtiusKniffler bool          `json:"use_curtius_kniffler,omitempty"` // فعال‌سازی فرمول Curtius-Kniffler
	HeadwindKmh        float64       `json:"headwind_kmh,omitempty"`         // سرعت باد روبه‌رو (+ روبه‌رو، - موافق) بر حسب km/h
	AmbientTempC       float64       `json:"ambient_temp_c,omitempty"`       // دمای محیط برای مدل حرارتی ترمز (پیش‌فرض 20°C)
}

// EffectiveRailCondition مقدار نرمال‌شده وضعیت ریل را برمی‌گرداند
func (e EnvironmentConfig) EffectiveRailCondition() RailCondition {
	switch e.RailCondition {
	case RailWet, RailLowAdhesion, RailDry:
		return e.RailCondition
	default:
		return RailDry
	}
}

// EffectiveAmbientTempC دمای محیط موثر را برمی‌گرداند
func (e EnvironmentConfig) EffectiveAmbientTempC() float64 {
	if e.AmbientTempC == 0 {
		return 20.0
	}
	return e.AmbientTempC
}

// LocomotiveSpec مشخصات فنی هر دستگاه لکوموتیو (یا واحد موتوردار)
type LocomotiveSpec struct {
	ID                 string                 `json:"id"`
	Name               string                 `json:"name"`
	Propulsion         PropulsionType         `json:"propulsion"`
	MassTon            float64                `json:"mass_ton"`                       // وزن هر لکوموتیو (ton)
	LengthM            float64                `json:"length_m,omitempty"`             // طول هر لکوموتیو (m)
	Axles              int                    `json:"axles"`                          // تعداد محور (n_L)
	PoweredAxles       int                    `json:"powered_axles"`                  // تعداد محور محرک
	EnginePowerHP      float64                `json:"engine_power_hp"`                // توان موتور N_e (اسب بخار)
	TransmissionEff    float64                `json:"transmission_eff"`               // راندمان انتقال قدرت eta
	MaxStartingTEKgf   float64                `json:"max_starting_te_kgf"`            // نیروی کشش چسبندگی T_con (kgf)
	ContinuousTEKgf    float64                `json:"continuous_te_kgf"`              // نیروی کشش مداوم F_K (kgf)
	MaxDynamicBrakeKgf float64                `json:"max_dynamic_brake_kgf,omitempty"` // حداکثر نیروی ترمز دینامیکی (kgf)
	MaxDynamicBrakeKW  float64                `json:"max_dynamic_brake_kw,omitempty"`  // سقف توان ترمز دینامیکی/رئوستاتیک (kW)
	MaxSpeedKmh        float64                `json:"max_speed_kmh"`                  // حداکثر سرعت مجاز لکوموتیو (km/h)
	AdhesionCoeffStart float64                `json:"adhesion_coeff_start"`           // ضریب چسبندگی راه‌اندازی Psi_K
	Davis              DavisCoeffs            `json:"davis"`
	DieselProfile      *DieselFuelProfile     `json:"diesel_profile,omitempty"`
	ElectricProfile    *ElectricEnergyProfile `json:"electric_profile,omitempty"`
}

// WagonSpec مشخصات هر واگن
type WagonSpec struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Category VehicleCategory `json:"category"`
	MassTon  float64         `json:"mass_ton"`           // وزن هر واگن با بار (ton)
	LengthM  float64         `json:"length_m,omitempty"` // طول هر واگن (m)
	Axles    int             `json:"axles"`              // تعداد محور (n_w)
	Davis    DavisCoeffs     `json:"davis"`
}

// TrainConsist ترکیب کامل قطار
type TrainConsist struct {
	Name               string         `json:"name"`
	Locomotive         LocomotiveSpec `json:"locomotive"`
	NumLocomotives     int            `json:"num_locomotives"` // N_L
	Wagon              WagonSpec      `json:"wagon"`
	NumWagons          int            `json:"num_wagons"`           // N_w
	RotatingMassGamma  float64        `json:"rotating_mass_gamma"`  // ضریب جرم چرخشی gamma (معمولاً 0.06 تا 0.10)
	ServiceBrakeBeta   float64        `json:"service_brake_beta"`   // نسبت ترمز سرویس beta_svc (مثلاً 0.085)
	EmergencyBrakeBeta float64        `json:"emergency_brake_beta"` // نسبت ترمز اضطراری beta_eb (مثلاً 0.125)
}

// TotalLocoMassTon وزن کل لکوموتیوها (P بر حسب تن)
func (t TrainConsist) TotalLocoMassTon() float64 {
	return float64(t.NumLocomotives) * t.Locomotive.MassTon
}

// TotalWagonMassTon وزن کل واگن‌ها (Q بر حسب تن)
func (t TrainConsist) TotalWagonMassTon() float64 {
	return float64(t.NumWagons) * t.Wagon.MassTon
}

// TotalMassTon وزن کل قطار (m = P + Q بر حسب تن)
func (t TrainConsist) TotalMassTon() float64 {
	return t.TotalLocoMassTon() + t.TotalWagonMassTon()
}

// EffectiveMassKg جرم موثر چرخشی M_e = 1000 * m * (1 + gamma) بر حسب کیلوگرم
func (t TrainConsist) EffectiveMassKg() float64 {
	return 1000.0 * t.TotalMassTon() * (1.0 + t.RotatingMassGamma)
}

// TotalLengthM طول کل ترکیب قطار بر حسب متر (0 در حالت جرم نقطه‌ای)
func (t TrainConsist) TotalLengthM() float64 {
	return float64(t.NumLocomotives)*t.Locomotive.LengthM + float64(t.NumWagons)*t.Wagon.LengthM
}

// TotalAxles تعداد کل محورهای قطار (برای مدل حرارتی ترمز)
func (t TrainConsist) TotalAxles() int {
	axles := t.NumLocomotives*t.Locomotive.Axles + t.NumWagons*t.Wagon.Axles
	if axles <= 0 {
		return 4
	}
	return axles
}

// TrackSegment یک قطعه از پروفیل مسیر
type TrackSegment struct {
	StartM        float64 `json:"start_m"`                 // شروع قطعه (متر)
	EndM          float64 `json:"end_m"`                   // پایان قطعه (متر)
	GradePermille float64 `json:"grade_permille"`          // شیب i (در هزار: + فراز، - نشیب)
	CurveRadiusM  float64 `json:"curve_radius_m"`          // شعاع قوس R (متر؛ 0 یا منفی = مسیر مستقیم)
	SpeedLimitKmh float64 `json:"speed_limit_kmh"`         // سرعت مجاز خط (km/h)
	IsTunnel      bool    `json:"is_tunnel,omitempty"`     // آیا این قطعه داخل تونل است
	TunnelFactor  float64 `json:"tunnel_factor,omitempty"` // ضریب تشدید آیرودینامیک تونل روی q2 (پیش‌فرض 1.8)
}

// StationStop ایستگاه توقف در مسیر
type StationStop struct {
	Name       string  `json:"name"`
	PositionM  float64 `json:"position_m"`   // موقعیت ایستگاه (متر)
	DwellTimeS float64 `json:"dwell_time_s"` // مدت توقف ایستگاهی (ثانیه)
}

// TemporarySpeedRestriction محدودیت سرعت موقت روی خط (مثلاً به دلیل تعمیرات روسازی)
type TemporarySpeedRestriction struct {
	ID            string  `json:"id"`
	StartM        float64 `json:"start_m"`
	EndM          float64 `json:"end_m"`
	SpeedLimitKmh float64 `json:"speed_limit_kmh"`
	Reason        string  `json:"reason,omitempty"`
	Active        bool    `json:"active"`
}

// TrackRoute پروفیل کامل مسیر
type TrackRoute struct {
	ID       string                        `json:"id"`
	Name     string                        `json:"name"`
	Segments []TrackSegment                `json:"segments"`
	Stations []StationStop                 `json:"stations"`
	TSRs     []TemporarySpeedRestriction   `json:"tsrs,omitempty"`
}

// TotalLengthM طول کل مسیر (متر)
func (r TrackRoute) TotalLengthM() float64 {
	if len(r.Segments) == 0 {
		return 0
	}
	return r.Segments[len(r.Segments)-1].EndM
}

// DrivingRegime رژیم حرکت قطار در هر لحظه
type DrivingRegime string

const (
	RegimeAccelAdhesion  RegimeString = "accel_adhesion"  // شتاب‌گیری چسبندگی (نیروی ثابت)
	RegimeAccelPower     RegimeString = "accel_power"     // شتاب‌گیری توان ثابت (هذلولوی)
	RegimeCruise         RegimeString = "cruise"          // سرعت ثابت / کروز
	RegimeCoast          RegimeString = "coast"           // سیر آزاد (Coasting)
	RegimeServiceBrake   RegimeString = "service_brake"   // ترمز سرویس
	RegimeEmergencyBrake RegimeString = "emergency_brake" // ترمز اضطراری
	RegimeDwell          RegimeString = "dwell"           // توقف در ایستگاه
)

type RegimeString = DrivingRegime

// CoastZone بازه مسافتی سیر آزاد (توسط ATO یا سناریوی کاربر تعیین می‌شود)
type CoastZone struct {
	StartM float64 `json:"start_m"`
	EndM   float64 `json:"end_m"`
	Reason string  `json:"reason,omitempty"` // "approach" | "crest"
}

// LegSpeedCap سقف سرعت کروز بهینه برای یک لگ مشخص (کنترل بهینه پونترییاگین)
type LegSpeedCap struct {
	StartM      float64 `json:"start_m"`
	EndM        float64 `json:"end_m"`
	MaxSpeedKmh float64 `json:"max_speed_kmh"`
}

// SimulationConfig تنظیمات اجرای شبیه‌سازی
type SimulationConfig struct {
	TimeStepS         float64           `json:"time_step_s"`                   // گام زمانی RK4 (پیش‌فرض 0.5 ثانیه)
	SampleEverySteps  int               `json:"sample_every_steps"`            // ذخیره هر چند گام برای خروجی سبک‌تر
	CoastZones        []CoastZone       `json:"coast_zones"`                   // نواحی سیر آزاد (برای Eco-Driving)
	CruiseSpeedCapKmh float64           `json:"cruise_speed_cap_kmh,omitempty"` // سقف سرعت کروز سراسری (اختیاری)
	LegCruiseCaps     []LegSpeedCap     `json:"leg_cruise_caps,omitempty"`     // سقف سرعت کروز بهینه به تفکیک هر لگ
	UseEmergencyBrake bool              `json:"use_emergency_brake"`           // استفاده از ترمز اضطراری
	Environment       EnvironmentConfig `json:"environment,omitempty"`         // شرایط جوی، چسبندگی، باد و دمای محیط
}

// TelemetryPoint نقطه خروجی سری زمانی/مکانی شبیه‌سازی
type TelemetryPoint struct {
	TimeS             float64       `json:"time_s"`
	PositionM         float64       `json:"position_m"`
	SpeedKmh          float64       `json:"speed_kmh"`
	SpeedMS           float64       `json:"speed_ms"`
	SpeedLimitKmh     float64       `json:"speed_limit_kmh"`
	AccelMS2          float64       `json:"accel_ms2"`
	GradePermille     float64       `json:"grade_permille"`
	CurveRadiusM      float64       `json:"curve_radius_m"`
	InTunnel          bool          `json:"in_tunnel,omitempty"`
	TractiveEffortKgf float64       `json:"tractive_effort_kgf"`
	AdhesionLimitKgf  float64       `json:"adhesion_limit_kgf,omitempty"`
	WheelSlipActive   bool          `json:"wheel_slip_active,omitempty"`
	ResistanceKgf     float64       `json:"resistance_kgf"`
	BrakingForceKgf   float64       `json:"braking_force_kgf"`
	DynamicBrakeKgf   float64       `json:"dynamic_brake_kgf,omitempty"`
	PneumaticBrakeKgf float64       `json:"pneumatic_brake_kgf,omitempty"`
	BrakeTempC        float64       `json:"brake_temp_c,omitempty"`
	CumBrakeHeatMJ    float64       `json:"cum_brake_heat_mj,omitempty"`
	Regime            DrivingRegime `json:"regime"`
	PowerWheelKW      float64       `json:"power_wheel_kw"`
	FuelRateLPH       float64       `json:"fuel_rate_lph"`   // نرخ لحظه‌ای مصرف سوخت (L/h)
	CumFuelLiters     float64       `json:"cum_fuel_liters"` // سوخت تجمعی (L)
	CumEnergyKWh      float64       `json:"cum_energy_kwh"`  // انرژی الکتریکی خالص تجمعی (kWh)
	CumRegenKWh       float64       `json:"cum_regen_kwh"`   // انرژی بازیابی‌شده ترمز احیایی (kWh)
}

// SimulationSummary شاخص‌های کلان عملکرد، سوخت، انرژی و ایمنی سفر
type SimulationSummary struct {
	TotalTimeS           float64 `json:"total_time_s"`
	TotalDistanceM       float64 `json:"total_distance_m"`
	MaxSpeedReachedKmh   float64 `json:"max_speed_reached_kmh"`
	AvgSpeedKmh          float64 `json:"avg_speed_kmh"`
	TotalFuelLiters      float64 `json:"total_fuel_liters"`
	FuelPer1000GTKM      float64 `json:"fuel_per_1000_gtkm"` // شاخص صنعتی L / 1000 GTKM
	NetEnergyKWh         float64 `json:"net_energy_kwh"`
	ConsumedEnergyKWh    float64 `json:"consumed_energy_kwh"`
	RegenRecoveredKWh    float64 `json:"regen_recovered_kwh"`
	CO2EmissionsKg       float64 `json:"co2_emissions_kg"`
	CoastingDistancePct  float64 `json:"coasting_distance_pct"`
	TrainLengthM         float64 `json:"train_length_m,omitempty"`
	TotalBrakeHeatMJ     float64 `json:"total_brake_heat_mj,omitempty"`
	DynamicBrakeEnergyMJ float64 `json:"dynamic_brake_energy_mj,omitempty"`
	DynamicBrakeSharePct float64 `json:"dynamic_brake_share_pct,omitempty"`
	MaxBrakeTempC        float64 `json:"max_brake_temp_c,omitempty"`
	BrakeThermalWarning  bool    `json:"brake_thermal_warning,omitempty"`
	WheelSlipEvents      int     `json:"wheel_slip_events,omitempty"`
	WheelSlipDistanceM   float64 `json:"wheel_slip_distance_m,omitempty"`
	Stalled              bool    `json:"stalled,omitempty"`
	StallPositionM       float64 `json:"stall_position_m,omitempty"`
	StallReason          string  `json:"stall_reason,omitempty"`
}

// SimulationResult نتیجه کامل شبیه‌سازی TPC
type SimulationResult struct {
	Points  []TelemetryPoint  `json:"points"`
	Summary SimulationSummary `json:"summary"`
}

// BalancingSpeedResult نتیجه محاسبه سرعت تعادل و ضرایب معادله درجه ۳
type BalancingSpeedResult struct {
	BalancingSpeedKmh  float64 `json:"balancing_speed_kmh"`
	TransitionSpeedKmh float64 `json:"transition_speed_kmh"` // V_con
	KT                 float64 `json:"kt"`
	Q0                 float64 `json:"q0_kgf"`
	Q1Kmh              float64 `json:"q1_kmh"`
	Q2Kmh              float64 `json:"q2_kmh"`
	CanClimb           bool    `json:"can_climb"`
	RegimeAtBalance    string  `json:"regime_at_balance"` // "constant_power" یا "adhesion_limited"
}

// RulingGradeResult نتیجه تحلیل فراز حاکم و حداکثر وزن قابل راه‌اندازی
type RulingGradeResult struct {
	RulingGradePermille   float64 `json:"ruling_grade_permille"`
	CurveRadiusM          float64 `json:"curve_radius_m"`
	EffectiveGradeResist  float64 `json:"effective_grade_resist_kgf_ton"` // W_i,max
	StartingResistWs      float64 `json:"starting_resist_ws_kgf_ton"`     // W_s (8..10)
	LocoSpecificResistWL  float64 `json:"loco_specific_resist_wl"`        // W_L
	WagonSpecificResistW0 float64 `json:"wagon_specific_resist_w0"`       // W_0
	AdhesionForceKgf      float64 `json:"adhesion_force_kgf"`             // Psi_K * sum(pi_i)
	MaxStartableMassTon   float64 `json:"max_startable_mass_ton"`         // Q_max راه‌اندازی از توقف
	MaxContinuousMassTon  float64 `json:"max_continuous_mass_ton"`        // Q_max کشش مداوم F_K
	CurrentWagonMassTon   float64 `json:"current_wagon_mass_ton"`         // Q فعلی قطار
	PassesStartTest       bool    `json:"passes_start_test"`
	PassesContinuousTest  bool    `json:"passes_continuous_test"`
}

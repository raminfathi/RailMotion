export type PropulsionType = 'diesel_electric' | 'electric';
export type VehicleCategory = 'locomotive' | 'freight_wagon' | 'passenger_wagon' | 'emu';

export type DrivingRegime =
  | 'accel_adhesion'
  | 'accel_power'
  | 'cruise'
  | 'coast'
  | 'service_brake'
  | 'emergency_brake'
  | 'dwell';

export interface DavisCoeffs {
  a: number;
  b: number;
  c: number;
  d: number;
  area_m2: number;
}

export interface DieselFuelProfile {
  bsfc_optimal_g_per_kwh: number;
  bsfc_idle_low_g_per_kwh: number;
  idle_fuel_lph: number;
  aux_power_kw: number;
  fuel_density_kg_per_l: number;
  co2_kg_per_liter: number;
}

export interface ElectricEnergyProfile {
  catenary_efficiency: number;
  regen_efficiency: number;
  max_regen_power_kw: number;
  aux_power_kw: number;
  co2_kg_per_kwh: number;
}

export interface LocomotiveSpec {
  id: string;
  name: string;
  propulsion: PropulsionType;
  mass_ton: number;
  axles: number;
  powered_axles: number;
  engine_power_hp: number;
  transmission_eff: number;
  max_starting_te_kgf: number;
  continuous_te_kgf: number;
  max_speed_kmh: number;
  adhesion_coeff_start: number;
  davis: DavisCoeffs;
  diesel_profile?: DieselFuelProfile;
  electric_profile?: ElectricEnergyProfile;
}

export interface WagonSpec {
  id: string;
  name: string;
  category: VehicleCategory;
  mass_ton: number;
  axles: number;
  davis: DavisCoeffs;
}

export interface TrainConsist {
  name: string;
  locomotive: LocomotiveSpec;
  num_locomotives: number;
  wagon: WagonSpec;
  num_wagons: number;
  rotating_mass_gamma: number;
  service_brake_beta: number;
  emergency_brake_beta: number;
}

export interface TrackSegment {
  start_m: number;
  end_m: number;
  grade_permille: number;
  curve_radius_m: number;
  speed_limit_kmh: number;
}

export interface StationStop {
  name: string;
  position_m: number;
  dwell_time_s: number;
}

export interface TrackRoute {
  id: string;
  name: string;
  segments: TrackSegment[];
  stations: StationStop[];
}

export interface CoastZone {
  start_m: number;
  end_m: number;
}

export interface TelemetryPoint {
  time_s: number;
  position_m: number;
  speed_kmh: number;
  speed_ms: number;
  speed_limit_kmh: number;
  accel_ms2: number;
  grade_permille: number;
  curve_radius_m: number;
  tractive_effort_kgf: number;
  resistance_kgf: number;
  braking_force_kgf: number;
  regime: DrivingRegime;
  power_wheel_kw: number;
  fuel_rate_lph: number;
  cum_fuel_liters: number;
  cum_energy_kwh: number;
  cum_regen_kwh: number;
}

export interface SimulationSummary {
  total_time_s: number;
  total_distance_m: number;
  max_speed_reached_kmh: number;
  avg_speed_kmh: number;
  total_fuel_liters: number;
  fuel_per_1000_gtkm: number;
  net_energy_kwh: number;
  consumed_energy_kwh: number;
  regen_recovered_kwh: number;
  co2_emissions_kg: number;
  coasting_distance_pct: number;
}

export interface SimulationResult {
  points: TelemetryPoint[];
  summary: SimulationSummary;
}

export interface ATPCurvePoint {
  position_m: number;
  mrsp_kmh: number;
  permitted_kmh: number;
  warning_kmh: number;
  sbi_kmh: number;
  ebi_kmh: number;
}

export interface EcoOptimizationResult {
  flat_out: SimulationResult;
  eco: SimulationResult;
  optimal_coast_zones: CoastZone[];
  fuel_saved_liters: number;
  fuel_saved_pct: number;
  energy_saved_kwh: number;
  energy_saved_pct: number;
  co2_saved_kg: number;
  time_added_s: number;
  time_added_pct: number;
  annual_fuel_saved_l: number;
  annual_co2_saved_kg: number;
}

export interface EcoOptimizeResponse {
  optimization: EcoOptimizationResult;
  atp_curves: ATPCurvePoint[];
}

export interface BalancingSpeedResult {
  balancing_speed_kmh: number;
  transition_speed_kmh: number;
  kt: number;
  q0_kgf: number;
  q1_kmh: number;
  q2_kmh: number;
  can_climb: boolean;
  regime_at_balance: string;
}

export interface RulingGradeResult {
  ruling_grade_permille: number;
  curve_radius_m: number;
  effective_grade_resist_kgf_ton: number;
  starting_resist_ws_kgf_ton: number;
  loco_specific_resist_wl: number;
  wagon_specific_resist_w0: number;
  adhesion_force_kgf: number;
  max_startable_mass_ton: number;
  max_continuous_mass_ton: number;
  current_wagon_mass_ton: number;
  passes_start_test: boolean;
  passes_continuous_test: boolean;
}

export interface ForceSpeedPoint {
  speed_kmh: number;
  tractive_effort_kgf: number;
  resistance_kgf: number;
  level_resist_kgf: number;
}

export interface AnalyzeResponse {
  balancing_speed: BalancingSpeedResult;
  ruling_grade: RulingGradeResult;
  force_speed_curves: ForceSpeedPoint[];
}

export interface PresetCatalog {
  trains: TrainConsist[];
  routes: TrackRoute[];
}

export type ATPStatus = 'normal' | 'overspeed' | 'warning' | 'sbi_active' | 'ebi_active';
export type CabMode = 'manual' | 'ato';

export interface CabTelemetryFrame {
  telemetry: TelemetryPoint;
  atp_status: ATPStatus;
  atp_intervention: boolean;
  permitted_speed_kmh: number;
  warning_speed_kmh: number;
  sbi_speed_kmh: number;
  ebi_speed_kmh: number;
  mode: CabMode;
  active_throttle: number;
  active_brake: number;
  next_station_name: string;
  dist_to_next_station_m: number;
  finished: boolean;
}
import {
  AnalyzeResponse,
  BenchmarkResponse,
  CoastZone,
  EcoOptimizeResponse,
  EnvironmentConfig,
  HeadwayAnalysisResult,
  HeadwayConfig,
  LegSpeedCap,
  PresetCatalog,
  ScenarioRecord,
  SimulationSummary,
  TrackRoute,
  TrainConsist,
} from '../types/railmotion';

const API_BASE = import.meta.env.VITE_API_BASE || '';

async function parseError(res: Response, fallback: string): Promise<Error> {
  try {
    const body = await res.json();
    if (body?.error) return new Error(body.error);
  } catch {
    // ignore JSON parse failure
  }
  return new Error(`${fallback} (HTTP ${res.status})`);
}

export async function fetchPresets(): Promise<PresetCatalog> {
  const res = await fetch(`${API_BASE}/api/presets`);
  if (!res.ok) throw await parseError(res, 'Failed to load presets');
  return res.json();
}

export async function runEcoOptimize(
  train: TrainConsist,
  route: TrackRoute,
  maxTimeIncreasePct: number,
  environment: EnvironmentConfig
): Promise<EcoOptimizeResponse> {
  const res = await fetch(`${API_BASE}/api/eco-optimize`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      train,
      route,
      optimizer: {
        max_time_increase_pct: maxTimeIncreasePct,
        time_step_s: 0.5,
        trips_per_year: 730,
        environment,
      },
    }),
  });
  if (!res.ok) throw await parseError(res, 'Eco optimization failed');
  return res.json();
}

export async function runAnalyze(
  train: TrainConsist,
  gradePermille: number,
  curveRadiusM: number,
  isTunnel: boolean,
  rulingGradePermille: number,
  rulingCurveRadiusM: number,
  environment: EnvironmentConfig
): Promise<AnalyzeResponse> {
  const res = await fetch(`${API_BASE}/api/analyze`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      train,
      grade_permille: gradePermille,
      curve_radius_m: curveRadiusM,
      is_tunnel: isTunnel,
      ruling_grade_permille: rulingGradePermille,
      ruling_curve_radius_m: rulingCurveRadiusM,
      starting_resist_ws: 9.0,
      environment,
    }),
  });
  if (!res.ok) throw await parseError(res, 'Train performance analysis failed');
  return res.json();
}

export async function runHeadwayAnalysis(
  train: TrainConsist,
  route: TrackRoute,
  config: HeadwayConfig
): Promise<HeadwayAnalysisResult> {
  const res = await fetch(`${API_BASE}/api/headway`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      train,
      route,
      config,
    }),
  });
  if (!res.ok) throw await parseError(res, 'Headway & capacity analysis failed');
  return res.json();
}

export async function runBenchmark(
  trainA: TrainConsist,
  trainB: TrainConsist,
  route: TrackRoute,
  maxTimeIncreasePct: number,
  rulingGradePermille: number,
  rulingCurveRadiusM: number,
  environment: EnvironmentConfig
): Promise<BenchmarkResponse> {
  const res = await fetch(`${API_BASE}/api/benchmark`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      train_a: trainA,
      train_b: trainB,
      route,
      max_time_increase_pct: maxTimeIncreasePct,
      ruling_grade_permille: rulingGradePermille,
      ruling_curve_radius_m: rulingCurveRadiusM,
      environment,
    }),
  });
  if (!res.ok) throw await parseError(res, 'Side-by-side consist benchmark failed');
  return res.json();
}

export async function downloadCSVReport(
  train: TrainConsist,
  route: TrackRoute,
  coastZones: CoastZone[],
  environment: EnvironmentConfig,
  cruiseCaps: LegSpeedCap[] = []
): Promise<void> {
  const res = await fetch(`${API_BASE}/api/export/csv`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      train,
      route,
      config: {
        time_step_s: 0.5,
        sample_every_steps: 2,
        coast_zones: coastZones,
        leg_cruise_caps: cruiseCaps,
        environment,
      },
    }),
  });
  if (!res.ok) throw await parseError(res, 'CSV export failed');
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = 'railmotion_tpc_report.csv';
  a.click();
  URL.revokeObjectURL(url);
}

export async function fetchScenarios(): Promise<ScenarioRecord[]> {
  const res = await fetch(`${API_BASE}/api/scenarios`);
  if (!res.ok) throw await parseError(res, 'Failed to fetch saved scenarios');
  return res.json();
}

export async function saveScenario(payload: {
  name: string;
  train: TrainConsist;
  route: TrackRoute;
  environment: EnvironmentConfig;
  time_slack_pct: number;
  summary: SimulationSummary;
}): Promise<ScenarioRecord> {
  const res = await fetch(`${API_BASE}/api/scenarios`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw await parseError(res, 'Failed to save scenario');
  return res.json();
}

export async function deleteScenario(id: string): Promise<void> {
  const res = await fetch(`${API_BASE}/api/scenarios/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
  if (!res.ok) throw await parseError(res, 'Failed to delete scenario');
}

export function getCabWebSocketURL(): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}/ws/cab`;
}

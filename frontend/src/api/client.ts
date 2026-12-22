import {
  AnalyzeResponse,
  EcoOptimizeResponse,
  PresetCatalog,
  TrackRoute,
  TrainConsist,
} from '../types/railmotion';

const API_BASE = import.meta.env.VITE_API_BASE || '';

export async function fetchPresets(): Promise<PresetCatalog> {
  const res = await fetch(`${API_BASE}/api/presets`);
  if (!res.ok) throw new Error('Failed to load presets');
  return res.json();
}

export async function runEcoOptimize(
  train: TrainConsist,
  route: TrackRoute,
  maxTimeIncreasePct: number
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
      },
    }),
  });
  if (!res.ok) throw new Error('Eco optimization failed');
  return res.json();
}

export async function runAnalyze(
  train: TrainConsist,
  gradePermille: number,
  curveRadiusM: number,
  rulingGradePermille: number,
  rulingCurveRadiusM: number
): Promise<AnalyzeResponse> {
  const res = await fetch(`${API_BASE}/api/analyze`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      train,
      grade_permille: gradePermille,
      curve_radius_m: curveRadiusM,
      ruling_grade_permille: rulingGradePermille,
      ruling_curve_radius_m: rulingCurveRadiusM,
      starting_resist_ws: 9.0,
    }),
  });
  if (!res.ok) throw new Error('Train performance analysis failed');
  return res.json();
}

export async function downloadCSVReport(
  train: TrainConsist,
  route: TrackRoute,
  coastZones: { start_m: number; end_m: number }[]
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
      },
    }),
  });
  if (!res.ok) throw new Error('CSV export failed');
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = 'railmotion_tpc_report.csv';
  a.click();
  URL.revokeObjectURL(url);
}

export function getCabWebSocketURL(): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}/ws/cab`;
}
import React, { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  Bookmark,
  CloudRain,
  Download,
  Flame,
  Gauge,
  Pause,
  Pencil,
  Play,
  RotateCcw,
  ShieldAlert,
  Thermometer,
  TrainFront,
  Wind,
  Zap,
} from 'lucide-react';
import {
  deleteScenario,
  downloadCSVReport,
  fetchPresets,
  fetchScenarios,
  runAnalyze,
  runEcoOptimize,
  saveScenario,
} from './api/client';
import { ConsistBenchmarkPanel } from './components/ConsistBenchmarkPanel';
import { ElevationProfile } from './components/ElevationProfile';
import { FuelEnergyChart } from './components/FuelEnergyChart';
import { HeadwayCapacityPanel } from './components/HeadwayCapacityPanel';
import { LiveCabPanel } from './components/LiveCabPanel';
import { ParetoFrontierChart } from './components/ParetoFrontierChart';
import { RouteBuilderPanel } from './components/RouteBuilderPanel';
import { SavedScenariosPanel } from './components/SavedScenariosPanel';
import { SpeedDistanceChart } from './components/SpeedDistanceChart';
import { TractionResistanceChart } from './components/TractionResistanceChart';
import { TSRControlBar } from './components/TSRControlBar';
import {
  AnalyzeResponse,
  EcoOptimizeResponse,
  EnvironmentConfig,
  PresetCatalog,
  RailCondition,
  ScenarioRecord,
  TelemetryPoint,
  TrackRoute,
  TrainConsist,
} from './types/railmotion';

const DEFAULT_ENV: EnvironmentConfig = {
  rail_condition: 'dry',
  use_curtius_kniffler: true,
  headwind_kmh: 0,
  ambient_temp_c: 20,
};

const RAIL_OPTIONS: { value: RailCondition; label: string; badge: string }[] = [
  { value: 'dry', label: 'Dry', badge: 'μ×1.00' },
  { value: 'wet', label: 'Wet', badge: 'μ×0.72' },
  { value: 'low_adhesion', label: 'Snow/Leaves', badge: 'μ×0.45' },
];

export default function App() {
  const [catalog, setCatalog] = useState<PresetCatalog | null>(null);
  const [train, setTrain] = useState<TrainConsist | null>(null);
  const [route, setRoute] = useState<TrackRoute | null>(null);
  const [environment, setEnvironment] = useState<EnvironmentConfig>(DEFAULT_ENV);
  const [timeSlackPct, setTimeSlackPct] = useState(6);
  const [rulingGrade, setRulingGrade] = useState(28);
  const [showATP, setShowATP] = useState(true);
  const [showFlatOut, setShowFlatOut] = useState(true);
  const [showRouteBuilder, setShowRouteBuilder] = useState(false);
  const [showScenarios, setShowScenarios] = useState(false);
  const [scenarios, setScenarios] = useState<ScenarioRecord[]>([]);
  const [savingScenario, setSavingScenario] = useState(false);
  const [hoveredTelemetry, setHoveredTelemetry] = useState<TelemetryPoint | null>(null);
  const [activeTab, setActiveTab] = useState<'tpc' | 'headway' | 'benchmark' | 'cab'>('tpc');

  const [ecoData, setEcoData] = useState<EcoOptimizeResponse | null>(null);
  const [analysis, setAnalysis] = useState<AnalyzeResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  // Train animation playback state
  const [playing, setPlaying] = useState(false);
  const [animIdx, setAnimIdx] = useState(0);
  const [playbackSpeed, setPlaybackSpeed] = useState(6);

  useEffect(() => {
    fetchPresets()
      .then((cat) => {
        setCatalog(cat);
        setTrain(cat.trains[0]);
        setRoute(cat.routes[0]);
        setErrorMsg(null);
      })
      .catch((err) => {
        setErrorMsg(err instanceof Error ? err.message : 'Failed to connect to RailMotion backend');
      });
    fetchScenarios()
      .then((items) => setScenarios(items))
      .catch(() => {
        // Non-blocking if scenarios endpoint not ready yet
      });
  }, []);

  // Determine critical uphill segment for static balancing speed analysis
  const dominantSegment = useMemo(() => {
    if (!route || route.segments.length === 0) {
      return { grade_permille: 0, curve_radius_m: 0, is_tunnel: false };
    }
    return route.segments.reduce((best, cur) =>
      cur.grade_permille > best.grade_permille ? cur : best
    , route.segments[0]);
  }, [route]);

  // Debounced Eco-Optimization + TPC simulation (does NOT re-run on rulingGrade slider changes)
  useEffect(() => {
    if (!train || !route) return;
    let cancelled = false;
    setLoading(true);
    setPlaying(false);
    setAnimIdx(0);

    const timer = setTimeout(() => {
      runEcoOptimize(train, route, timeSlackPct, environment)
        .then((ecoRes) => {
          if (cancelled) return;
          setEcoData(ecoRes);
          setErrorMsg(null);
        })
        .catch((err) => {
          if (cancelled) return;
          setErrorMsg(err instanceof Error ? err.message : 'Simulation failed');
        })
        .finally(() => {
          if (!cancelled) setLoading(false);
        });
    }, 120);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [train, route, timeSlackPct, environment]);

  // Independent debounced Static Analysis (Balancing Speed + Ruling Grade Q_max)
  useEffect(() => {
    if (!train || !route) return;
    let cancelled = false;

    const timer = setTimeout(() => {
      runAnalyze(
        train,
        dominantSegment.grade_permille,
        dominantSegment.curve_radius_m,
        Boolean(dominantSegment.is_tunnel),
        rulingGrade,
        dominantSegment.curve_radius_m > 0 ? dominantSegment.curve_radius_m : 300,
        environment
      )
        .then((anaRes) => {
          if (cancelled) return;
          setAnalysis(anaRes);
        })
        .catch((err) => {
          if (cancelled) return;
          setErrorMsg(err instanceof Error ? err.message : 'Analysis failed');
        });
    }, 100);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [train, route, dominantSegment, rulingGrade, environment]);

  const ecoPoints = ecoData?.optimization.eco.points || [];

  useEffect(() => {
    if (!playing || ecoPoints.length === 0) return;
    const id = setInterval(() => {
      setAnimIdx((prev) => {
        const next = prev + playbackSpeed;
        if (next >= ecoPoints.length - 1) {
          setPlaying(false);
          return ecoPoints.length - 1;
        }
        return next;
      });
    }, 50);
    return () => clearInterval(id);
  }, [playing, playbackSpeed, ecoPoints.length]);

  if (!catalog || !train || !route) {
    return (
      <div className="flex h-screen flex-col items-center justify-center gap-3 bg-[#070b14] text-cyan-400">
        <div>Loading RailMotion TPC/ATP/ATO Engine...</div>
        {errorMsg && (
          <div className="rounded-lg border border-red-700 bg-red-950/60 px-4 py-2 text-xs text-red-200">
            {errorMsg}
          </div>
        )}
      </div>
    );
  }

  const currentPt = ecoPoints[animIdx] || ecoPoints[0];
  const opt = ecoData?.optimization;
  const ecoSum = opt?.eco.summary;
  const isDiesel = train.locomotive.propulsion === 'diesel_electric';
  const totalLen = route.segments[route.segments.length - 1]?.end_m || 1;
  const trainLengthM =
    train.num_locomotives * (train.locomotive.length_m ?? 0) +
    train.num_wagons * (train.wagon.length_m ?? 0);

  return (
    <div className="min-h-screen bg-[#070b14] text-slate-100">
      {/* Top ETCS Header */}
      <header className="border-b border-slate-800 bg-[#0b1120] px-6 py-3">
        <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-cyan-500/15 text-cyan-400">
              <TrainFront className="h-5 w-5" />
            </div>
            <div>
              <h1 className="text-base font-bold tracking-wide text-white">
                RAILMOTION <span className="text-cyan-400">TPC / ETCS / ATO</span>
              </h1>
              <p className="text-[11px] text-slate-400">
                Distributed RK4 Dynamics • Curtius-Kniffler Adhesion • Brake Thermal Load • ETCS/ATP &amp; ATO
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <button
              onClick={() => setActiveTab('tpc')}
              className={`rounded-lg px-3.5 py-1.5 text-xs font-semibold ${
                activeTab === 'tpc' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'
              }`}
            >
              TPC &amp; Eco-Analysis
            </button>
            <button
              onClick={() => setActiveTab('headway')}
              className={`rounded-lg px-3.5 py-1.5 text-xs font-semibold ${
                activeTab === 'headway' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'
              }`}
            >
              Signalling &amp; Capacity (UIC 406)
            </button>
            <button
              onClick={() => setActiveTab('benchmark')}
              className={`rounded-lg px-3.5 py-1.5 text-xs font-semibold ${
                activeTab === 'benchmark' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'
              }`}
            >
              Benchmark (A vs B)
            </button>
            <button
              onClick={() => setActiveTab('cab')}
              className={`rounded-lg px-3.5 py-1.5 text-xs font-semibold ${
                activeTab === 'cab' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'
              }`}
            >
              Live Cab Simulator
            </button>
            <button
              onClick={() => setShowScenarios((v) => !v)}
              className={`flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs ${
                showScenarios
                  ? 'border-emerald-500 bg-emerald-950/60 text-emerald-300'
                  : 'border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800'
              }`}
            >
              <Bookmark className="h-3.5 w-3.5 text-emerald-400" /> Scenarios ({scenarios.length})
            </button>
            {opt && (
              <button
                onClick={() =>
                  downloadCSVReport(
                    train,
                    route,
                    opt.optimal_coast_zones,
                    environment,
                    opt.optimal_cruise_caps || []
                  ).catch((err) => setErrorMsg(err instanceof Error ? err.message : 'CSV export failed'))
                }
                className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800"
              >
                <Download className="h-3.5 w-3.5 text-cyan-400" /> Export CSV
              </button>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-[1440px] space-y-4 p-4 lg:p-6">
        {/* Error Banner */}
        {errorMsg && (
          <div className="flex items-center justify-between rounded-xl border border-red-800 bg-red-950/50 px-4 py-2.5 text-xs text-red-200">
            <span className="flex items-center gap-2">
              <AlertTriangle className="h-4 w-4 text-red-400" />
              {errorMsg}
            </span>
            <button onClick={() => setErrorMsg(null)} className="text-red-300 hover:text-white">
              Dismiss
            </button>
          </div>
        )}

        {/* Primary Configuration Bar */}
        <section className="space-y-3 rounded-xl border border-slate-800 bg-[#0e1525] p-4">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-5">
            <div>
              <label className="mb-1 block text-[11px] font-semibold text-slate-400">ROLLING STOCK PRESET</label>
              <select
                value={train.name}
                onChange={(e) => {
                  const found = catalog.trains.find((t) => t.name === e.target.value);
                  if (found) setTrain(JSON.parse(JSON.stringify(found)));
                }}
                className="w-full rounded-lg border border-slate-700 bg-[#070b14] px-2.5 py-2 text-xs text-slate-100"
              >
                {catalog.trains.map((t) => (
                  <option key={t.name} value={t.name}>{t.name}</option>
                ))}
              </select>
            </div>

            <div>
              <div className="mb-1 flex items-center justify-between">
                <label className="text-[11px] font-semibold text-slate-400">TRACK CORRIDOR</label>
                <button
                  onClick={() => setShowRouteBuilder((v) => !v)}
                  className="flex items-center gap-1 text-[10px] font-semibold text-cyan-400 hover:text-cyan-300"
                >
                  <Pencil className="h-3 w-3" /> {showRouteBuilder ? 'Hide Editor' : 'Edit / Build'}
                </button>
              </div>
              <select
                value={catalog.routes.some((r) => r.id === route.id) ? route.id : '__custom__'}
                onChange={(e) => {
                  const found = catalog.routes.find((r) => r.id === e.target.value);
                  if (found) setRoute(JSON.parse(JSON.stringify(found)));
                }}
                className="w-full rounded-lg border border-slate-700 bg-[#070b14] px-2.5 py-2 text-xs text-slate-100"
              >
                {catalog.routes.map((r) => (
                  <option key={r.id} value={r.id}>{r.name}</option>
                ))}
                {!catalog.routes.some((r) => r.id === route.id) && (
                  <option value="__custom__">★ {route.name}</option>
                )}
              </select>
            </div>

            <div>
              <label className="mb-1 block text-[11px] font-semibold text-slate-400">
                CONSIST: {train.num_locomotives} Loco + {train.num_wagons} Wagons
              </label>
              <div className="flex items-center gap-1.5">
                <input
                  type="number"
                  min={1}
                  max={4}
                  value={train.num_locomotives}
                  onChange={(e) => setTrain({ ...train, num_locomotives: Math.max(1, Number(e.target.value)) })}
                  className="w-14 rounded border border-slate-700 bg-[#070b14] px-2 py-1.5 text-xs"
                />
                <span className="text-xs text-slate-500">×</span>
                <input
                  type="number"
                  min={0}
                  max={80}
                  value={train.num_wagons}
                  onChange={(e) => setTrain({ ...train, num_wagons: Math.max(0, Number(e.target.value)) })}
                  className="w-16 rounded border border-slate-700 bg-[#070b14] px-2 py-1.5 text-xs"
                />
                <span className="text-[11px] text-cyan-400">
                  {(train.num_locomotives * train.locomotive.mass_ton + train.num_wagons * train.wagon.mass_ton).toFixed(0)}t
                </span>
                <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">
                  {trainLengthM.toFixed(0)}m
                </span>
              </div>
            </div>

            <div>
              <label className="mb-1 block text-[11px] font-semibold text-slate-400">
                ATO TIME SLACK: <span className="text-emerald-400">+{timeSlackPct}%</span>
              </label>
              <input
                type="range"
                min={1}
                max={15}
                value={timeSlackPct}
                onChange={(e) => setTimeSlackPct(Number(e.target.value))}
                className="mt-2 w-full accent-emerald-400"
              />
            </div>

            <div>
              <label className="mb-1 block text-[11px] font-semibold text-slate-400">
                RULING GRADE TEST: <span className="text-amber-400">{rulingGrade}‰</span>
              </label>
              <input
                type="range"
                min={5}
                max={35}
                value={rulingGrade}
                onChange={(e) => setRulingGrade(Number(e.target.value))}
                className="mt-2 w-full accent-amber-400"
              />
            </div>
          </div>

          {/* Environment & Adhesion Controls */}
          <div className="flex flex-wrap items-center justify-between gap-4 border-t border-slate-800/80 pt-3 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <span className="flex items-center gap-1 text-[11px] font-semibold text-slate-400">
                <CloudRain className="h-3.5 w-3.5 text-sky-400" /> RAIL ADHESION:
              </span>
              <div className="flex overflow-hidden rounded-lg border border-slate-700 bg-[#070b14]">
                {RAIL_OPTIONS.map((optItem) => (
                  <button
                    key={optItem.value}
                    onClick={() => setEnvironment({ ...environment, rail_condition: optItem.value })}
                    className={`px-2.5 py-1 text-[11px] font-medium transition ${
                      environment.rail_condition === optItem.value
                        ? 'bg-sky-500 text-slate-950'
                        : 'text-slate-300 hover:bg-slate-800'
                    }`}
                  >
                    {optItem.label} <span className="opacity-75">({optItem.badge})</span>
                  </button>
                ))}
              </div>

              <label className="ml-2 flex items-center gap-1.5 text-[11px] text-slate-300">
                <input
                  type="checkbox"
                  checked={environment.use_curtius_kniffler}
                  onChange={(e) =>
                    setEnvironment({ ...environment, use_curtius_kniffler: e.target.checked })
                  }
                />
                Curtius-Kniffler μ(v)
              </label>
            </div>

            <div className="flex flex-wrap items-center gap-3">
              <span className="flex items-center gap-1 text-[11px] font-semibold text-slate-400">
                <Wind className="h-3.5 w-3.5 text-cyan-400" />
                HEADWIND:{' '}
                <span className="text-cyan-300">
                  {environment.headwind_kmh > 0 ? `+${environment.headwind_kmh}` : environment.headwind_kmh} km/h
                </span>
              </span>
              <input
                type="range"
                min={-40}
                max={80}
                step={5}
                value={environment.headwind_kmh}
                onChange={(e) => setEnvironment({ ...environment, headwind_kmh: Number(e.target.value) })}
                className="w-32 accent-cyan-400"
              />
            </div>
          </div>

          {/* Interactive Temporary Speed Restriction (TSR) Manager */}
          <TSRControlBar
            tsrs={route.tsrs || []}
            totalLengthM={totalLen}
            onChange={(nextTSRs) => setRoute({ ...route, tsrs: nextTSRs })}
          />
        </section>

        {/* Interactive Custom Route & Station Builder Drawer */}
        {showRouteBuilder && (
          <RouteBuilderPanel
            route={route}
            presetRoutes={catalog.routes}
            onApply={(updated) => setRoute(updated)}
            onClose={() => setShowRouteBuilder(false)}
          />
        )}

        {/* Persistent SQLite Saved Scenarios Drawer */}
        {showScenarios && ecoSum && (
          <SavedScenariosPanel
            scenarios={scenarios}
            defaultName={`${train.locomotive.name.split(' ')[0]} @ ${route.name.split('(')[0].trim()} (${environment.rail_condition})`}
            saving={savingScenario}
            onSave={(name) => {
              setSavingScenario(true);
              saveScenario({
                name,
                train,
                route,
                environment,
                time_slack_pct: timeSlackPct,
                summary: ecoSum,
              })
                .then((saved) => setScenarios((prev) => [saved, ...prev]))
                .catch((err) => setErrorMsg(err instanceof Error ? err.message : 'Failed to save scenario'))
                .finally(() => setSavingScenario(false));
            }}
            onLoad={(rec) => {
              setTrain(JSON.parse(JSON.stringify(rec.train)));
              setRoute(JSON.parse(JSON.stringify(rec.route)));
              setEnvironment({ ...DEFAULT_ENV, ...rec.environment });
              setTimeSlackPct(rec.time_slack_pct || 6);
              setShowScenarios(false);
            }}
            onDelete={(id) => {
              deleteScenario(id)
                .then(() => setScenarios((prev) => prev.filter((s) => s.id !== id)))
                .catch((err) => setErrorMsg(err instanceof Error ? err.message : 'Failed to delete scenario'));
            }}
            onClose={() => setShowScenarios(false)}
          />
        )}

        {/* Train Stall Warning Banner */}
        {ecoSum?.stalled && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-700 bg-rose-950/50 px-4 py-3 text-xs text-rose-100">
            <div className="flex items-center gap-2">
              <AlertTriangle className="h-4 w-4 shrink-0 text-rose-400" />
              <div>
                <span className="font-bold text-rose-300">TRAIN STALLED ON GRADE: </span>
                <span>{ecoSum.stall_reason}</span>
              </div>
            </div>
            <span className="text-[11px] text-rose-300">
              Reduce wagon count, add a helper locomotive, or improve rail adhesion.
            </span>
          </div>
        )}

        {activeTab === 'cab' ? (
          <LiveCabPanel
            train={train}
            route={route}
            coastZones={opt?.optimal_coast_zones || []}
            cruiseCaps={opt?.optimal_cruise_caps || []}
            environment={environment}
          />
        ) : activeTab === 'headway' ? (
          <HeadwayCapacityPanel
            train={train}
            route={route}
            environment={environment}
          />
        ) : activeTab === 'benchmark' ? (
          <ConsistBenchmarkPanel
            presetTrains={catalog.trains}
            route={route}
            timeSlackPct={timeSlackPct}
            rulingGrade={rulingGrade}
            environment={environment}
          />
        ) : (
          <>
            {/* KPI Summary Cards */}
            {opt && ecoSum && analysis && (
              <section className="grid grid-cols-2 gap-3 md:grid-cols-4 lg:grid-cols-7">
                <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5">
                  <div className="flex items-center justify-between text-[11px] text-slate-400">
                    <span>TRIP TIME (ECO)</span>
                    <Gauge className="h-3.5 w-3.5 text-cyan-400" />
                  </div>
                  <div className="mt-1 text-lg font-bold text-white">
                    {(ecoSum.total_time_s / 60).toFixed(1)} min
                  </div>
                  <div className="text-[11px] text-slate-400">
                    +{opt.time_added_s.toFixed(0)}s ({opt.time_added_pct.toFixed(1)}%) vs Flat
                  </div>
                </div>

                <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5">
                  <div className="flex items-center justify-between text-[11px] text-slate-400">
                    <span>{isDiesel ? 'FUEL CONSUMED' : 'NET ENERGY'}</span>
                    {isDiesel ? <Flame className="h-3.5 w-3.5 text-amber-400" /> : <Zap className="h-3.5 w-3.5 text-cyan-400" />}
                  </div>
                  <div className="mt-1 text-lg font-bold text-white">
                    {isDiesel
                      ? `${ecoSum.total_fuel_liters.toFixed(1)} L`
                      : `${ecoSum.net_energy_kwh.toFixed(1)} kWh`}
                  </div>
                  <div className="text-[11px] text-slate-400">
                    {isDiesel
                      ? `${ecoSum.fuel_per_1000_gtkm.toFixed(2)} L / 1000 GTKM`
                      : `Regen: +${ecoSum.regen_recovered_kwh.toFixed(1)} kWh`}
                  </div>
                </div>

                <div className="rounded-xl border border-emerald-900/60 bg-emerald-950/20 p-3.5">
                  <div className="flex items-center justify-between text-[11px] text-emerald-300">
                    <span>ATO ECO SAVINGS</span>
                    <Activity className="h-3.5 w-3.5 text-emerald-400" />
                  </div>
                  <div className="mt-1 text-lg font-bold text-emerald-400">
                    {isDiesel ? `${opt.fuel_saved_pct.toFixed(1)}%` : `${opt.energy_saved_pct.toFixed(1)}%`}
                  </div>
                  <div className="text-[11px] text-emerald-300/80">
                    {isDiesel
                      ? `-${opt.fuel_saved_liters.toFixed(1)} L/trip | Coast ${ecoSum.coasting_distance_pct.toFixed(0)}%`
                      : `-${opt.energy_saved_kwh.toFixed(1)} kWh/trip`}
                  </div>
                </div>

                <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5">
                  <div className="text-[11px] text-slate-400">CO₂ &amp; ANNUAL FLEET</div>
                  <div className="mt-1 text-lg font-bold text-white">
                    -{opt.co2_saved_kg.toFixed(0)} kg/trip
                  </div>
                  <div className="text-[11px] text-emerald-400">
                    {(opt.annual_co2_saved_kg / 1000).toFixed(1)} t CO₂ / yr saved
                  </div>
                </div>

                <div
                  className={`rounded-xl border p-3.5 ${
                    ecoSum.brake_thermal_warning
                      ? 'border-red-700 bg-red-950/30'
                      : 'border-slate-800 bg-[#0e1525]'
                  }`}
                >
                  <div className="flex items-center justify-between text-[11px] text-slate-400">
                    <span>BRAKE THERMAL</span>
                    <Thermometer
                      className={`h-3.5 w-3.5 ${
                        ecoSum.brake_thermal_warning ? 'text-red-400' : 'text-amber-400'
                      }`}
                    />
                  </div>
                  <div className="mt-1 flex items-baseline gap-1.5">
                    <span
                      className={`text-lg font-bold ${
                        ecoSum.brake_thermal_warning ? 'text-red-300' : 'text-white'
                      }`}
                    >
                      {(ecoSum.max_brake_temp_c ?? 20).toFixed(0)}°C
                    </span>
                    <span className="text-[10px] text-slate-400">
                      {(ecoSum.total_brake_heat_mj ?? 0).toFixed(0)} MJ
                    </span>
                  </div>
                  <div className="text-[11px] text-cyan-300">
                    Dyn Share: {(ecoSum.dynamic_brake_share_pct ?? 0).toFixed(0)}%
                    {(ecoSum.wheel_slip_events ?? 0) > 0 && (
                      <span className="ml-1 text-rose-400">| Slip×{ecoSum.wheel_slip_events}</span>
                    )}
                  </div>
                </div>

                <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5">
                  <div className="text-[11px] text-slate-400">
                    BALANCING ({dominantSegment.grade_permille >= 0 ? `+${dominantSegment.grade_permille}` : dominantSegment.grade_permille}‰)
                  </div>
                  <div className="mt-1 text-lg font-bold text-cyan-300">
                    {analysis.balancing_speed.can_climb
                      ? `${analysis.balancing_speed.balancing_speed_kmh.toFixed(1)} km/h`
                      : 'STALLED'}
                  </div>
                  <div className="text-[11px] text-slate-400">
                    V_con: {analysis.balancing_speed.transition_speed_kmh.toFixed(1)} km/h
                  </div>
                </div>

                <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5">
                  <div className="flex items-center justify-between text-[11px] text-slate-400">
                    <span>RULING ({rulingGrade}‰)</span>
                    <ShieldAlert className="h-3.5 w-3.5 text-amber-400" />
                  </div>
                  <div className="mt-1 flex items-center gap-2">
                    <span
                      className={`rounded px-2 py-0.5 text-xs font-bold ${
                        analysis.ruling_grade.passes_start_test
                          ? 'bg-emerald-950 text-emerald-400'
                          : 'bg-red-950 text-red-400'
                      }`}
                    >
                      {analysis.ruling_grade.passes_start_test ? 'PASS' : 'OVERLOAD'}
                    </span>
                    <span className="text-sm font-bold text-slate-200">
                      Q_max: {analysis.ruling_grade.max_startable_mass_ton.toFixed(0)}t
                    </span>
                  </div>
                  <div className="mt-0.5 text-[11px] text-slate-400">
                    Train Q: {analysis.ruling_grade.current_wagon_mass_ton.toFixed(0)}t
                  </div>
                </div>
              </section>
            )}

            {/* Playback & Overlay Controls */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-[#0e1525] px-4 py-2.5 text-xs">
              <div className="flex items-center gap-2">
                <button
                  onClick={() => setPlaying((p) => !p)}
                  className="flex items-center gap-1 rounded-lg bg-cyan-500 px-3 py-1.5 font-semibold text-slate-950"
                >
                  {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                  {playing ? 'Pause' : 'Animate Train'}
                </button>
                <button
                  onClick={() => {
                    setPlaying(false);
                    setAnimIdx(0);
                  }}
                  className="rounded-lg bg-slate-800 p-1.5 text-slate-300 hover:bg-slate-700"
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </button>
                <select
                  value={playbackSpeed}
                  onChange={(e) => setPlaybackSpeed(Number(e.target.value))}
                  className="rounded border border-slate-700 bg-[#070b14] px-2 py-1 text-xs"
                >
                  <option value={2}>2x</option>
                  <option value={6}>6x</option>
                  <option value={15}>15x</option>
                </select>
                {loading && <span className="ml-2 text-cyan-400">Recalculating RK4...</span>}
              </div>

              <div className="flex items-center gap-4">
                <label className="flex items-center gap-1.5 text-slate-300">
                  <input type="checkbox" checked={showATP} onChange={(e) => setShowATP(e.target.checked)} />
                  ETCS/ATP Curves
                </label>
                <label className="flex items-center gap-1.5 text-slate-300">
                  <input type="checkbox" checked={showFlatOut} onChange={(e) => setShowFlatOut(e.target.checked)} />
                  Flat-Out Baseline
                </label>
              </div>
            </div>

            {/* Synchronized Speed-Distance & Elevation Charts */}
            {ecoData && (
              <div className="space-y-3">
                <SpeedDistanceChart
                  flatOutPoints={ecoData.optimization.flat_out.points}
                  ecoPoints={ecoPoints}
                  atpCurves={ecoData.atp_curves}
                  stations={route.stations}
                  segments={route.segments}
                  tsrs={route.tsrs}
                  propulsion={train.locomotive.propulsion}
                  totalLengthM={totalLen}
                  currentTrainPosM={currentPt?.position_m || 0}
                  currentTrainSpeedKmh={currentPt?.speed_kmh || 0}
                  showATP={showATP}
                  showFlatOut={showFlatOut}
                  onHoverPoint={setHoveredTelemetry}
                />
                <ElevationProfile
                  route={route}
                  currentTrainPosM={currentPt?.position_m || 0}
                  trainLengthM={trainLengthM}
                />
              </div>
            )}

            {/* Bottom Engineering Charts */}
            {ecoData && analysis && (
              <div className="space-y-4">
                <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                  <TractionResistanceChart
                    train={train}
                    environment={environment}
                    livePoint={hoveredTelemetry || currentPt}
                    defaultGradePermille={dominantSegment.grade_permille}
                    defaultCurveRadiusM={dominantSegment.curve_radius_m}
                    defaultInTunnel={Boolean(dominantSegment.is_tunnel)}
                  />
                  <FuelEnergyChart
                    flatOutPoints={ecoData.optimization.flat_out.points}
                    ecoPoints={ecoPoints}
                    propulsion={train.locomotive.propulsion}
                    totalLengthM={totalLen}
                    currentTrainPosM={(hoveredTelemetry || currentPt)?.position_m || 0}
                  />
                </div>

                {opt?.pareto_frontier && opt.pareto_frontier.length >= 2 && (
                  <ParetoFrontierChart
                    pareto={opt.pareto_frontier}
                    propulsion={train.locomotive.propulsion}
                    activeSlackPct={timeSlackPct}
                    coastZones={opt.optimal_coast_zones || []}
                    cruiseCaps={opt.optimal_cruise_caps || []}
                    onSelectSlackPct={(pct) => setTimeSlackPct(pct)}
                  />
                )}
              </div>
            )}
          </>
        )}
      </main>
    </div>
  );
}

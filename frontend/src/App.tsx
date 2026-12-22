import React, { useEffect, useState } from 'react';
import {
  Activity,
  Download,
  Flame,
  Gauge,
  Play,
  Pause,
  RotateCcw,
  ShieldAlert,
  TrainFront,
  Zap,
} from 'lucide-react';
import {
  downloadCSVReport,
  fetchPresets,
  runAnalyze,
  runEcoOptimize,
} from './api/client';
import { ElevationProfile } from './components/ElevationProfile';
import { FuelEnergyChart } from './components/FuelEnergyChart';
import { LiveCabPanel } from './components/LiveCabPanel';
import { SpeedDistanceChart } from './components/SpeedDistanceChart';
import { TractionResistanceChart } from './components/TractionResistanceChart';
import {
  AnalyzeResponse,
  EcoOptimizeResponse,
  PresetCatalog,
  TrackRoute,
  TrainConsist,
} from './types/railmotion';

export default function App() {
  const [catalog, setCatalog] = useState<PresetCatalog | null>(null);
  const [train, setTrain] = useState<TrainConsist | null>(null);
  const [route, setRoute] = useState<TrackRoute | null>(null);
  const [timeSlackPct, setTimeSlackPct] = useState(6);
  const [rulingGrade, setRulingGrade] = useState(28);
  const [showATP, setShowATP] = useState(true);
  const [showFlatOut, setShowFlatOut] = useState(true);
  const [activeTab, setActiveTab] = useState<'tpc' | 'cab'>('tpc');

  const [ecoData, setEcoData] = useState<EcoOptimizeResponse | null>(null);
  const [analysis, setAnalysis] = useState<AnalyzeResponse | null>(null);
  const [loading, setLoading] = useState(false);

  // Train animation playback state
  const [playing, setPlaying] = useState(false);
  const [animIdx, setAnimIdx] = useState(0);
  const [playbackSpeed, setPlaybackSpeed] = useState(6);

  useEffect(() => {
    fetchPresets().then((cat) => {
      setCatalog(cat);
      setTrain(cat.trains[0]);
      setRoute(cat.routes[0]);
    });
  }, []);

  useEffect(() => {
    if (!train || !route) return;
    let cancelled = false;
    setLoading(true);
    setPlaying(false);
    setAnimIdx(0);

    const dominantGrade = route.segments[0]?.grade_permille ?? 0;
    const dominantCurve = route.segments[0]?.curve_radius_m ?? 0;

    Promise.all([
      runEcoOptimize(train, route, timeSlackPct),
      runAnalyze(train, dominantGrade, dominantCurve, rulingGrade, 300),
    ])
      .then(([ecoRes, anaRes]) => {
        if (cancelled) return;
        setEcoData(ecoRes);
        setAnalysis(anaRes);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [train, route, timeSlackPct, rulingGrade]);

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
      <div className="flex h-screen items-center justify-center bg-[#070b14] text-cyan-400">
        Loading RailMotion TPC/ATP/ATO Engine...
      </div>
    );
  }

  const currentPt = ecoPoints[animIdx] || ecoPoints[0];
  const opt = ecoData?.optimization;
  const isDiesel = train.locomotive.propulsion === 'diesel_electric';
  const totalLen = route.segments[route.segments.length - 1]?.end_m || 1;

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
                Davis Dynamics • RK4 Solver • ATP Braking Curves • Eco-Driving Optimizer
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
              onClick={() => setActiveTab('cab')}
              className={`rounded-lg px-3.5 py-1.5 text-xs font-semibold ${
                activeTab === 'cab' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'
              }`}
            >
              Live Cab Simulator
            </button>
            {opt && (
              <button
                onClick={() => downloadCSVReport(train, route, opt.optimal_coast_zones)}
                className="flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800"
              >
                <Download className="h-3.5 w-3.5 text-cyan-400" /> Export CSV
              </button>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-[1440px] space-y-4 p-4 lg:p-6">
        {/* Configuration Bar */}
        <section className="grid grid-cols-1 gap-3 rounded-xl border border-slate-800 bg-[#0e1525] p-4 md:grid-cols-5">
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
            <label className="mb-1 block text-[11px] font-semibold text-slate-400">TRACK CORRIDOR</label>
            <select
              value={route.id}
              onChange={(e) => {
                const found = catalog.routes.find((r) => r.id === e.target.value);
                if (found) setRoute(JSON.parse(JSON.stringify(found)));
              }}
              className="w-full rounded-lg border border-slate-700 bg-[#070b14] px-2.5 py-2 text-xs text-slate-100"
            >
              {catalog.routes.map((r) => (
                <option key={r.id} value={r.id}>{r.name}</option>
              ))}
            </select>
          </div>

          <div>
            <label className="mb-1 block text-[11px] font-semibold text-slate-400">
              CONSIST: {train.num_locomotives} Loco + {train.num_wagons} Wagons
            </label>
            <div className="flex items-center gap-2">
              <input
                type="number"
                min={1}
                max={4}
                value={train.num_locomotives}
                onChange={(e) => setTrain({ ...train, num_locomotives: Math.max(1, Number(e.target.value)) })}
                className="w-16 rounded border border-slate-700 bg-[#070b14] px-2 py-1.5 text-xs"
              />
              <span className="text-xs text-slate-500">×</span>
              <input
                type="number"
                min={0}
                max={80}
                value={train.num_wagons}
                onChange={(e) => setTrain({ ...train, num_wagons: Math.max(0, Number(e.target.value)) })}
                className="w-20 rounded border border-slate-700 bg-[#070b14] px-2 py-1.5 text-xs"
              />
              <span className="text-[11px] text-cyan-400">
                {(train.num_locomotives * train.locomotive.mass_ton + train.num_wagons * train.wagon.mass_ton).toFixed(0)}t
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
        </section>

        {activeTab === 'cab' ? (
          <LiveCabPanel
            train={train}
            route={route}
            coastZones={opt?.optimal_coast_zones || []}
          />
        ) : (
          <>
            {/* KPI Summary Cards */}
            {opt && analysis && (
              <section className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-6">
                <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5">
                  <div className="flex items-center justify-between text-[11px] text-slate-400">
                    <span>TRIP TIME (ECO)</span>
                    <Gauge className="h-3.5 w-3.5 text-cyan-400" />
                  </div>
                  <div className="mt-1 text-lg font-bold text-white">
                    {(opt.eco.summary.total_time_s / 60).toFixed(1)} min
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
                      ? `${opt.eco.summary.total_fuel_liters.toFixed(1)} L`
                      : `${opt.eco.summary.net_energy_kwh.toFixed(1)} kWh`}
                  </div>
                  <div className="text-[11px] text-slate-400">
                    {isDiesel
                      ? `${opt.eco.summary.fuel_per_1000_gtkm.toFixed(2)} L / 1000 GTKM`
                      : `Regen: +${opt.eco.summary.regen_recovered_kwh.toFixed(1)} kWh`}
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
                      ? `-${opt.fuel_saved_liters.toFixed(1)} L/trip | Coast ${opt.eco.summary.coasting_distance_pct.toFixed(0)}%`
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

                <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5">
                  <div className="text-[11px] text-slate-400">BALANCING SPEED</div>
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
                    <span>RULING GRADE ({rulingGrade}‰)</span>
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
                  totalLengthM={totalLen}
                  currentTrainPosM={currentPt?.position_m || 0}
                  currentTrainSpeedKmh={currentPt?.speed_kmh || 0}
                  showATP={showATP}
                  showFlatOut={showFlatOut}
                />
                <ElevationProfile
                  route={route}
                  currentTrainPosM={currentPt?.position_m || 0}
                />
              </div>
            )}

            {/* Bottom Engineering Charts */}
            {ecoData && analysis && (
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                <TractionResistanceChart
                  points={analysis.force_speed_curves}
                  balancing={analysis.balancing_speed}
                  gradePermille={route.segments[0]?.grade_permille || 0}
                />
                <FuelEnergyChart
                  flatOutPoints={ecoData.optimization.flat_out.points}
                  ecoPoints={ecoPoints}
                  propulsion={train.locomotive.propulsion}
                  totalLengthM={totalLen}
                />
              </div>
            )}
          </>
        )}
      </main>
    </div>
  );
}
import React, { useEffect, useMemo, useState } from 'react';
import { AlertTriangle, Layers, Radio, ShieldCheck, Timer } from 'lucide-react';
import { runHeadwayAnalysis } from '../api/client';
import {
  BlockingTimeBlock,
  EnvironmentConfig,
  HeadwayAnalysisResult,
  SignallingSystem,
  TrackRoute,
  TrainConsist,
} from '../types/railmotion';

interface Props {
  train: TrainConsist;
  route: TrackRoute;
  environment: EnvironmentConfig;
}

const SYS_ACCENT: Record<SignallingSystem, { ring: string; bar: string; badge: string }> = {
  fixed_block_3aspect: { ring: 'border-amber-500', bar: '#f59e0b', badge: 'text-amber-300' },
  fixed_block_4aspect: { ring: 'border-sky-500', bar: '#38bdf8', badge: 'text-sky-300' },
  etcs_level_2: { ring: 'border-cyan-400', bar: '#22d3ee', badge: 'text-cyan-300' },
  etcs_level_3_moving: { ring: 'border-emerald-400', bar: '#10b981', badge: 'text-emerald-300' },
};

const TRAIN_COLORS = ['#22d3ee', '#10b981', '#818cf8', '#f472b6', '#fbbf24', '#38bdf8'];

export const HeadwayCapacityPanel: React.FC<Props> = ({ train, route, environment }) => {
  const [blockLengthM, setBlockLengthM] = useState(2000);
  const [safetyMarginM, setSafetyMarginM] = useState(200);
  const [utilizationPct, setUtilizationPct] = useState(75);
  const [showStairway, setShowStairway] = useState(true);
  const [selectedSys, setSelectedSys] = useState<SignallingSystem>('etcs_level_3_moving');
  const [data, setData] = useState<HeadwayAnalysisResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [hoveredBlock, setHoveredBlock] = useState<BlockingTimeBlock | null>(null);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    const timer = setTimeout(() => {
      runHeadwayAnalysis(train, route, {
        block_length_m: blockLengthM,
        safety_margin_m: safetyMarginM,
        utilization_target: utilizationPct / 100,
        num_trains: 4,
        environment,
      })
        .then((res) => {
          if (cancelled) return;
          setData(res);
          setError(null);
        })
        .catch((err) => {
          if (cancelled) return;
          setError(err instanceof Error ? err.message : 'Headway analysis failed');
        })
        .finally(() => {
          if (!cancelled) setLoading(false);
        });
    }, 120);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [train, route, blockLengthM, safetyMarginM, utilizationPct, environment]);

  const activeResult = useMemo(() => {
    if (!data || data.systems.length === 0) return null;
    return data.systems.find((s) => s.system === selectedSys) || data.systems[0];
  }, [data, selectedSys]);

  // SVG layout for Time-Distance (Stringline) + UIC 406 Blocking Time Stairway
  const width = 960;
  const height = 360;
  const pad = { top: 24, right: 32, bottom: 38, left: 60 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const totalDistM = data?.total_distance_m || route.segments[route.segments.length - 1]?.end_m || 1;

  const maxTimeS = useMemo(() => {
    if (!activeResult) return 1800;
    let maxT = data?.trip_time_s || 600;
    for (const tr of activeResult.stringline_trains) {
      const last = tr.points[tr.points.length - 1];
      if (last && last.time_s > maxT) maxT = last.time_s;
    }
    return Math.max(300, Math.ceil(maxT / 120) * 120);
  }, [activeResult, data?.trip_time_s]);

  const xOfT = (tSec: number) => pad.left + (tSec / Math.max(1, maxTimeS)) * plotW;
  const yOfPos = (posM: number) => pad.top + plotH - (posM / Math.max(1, totalDistM)) * plotH;

  const maxCapTPH = useMemo(() => {
    if (!data || data.systems.length === 0) return 20;
    return Math.max(5, ...data.systems.map((s) => s.theoretical_capacity_tph)) * 1.1;
  }, [data]);

  return (
    <div className="space-y-4">
      {/* Signalling Parameters Bar */}
      <section className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-slate-800 bg-[#0e1525] p-4 text-xs">
        <div className="flex flex-wrap items-center gap-5">
          <div>
            <label className="mb-1 block text-[11px] font-semibold text-slate-400">
              NOMINAL BLOCK LENGTH: <span className="text-cyan-300">{blockLengthM} m</span>
            </label>
            <input
              type="range"
              min={500}
              max={4000}
              step={100}
              value={blockLengthM}
              onChange={(e) => setBlockLengthM(Number(e.target.value))}
              className="w-40 accent-cyan-400"
            />
          </div>

          <div>
            <label className="mb-1 block text-[11px] font-semibold text-slate-400">
              OVERLAP / SAFETY MARGIN: <span className="text-amber-300">{safetyMarginM} m</span>
            </label>
            <input
              type="range"
              min={50}
              max={400}
              step={25}
              value={safetyMarginM}
              onChange={(e) => setSafetyMarginM(Number(e.target.value))}
              className="w-36 accent-amber-400"
            />
          </div>

          <div>
            <label className="mb-1 block text-[11px] font-semibold text-slate-400">
              UIC 406 UTILIZATION: <span className="text-emerald-300">{utilizationPct}%</span>
            </label>
            <input
              type="range"
              min={60}
              max={90}
              step={5}
              value={utilizationPct}
              onChange={(e) => setUtilizationPct(Number(e.target.value))}
              className="w-32 accent-emerald-400"
            />
          </div>
        </div>

        <div className="flex items-center gap-4">
          <label className="flex items-center gap-1.5 text-slate-300">
            <input
              type="checkbox"
              checked={showStairway}
              onChange={(e) => setShowStairway(e.target.checked)}
            />
            UIC 406 Blocking Stairway
          </label>
          {loading && <span className="text-cyan-400">Computing UIC 406...</span>}
        </div>
      </section>

      {error && (
        <div className="rounded-xl border border-red-800 bg-red-950/50 px-4 py-2.5 text-xs text-red-200">
          {error}
        </div>
      )}

      {data?.stalled && (
        <div className="flex items-center gap-2 rounded-xl border border-rose-700 bg-rose-950/50 px-4 py-3 text-xs text-rose-100">
          <AlertTriangle className="h-4 w-4 text-rose-400" />
          <span>
            Cannot compute corridor capacity because the consist stalled: <b>{data.stall_reason}</b>
          </span>
        </div>
      )}

      {/* 4 Signalling System Comparison Cards */}
      {data && data.systems.length > 0 && (
        <section className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-4">
          {data.systems.map((sys) => {
            const isSel = sys.system === activeResult?.system;
            const accent = SYS_ACCENT[sys.system];
            return (
              <button
                key={sys.system}
                onClick={() => setSelectedSys(sys.system)}
                className={`rounded-xl border p-4 text-left transition ${
                  isSel
                    ? `${accent.ring} bg-slate-900/90 shadow-lg shadow-cyan-950/30`
                    : 'border-slate-800 bg-[#0e1525] hover:border-slate-700'
                }`}
              >
                <div className="flex items-center justify-between text-[11px]">
                  <span className={`font-bold uppercase tracking-wide ${accent.badge}`}>
                    {sys.name}
                  </span>
                  {sys.system === 'etcs_level_3_moving' ? (
                    <Radio className="h-3.5 w-3.5 text-emerald-400" />
                  ) : sys.system === 'etcs_level_2' ? (
                    <ShieldCheck className="h-3.5 w-3.5 text-cyan-400" />
                  ) : (
                    <Layers className="h-3.5 w-3.5 text-amber-400" />
                  )}
                </div>

                <div className="mt-2 flex items-baseline justify-between">
                  <div>
                    <div className="text-2xl font-bold text-white">
                      {sys.min_headway_min.toFixed(2)} <span className="text-xs font-normal text-slate-400">min</span>
                    </div>
                    <div className="text-[11px] text-slate-400">
                      H<sub>min</sub> = {sys.min_headway_s.toFixed(0)} s
                    </div>
                  </div>

                  <div className="text-right">
                    <div className="text-lg font-bold text-emerald-400">
                      {sys.practical_capacity_tph.toFixed(1)}{' '}
                      <span className="text-[10px] font-normal text-slate-400">tph</span>
                    </div>
                    <div className="text-[10px] text-slate-400">
                      Max {sys.theoretical_capacity_tph.toFixed(1)} tph
                    </div>
                  </div>
                </div>

                <div className="mt-2.5 flex items-center justify-between border-t border-slate-800/80 pt-2 text-[11px]">
                  <span className="truncate text-slate-400" title={sys.bottleneck_reason}>
                    Bottleneck: <span className="text-slate-200">{sys.bottleneck_reason}</span>
                  </span>
                  {sys.capacity_gain_vs_3asp_pct > 0.5 && (
                    <span className="ml-1 shrink-0 rounded bg-emerald-950 px-1.5 py-0.5 text-[10px] font-bold text-emerald-300">
                      +{sys.capacity_gain_vs_3asp_pct.toFixed(0)}%
                    </span>
                  )}
                </div>
              </button>
            );
          })}
        </section>
      )}

      {/* Time-Distance (Stringline) + UIC 406 Blocking Time Stairway Diagram */}
      {activeResult && !data?.stalled && (
        <section className="rounded-xl border border-slate-800 bg-[#0e1525] p-4">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
            <div className="flex items-center gap-2">
              <Timer className="h-4 w-4 text-cyan-400" />
              <span className="font-semibold tracking-wide text-slate-100">
                TIME–DISTANCE (STRINGLINE) &amp; UIC 406 BLOCKING STAIRWAY —{' '}
                <span className={SYS_ACCENT[activeResult.system].badge}>{activeResult.name}</span>
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-3 text-[11px] text-slate-400">
              <span>
                Effective Block:{' '}
                <b className="text-slate-200">
                  {activeResult.effective_block_length_m > 0
                    ? `${activeResult.effective_block_length_m.toFixed(0)} m`
                    : 'Continuous Moving Block'}
                </b>
              </span>
              <span className="flex items-center gap-1">
                <i className="h-2.5 w-3 rounded-sm border border-cyan-400/70 bg-cyan-500/20" /> Blocking Time
              </span>
              <span className="flex items-center gap-1">
                <i className="h-2.5 w-3 rounded-sm border border-rose-500 bg-rose-500/35" /> Bottleneck Block
              </span>
            </div>
          </div>

          <svg viewBox={`0 0 ${width} ${height}`} className="w-full select-none">
            {/* Horizontal grid lines (Distance km) */}
            {[0, 0.25, 0.5, 0.75, 1].map((f) => {
              const pos = totalDistM * f;
              const y = yOfPos(pos);
              return (
                <g key={`y-${f}`}>
                  <line x1={pad.left} y1={y} x2={width - pad.right} y2={y} stroke="#1e293b" strokeDasharray="3,3" />
                  <text x={pad.left - 8} y={y + 4} textAnchor="end" fill="#64748b" fontSize="10">
                    {(pos / 1000).toFixed(1)} km
                  </text>
                </g>
              );
            })}

            {/* Vertical grid lines (Time min) */}
            {[0, 0.2, 0.4, 0.6, 0.8, 1].map((f) => {
              const tSec = maxTimeS * f;
              const x = xOfT(tSec);
              return (
                <g key={`x-${f}`}>
                  <line x1={x} y1={pad.top} x2={x} y2={height - pad.bottom} stroke="#1e293b" strokeDasharray="3,3" />
                  <text x={x} y={height - 14} textAnchor="middle" fill="#64748b" fontSize="10">
                    {(tSec / 60).toFixed(1)} min
                  </text>
                </g>
              );
            })}

            {/* Active TSR horizontal corridors */}
            {(route.tsrs || [])
              .filter((t) => t.active && t.end_m > t.start_m)
              .map((tsr) => {
                const yTop = yOfPos(tsr.end_m);
                const yBot = yOfPos(tsr.start_m);
                return (
                  <g key={`sl-tsr-${tsr.id}`}>
                    <rect
                      x={pad.left}
                      y={yTop}
                      width={plotW}
                      height={Math.max(3, yBot - yTop)}
                      fill="#f59e0b"
                      opacity={0.12}
                    />
                    <text x={width - pad.right - 4} y={yTop + 10} textAnchor="end" fill="#fbbf24" fontSize="9">
                      TSR {tsr.speed_limit_kmh} km/h
                    </text>
                  </g>
                );
              })}

            {/* Station horizontal reference lines */}
            {route.stations.map((st) => {
              const sy = yOfPos(st.position_m);
              return (
                <g key={`sl-st-${st.name}-${st.position_m}`}>
                  <line x1={pad.left} y1={sy} x2={width - pad.right} y2={sy} stroke="#475569" strokeDasharray="5,4" />
                  <text x={pad.left + 6} y={sy - 4} fill="#cbd5e1" fontSize="9.5" fontWeight="600">
                    {st.name} (Dwell {st.dwell_time_s}s)
                  </text>
                </g>
              );
            })}

            {/* UIC 406 Blocking Time Stairways for Train 1 & Train 2 (demonstrating H_min compression) */}
            {showStairway &&
              [0, 1].map((trainIdx) => {
                const offsetS = trainIdx * activeResult.min_headway_s;
                return activeResult.blocking_stairway.map((blk) => {
                  const x1 = xOfT(blk.start_time_s + offsetS);
                  const x2 = xOfT(blk.end_time_s + offsetS);
                  const yTop = yOfPos(blk.end_m);
                  const yBot = yOfPos(blk.start_m);
                  const isBn = blk.is_bottleneck;
                  const fill = isBn
                    ? trainIdx === 0
                      ? '#f43f5e'
                      : '#fb923c'
                    : trainIdx === 0
                      ? '#06b6d4'
                      : '#10b981';
                  return (
                    <rect
                      key={`blk-${trainIdx}-${blk.block_index}`}
                      x={x1}
                      y={yTop}
                      width={Math.max(1.5, x2 - x1)}
                      height={Math.max(2, yBot - yTop)}
                      fill={fill}
                      fillOpacity={isBn ? 0.34 : 0.14}
                      stroke={fill}
                      strokeOpacity={isBn ? 0.95 : 0.45}
                      strokeWidth={isBn ? 1.4 : 0.8}
                      onMouseEnter={() => setHoveredBlock(blk)}
                      onMouseLeave={() => setHoveredBlock(null)}
                    />
                  );
                });
              })}

            {/* Stringline Train Trajectories */}
            {activeResult.stringline_trains.map((tr, idx) => {
              const color = TRAIN_COLORS[idx % TRAIN_COLORS.length];
              const d = tr.points
                .map((p, i) => `${i === 0 ? 'M' : 'L'}${xOfT(p.time_s).toFixed(1)},${yOfPos(p.position_m).toFixed(1)}`)
                .join(' ');
              const lastPt = tr.points[tr.points.length - 1];
              return (
                <g key={`train-${tr.train_number}`}>
                  <path d={d} fill="none" stroke={color} strokeWidth={idx === 0 ? 2.5 : 2.0} />
                  {lastPt && (
                    <text
                      x={Math.min(width - pad.right - 22, xOfT(lastPt.time_s) + 4)}
                      y={pad.top + 12}
                      fill={color}
                      fontSize="10"
                      fontWeight="bold"
                    >
                      T{tr.train_number}
                    </text>
                  )}
                </g>
              );
            })}

            {/* Axis Titles */}
            <text x={width / 2} y={height - 2} textAnchor="middle" fill="#94a3b8" fontSize="10">
              Time (minutes) — Dispatched at Minimum Headway H_min = {activeResult.min_headway_min.toFixed(2)} min
            </text>
            <text
              x={14}
              y={height / 2}
              transform={`rotate(-90 14 ${height / 2})`}
              textAnchor="middle"
              fill="#94a3b8"
              fontSize="10"
            >
              Corridor Distance (km)
            </text>
          </svg>

          {/* Hovered Block Diagnostics Bar */}
          <div className="mt-2 flex flex-wrap items-center justify-between gap-2 rounded-lg bg-[#070b14] px-3 py-2 text-[11px] text-slate-300">
            {hoveredBlock ? (
              <>
                <span>
                  <b className={hoveredBlock.is_bottleneck ? 'text-rose-400' : 'text-cyan-300'}>
                    Block #{hoveredBlock.block_index}
                    {hoveredBlock.is_bottleneck ? ' [BOTTLENECK]' : ''}
                  </b>{' '}
                  ({(hoveredBlock.start_m / 1000).toFixed(2)}–{(hoveredBlock.end_m / 1000).toFixed(2)} km) —{' '}
                  {hoveredBlock.label}
                </span>
                <span>
                  Blocking Time: <b className="text-white">{hoveredBlock.duration_s.toFixed(1)} s</b> (
                  {(hoveredBlock.start_time_s / 60).toFixed(2)} → {(hoveredBlock.end_time_s / 60).toFixed(2)} min)
                </span>
              </>
            ) : (
              <>
                <span>
                  Critical Bottleneck:{' '}
                  <b className="text-rose-300">
                    {activeResult.bottleneck_reason} ({(activeResult.bottleneck_start_m / 1000).toFixed(1)}–
                    {(activeResult.bottleneck_end_m / 1000).toFixed(1)} km)
                  </b>
                </span>
                <span className="text-slate-400">Hover any blocking-time rectangle to inspect UIC 406 occupancy</span>
              </>
            )}
          </div>
        </section>
      )}

      {/* Comparative Line Capacity Bar Chart */}
      {data && data.systems.length > 0 && !data.stalled && (
        <section className="rounded-xl border border-slate-800 bg-[#0e1525] p-4">
          <div className="mb-3 flex items-center justify-between text-xs">
            <span className="font-semibold tracking-wide text-slate-200">
              CORRIDOR LINE CAPACITY COMPARISON (TRAINS / HOUR / DIRECTION)
            </span>
            <span className="text-[11px] text-slate-400">
              Solid = UIC 406 Practical ({utilizationPct}%) | Ghost = Theoretical (100%)
            </span>
          </div>

          <div className="space-y-3">
            {data.systems.map((sys) => {
              const accent = SYS_ACCENT[sys.system];
              const theoPct = Math.min(100, (sys.theoretical_capacity_tph / maxCapTPH) * 100);
              const pracPct = Math.min(100, (sys.practical_capacity_tph / maxCapTPH) * 100);
              return (
                <div key={`bar-${sys.system}`} className="space-y-1 text-xs">
                  <div className="flex justify-between text-[11px]">
                    <span className="font-medium text-slate-200">{sys.name}</span>
                    <span className="text-slate-300">
                      <b className={accent.badge}>{sys.practical_capacity_tph.toFixed(1)} tph</b> practical /{' '}
                      {sys.theoretical_capacity_tph.toFixed(1)} tph max ({sys.min_headway_s.toFixed(0)}s headway)
                    </span>
                  </div>
                  <div className="relative h-5 w-full overflow-hidden rounded bg-[#070b14]">
                    <div
                      className="absolute inset-y-0 left-0 rounded opacity-30"
                      style={{ width: `${theoPct}%`, backgroundColor: accent.bar }}
                    />
                    <div
                      className="absolute inset-y-0 left-0 rounded transition-all duration-300"
                      style={{ width: `${pracPct}%`, backgroundColor: accent.bar }}
                    />
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}
    </div>
  );
};

import React, { useEffect, useMemo, useRef, useState } from 'react';
import { getCabWebSocketURL } from '../api/client';
import {
  ATPStatus,
  CabMode,
  CabTelemetryFrame,
  CoastZone,
  EnvironmentConfig,
  LegSpeedCap,
  TrackRoute,
  TrainConsist,
} from '../types/railmotion';

interface Props {
  train: TrainConsist;
  route: TrackRoute;
  coastZones: CoastZone[];
  cruiseCaps?: LegSpeedCap[];
  environment: EnvironmentConfig;
}

const ATP_BADGES: Record<ATPStatus, { label: string; cls: string }> = {
  normal: { label: 'ATP NORMAL', cls: 'bg-emerald-950 text-emerald-400 border-emerald-700' },
  overspeed: { label: 'OVERSPEED', cls: 'bg-amber-950 text-amber-300 border-amber-600' },
  warning: { label: 'ATP WARNING', cls: 'bg-orange-950 text-orange-400 border-orange-600' },
  sbi_active: { label: 'SBI INTERVENTION', cls: 'bg-red-950 text-red-400 border-red-600 animate-pulse' },
  ebi_active: { label: 'EBI EMERGENCY', cls: 'bg-red-900 text-white border-red-500 animate-pulse' },
};

// Helper to draw an SVG circular arc from startDeg to endDeg
function describeArc(cx: number, cy: number, r: number, startDeg: number, endDeg: number): string {
  if (endDeg <= startDeg + 0.2) return '';
  const startRad = (startDeg * Math.PI) / 180;
  const endRad = (endDeg * Math.PI) / 180;
  const x1 = cx + Math.cos(startRad) * r;
  const y1 = cy + Math.sin(startRad) * r;
  const x2 = cx + Math.cos(endRad) * r;
  const y2 = cy + Math.sin(endRad) * r;
  const largeArc = endDeg - startDeg > 180 ? 1 : 0;
  return `M ${x1.toFixed(1)} ${y1.toFixed(1)} A ${r} ${r} 0 ${largeArc} 1 ${x2.toFixed(1)} ${y2.toFixed(1)}`;
}

// ETCS ERA_ERTMS_015560 logarithmic vertical scale mapper for Planning Area (0 at bottom, rangeM at top)
function planningNormY(offsetM: number, rangeM: number): number {
  const clamped = Math.max(0, Math.min(rangeM, offsetM));
  // Pure linear 0..125m for crisp near-target precision, log above 125m
  const knee = 125.0;
  const kneeFrac = 0.16;
  if (clamped <= knee) {
    return (clamped / knee) * kneeFrac;
  }
  const logRatio = Math.log(clamped / knee) / Math.log(Math.max(knee * 2, rangeM) / knee);
  return kneeFrac + logRatio * (1 - kneeFrac);
}

export const LiveCabPanel: React.FC<Props> = ({
  train,
  route,
  coastZones,
  cruiseCaps = [],
  environment,
}) => {
  const wsRef = useRef<WebSocket | null>(null);
  const [connected, setConnected] = useState(false);
  const [mode, setMode] = useState<CabMode>('manual');
  const [throttle, setThrottle] = useState(0);
  const [brake, setBrake] = useState(0);
  const [planningRangeM, setPlanningRangeM] = useState<4000 | 8000>(4000);
  const [frame, setFrame] = useState<CabTelemetryFrame | null>(null);

  const safeSend = (payload: object) => {
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(payload));
    }
  };

  // Keep a key excluding TSRs so mid-run TSR edits update over the open WS without resetting the train
  const routeKey = useMemo(
    () => JSON.stringify({ id: route.id, segments: route.segments, stations: route.stations }),
    [route.id, route.segments, route.stations]
  );

  useEffect(() => {
    const ws = new WebSocket(getCabWebSocketURL());
    wsRef.current = ws;

    ws.onopen = () => {
      setConnected(true);
      ws.send(
        JSON.stringify({
          type: 'init',
          train,
          route,
          coast_zones: coastZones,
          cruise_caps: cruiseCaps,
          environment,
          planning_range_m: planningRangeM,
          input: { mode: 'manual', throttle_notch: 0, brake_command: 0, emergency_stop: false },
        })
      );
      setMode('manual');
      setThrottle(0);
      setBrake(0);
    };
    ws.onmessage = (ev) => {
      const data: CabTelemetryFrame = JSON.parse(ev.data);
      setFrame(data);
    };
    ws.onclose = () => setConnected(false);

    return () => {
      ws.close();
    };
  }, [train, routeKey, coastZones, cruiseCaps, environment]);

  // Mid-run live TSR injection into open cab WebSocket
  useEffect(() => {
    safeSend({
      type: 'tsr',
      tsrs: route.tsrs || [],
    });
  }, [route.tsrs]);

  // Update ETCS Planning Area lookahead horizon live (4 km / 8 km)
  useEffect(() => {
    safeSend({
      type: 'planning_range',
      planning_range_m: planningRangeM,
    });
  }, [planningRangeM]);

  const sendInput = (nextMode: CabMode, nextThrottle: number, nextBrake: number, eStop = false) => {
    const clampedT = Math.max(0, Math.min(1, nextThrottle));
    const clampedB = Math.max(0, Math.min(1, nextBrake));
    setMode(nextMode);
    setThrottle(clampedT);
    setBrake(clampedB);
    safeSend({
      type: 'input',
      input: {
        mode: nextMode,
        throttle_notch: clampedT,
        brake_command: clampedB,
        emergency_stop: eStop,
      },
    });
  };

  // Keyboard shortcuts for Manual Cab driving (W/Up, S/Down, C=Coast, Space=E-Stop)
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (mode !== 'manual') return;

      if (e.key === 'w' || e.key === 'W' || e.key === 'ArrowUp') {
        e.preventDefault();
        if (brake > 0) sendInput('manual', 0, brake - 0.15);
        else sendInput('manual', throttle + 0.1, 0);
      } else if (e.key === 's' || e.key === 'S' || e.key === 'ArrowDown') {
        e.preventDefault();
        if (throttle > 0) sendInput('manual', throttle - 0.15, 0);
        else sendInput('manual', 0, brake + 0.15);
      } else if (e.key === 'c' || e.key === 'C') {
        sendInput('manual', 0, 0);
      } else if (e.code === 'Space') {
        e.preventDefault();
        sendInput('manual', 0, 1, true);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [mode, throttle, brake]);

  const resetSession = () => {
    setThrottle(0);
    setBrake(0);
    safeSend({
      type: 'reset',
      input: {
        mode,
        throttle_notch: 0,
        brake_command: 0,
        emergency_stop: false,
      },
    });
  };

  // ETCS DMI Circular Speed Gauge (CSG) math (270-deg sweep from -225 to +45)
  const maxDial = useMemo(() => {
    const raw = Math.max(160, train.locomotive.max_speed_kmh || 180);
    return Math.ceil(raw / 20) * 20;
  }, [train.locomotive.max_speed_kmh]);

  const dialTicks = useMemo(() => {
    const step = maxDial > 200 ? 25 : 20;
    const ticks: number[] = [];
    for (let v = 0; v <= maxDial; v += step) ticks.push(v);
    return ticks;
  }, [maxDial]);

  const speed = frame?.telemetry.speed_kmh ?? 0;
  const perm = frame?.permitted_speed_kmh ?? 0;
  const ind = frame?.indication_speed_kmh ?? perm;
  const sbi = frame?.sbi_speed_kmh ?? perm + 5;
  const mrsp = frame?.telemetry.speed_limit_kmh ?? perm;
  const brakeTemp = frame?.telemetry.brake_temp_c ?? environment.ambient_temp_c;
  const planning = frame?.planning_area;
  const targetSpeed = planning?.target_speed_kmh ?? 0;
  const targetDist = planning?.target_dist_m ?? 0;
  const inTSM = perm < mrsp - 1.0 || (targetDist > 0 && targetDist <= 1500 && targetSpeed < mrsp - 1.0);

  const angleFor = (v: number) => -225 + (Math.max(0, Math.min(v, maxDial)) / maxDial) * 270;
  const badge = ATP_BADGES[frame?.atp_status || 'normal'];

  // CSG color coding per ERA ETCS DMI specification
  const csgPermColor =
    frame?.atp_status === 'ebi_active' || frame?.atp_status === 'sbi_active'
      ? '#ef4444'
      : frame?.atp_status === 'warning' || frame?.atp_status === 'overspeed'
        ? '#f97316'
        : inTSM
          ? '#facc15'
          : '#cbd5e1';

  // Planning Area SVG geometry
  const paW = 260;
  const paH = 295;
  const paPadTop = 18;
  const paPadBot = 18;
  const paPlotH = paH - paPadTop - paPadBot;
  const activeRange = planning?.range_m || planningRangeM;
  const paY = (offsetM: number) => paPadTop + paPlotH * (1 - planningNormY(offsetM, activeRange));
  const paTicks = activeRange >= 7500 ? [0, 125, 250, 500, 1000, 2000, 4000, 8000] : [0, 125, 250, 500, 1000, 2000, 4000];

  // Target Distance bar fill fraction (logarithmic up to 1000m)
  const targetBarFrac =
    targetDist <= 0 ? 0 : targetDist >= 1000 ? 1 : planningNormY(targetDist, 1000);

  return (
    <div className="space-y-4">
      {/* Authentic ETCS DMI Display Deck (Target Bar + CSG + Planning Area) */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
        {/* Left/Center: ETCS Target Distance Bar + Circular Speed Gauge (CSG) */}
        <div className="flex flex-col justify-between rounded-xl border border-slate-800 bg-[#0b1120] p-4 lg:col-span-5">
          <div className="mb-2 flex w-full items-center justify-between text-xs">
            <span className="font-bold tracking-wider text-slate-200">ETCS LEVEL 2/3 DMI — CSG</span>
            <span className={`rounded border px-2 py-0.5 text-[11px] font-bold ${badge.cls}`}>
              {badge.label}
            </span>
          </div>

          <div className="flex items-center justify-center gap-3">
            {/* ETCS Target Speed & Logarithmic Target Distance Bar */}
            <div className="flex flex-col items-center">
              <div className="mb-1 rounded border border-slate-700 bg-[#070b14] px-2 py-0.5 text-center">
                <div className="text-[9px] text-slate-400">V_TGT</div>
                <div className={`text-sm font-bold ${inTSM ? 'text-amber-300' : 'text-slate-500'}`}>
                  {inTSM ? targetSpeed.toFixed(0) : '---'}
                </div>
              </div>
              <div className="relative h-44 w-7 overflow-hidden rounded border border-slate-700 bg-[#070b14]">
                {inTSM && (
                  <div
                    className="absolute inset-x-0 bottom-0 transition-all duration-150"
                    style={{
                      height: `${Math.round(targetBarFrac * 100)}%`,
                      backgroundColor:
                        frame?.atp_intervention ? '#ef4444' : targetDist < 400 ? '#f59e0b' : '#38bdf8',
                    }}
                  />
                )}
              </div>
              <div className="mt-1 text-[10px] font-semibold text-slate-300">
                {targetDist >= 1000 ? `${(targetDist / 1000).toFixed(1)}km` : `${Math.round(targetDist)}m`}
              </div>
            </div>

            {/* Circular Speed Gauge (CSG) */}
            <svg viewBox="0 0 230 230" className="h-60 w-60">
              <circle cx="115" cy="115" r="102" fill="#070b14" stroke="#1e293b" strokeWidth="2.5" />

              {/* Base dark-grey speed arc up to V_target (or V_perm) */}
              {perm > 0.5 && (
                <path
                  d={describeArc(115, 115, 92, angleFor(0), angleFor(inTSM ? Math.min(targetSpeed, perm) : perm))}
                  fill="none"
                  stroke="#475569"
                  strokeWidth="8"
                />
              )}

              {/* Active CSG supervision arc from TargetSpeed to V_perm */}
              {inTSM && perm > targetSpeed + 0.5 && (
                <path
                  d={describeArc(115, 115, 92, angleFor(targetSpeed), angleFor(perm))}
                  fill="none"
                  stroke={csgPermColor}
                  strokeWidth="8"
                />
              )}

              {/* Overspeed / Intervention arc above V_perm */}
              {speed > perm + 0.5 && (
                <path
                  d={describeArc(115, 115, 92, angleFor(perm), angleFor(Math.min(maxDial, Math.max(speed, sbi))))}
                  fill="none"
                  stroke={frame?.atp_intervention ? '#ef4444' : '#f97316'}
                  strokeWidth="9"
                />
              )}

              {/* Dynamic tick marks up to maxDial */}
              {dialTicks.map((v) => {
                const rad = (angleFor(v) * Math.PI) / 180;
                const x1 = 115 + Math.cos(rad) * 76;
                const y1 = 115 + Math.sin(rad) * 76;
                const x2 = 115 + Math.cos(rad) * 85;
                const y2 = 115 + Math.sin(rad) * 85;
                const tx = 115 + Math.cos(rad) * 62;
                const ty = 115 + Math.sin(rad) * 62 + 3;
                return (
                  <g key={v}>
                    <line x1={x1} y1={y1} x2={x2} y2={y2} stroke="#64748b" strokeWidth="1.5" />
                    <text x={tx} y={ty} textAnchor="middle" fill="#94a3b8" fontSize="8.5">
                      {v}
                    </text>
                  </g>
                );
              })}

              {/* Indication speed (I) subtle cyan tick */}
              {ind < perm - 1.0 && (() => {
                const rad = (angleFor(ind) * Math.PI) / 180;
                return (
                  <line
                    x1={115 + Math.cos(rad) * 78}
                    y1={115 + Math.sin(rad) * 78}
                    x2={115 + Math.cos(rad) * 96}
                    y2={115 + Math.sin(rad) * 96}
                    stroke="#38bdf8"
                    strokeWidth="2.5"
                  />
                );
              })()}

              {/* Permitted speed hook (V_perm) */}
              {(() => {
                const rad = (angleFor(perm) * Math.PI) / 180;
                return (
                  <line
                    x1={115 + Math.cos(rad) * 76}
                    y1={115 + Math.sin(rad) * 76}
                    x2={115 + Math.cos(rad) * 98}
                    y2={115 + Math.sin(rad) * 98}
                    stroke="#facc15"
                    strokeWidth="3.5"
                  />
                );
              })()}

              {/* Speed needle */}
              {(() => {
                const rad = (angleFor(speed) * Math.PI) / 180;
                const nx = 115 + Math.cos(rad) * 72;
                const ny = 115 + Math.sin(rad) * 72;
                const needleColor = frame?.atp_intervention
                  ? '#ef4444'
                  : frame?.atp_status === 'warning' || frame?.atp_status === 'overspeed'
                    ? '#f97316'
                    : '#22d3ee';
                return (
                  <>
                    <line x1="115" y1="115" x2={nx} y2={ny} stroke={needleColor} strokeWidth="3.2" strokeLinecap="round" />
                    <circle cx="115" cy="115" r="14" fill="#0e1525" stroke={needleColor} strokeWidth="2.5" />
                  </>
                );
              })()}

              <text x="115" y="165" textAnchor="middle" fill="#f8fafc" fontSize="24" fontWeight="bold">
                {speed.toFixed(1)}
              </text>
              <text x="115" y="181" textAnchor="middle" fill="#94a3b8" fontSize="9.5">
                km/h | V_perm {perm.toFixed(0)} | SBI {sbi.toFixed(0)}
              </text>
            </svg>
          </div>

          <div className="mt-2 flex flex-wrap items-center justify-center gap-2 text-xs text-slate-400">
            <span>
              WS: {connected ? <span className="text-emerald-400">LIVE 4Hz</span> : <span className="text-red-400">OFFLINE</span>}
            </span>
            {frame?.telemetry.wheel_slip_active && (
              <span className="rounded bg-rose-950 px-2 py-0.5 text-[10px] font-bold text-rose-300 animate-pulse">
                WHEEL-SLIP
              </span>
            )}
            {frame?.telemetry.in_tunnel && (
              <span className="rounded bg-indigo-950 px-2 py-0.5 text-[10px] font-bold text-indigo-300">
                IN TUNNEL
              </span>
            )}
            {frame?.tsr_active && (
              <span className="rounded bg-amber-950 px-2 py-0.5 text-[10px] font-bold text-amber-300 animate-pulse">
                TSR ACTIVE
              </span>
            )}
          </div>
        </div>

        {/* Center: Official ETCS DMI Planning Area (Logarithmic 4 km / 8 km Lookahead) */}
        <div className="flex flex-col rounded-xl border border-slate-800 bg-[#0b1120] p-4 lg:col-span-3">
          <div className="mb-2 flex items-center justify-between text-xs">
            <span className="font-bold tracking-wide text-slate-200">ETCS PLANNING AREA</span>
            <div className="flex overflow-hidden rounded border border-slate-700 bg-[#070b14] text-[10px]">
              <button
                onClick={() => setPlanningRangeM(4000)}
                className={`px-2 py-0.5 font-semibold ${
                  planningRangeM === 4000 ? 'bg-cyan-500 text-slate-950' : 'text-slate-400'
                }`}
              >
                4 km
              </button>
              <button
                onClick={() => setPlanningRangeM(8000)}
                className={`px-2 py-0.5 font-semibold ${
                  planningRangeM === 8000 ? 'bg-cyan-500 text-slate-950' : 'text-slate-400'
                }`}
              >
                8 km
              </button>
            </div>
          </div>

          <svg viewBox={`0 0 ${paW} ${paH}`} className="w-full flex-1 select-none">
            {/* Column headers */}
            <text x="20" y="11" textAnchor="middle" fill="#64748b" fontSize="8.5">DIST</text>
            <text x="64" y="11" textAnchor="middle" fill="#64748b" fontSize="8.5">GRAD‰</text>
            <text x="172" y="11" textAnchor="middle" fill="#64748b" fontSize="8.5">SPEED / TSR / COAST</text>

            {/* Background columns */}
            <rect x="44" y={paPadTop} width="40" height={paPlotH} fill="#070b14" stroke="#1e293b" />
            <rect x="92" y={paPadTop} width="160" height={paPlotH} fill="#070b14" stroke="#1e293b" />

            {/* Logarithmic distance scale ticks */}
            {paTicks.map((d) => {
              const y = paY(d);
              return (
                <g key={`pa-${d}`}>
                  <line x1="38" y1={y} x2="252" y2={y} stroke="#1e293b" strokeDasharray={d === 0 ? undefined : '2,3'} />
                  <text x="35" y={y + 3} textAnchor="end" fill="#64748b" fontSize="8">
                    {d >= 1000 ? `${d / 1000}k` : d}
                  </text>
                </g>
              );
            })}

            {/* Gradient profile vertical bands */}
            {(planning?.gradients || []).map((g, idx) => {
              const yTop = paY(g.end_offset_m);
              const yBot = paY(g.start_offset_m);
              const h = Math.max(2, yBot - yTop);
              const fill = g.is_tunnel
                ? '#312e81'
                : g.grade_permille > 2
                  ? '#334155'
                  : g.grade_permille < -2
                    ? '#1e3a5f'
                    : '#1e293b';
              const txtColor = g.grade_permille > 12 ? '#fbbf24' : g.grade_permille < -12 ? '#60a5fa' : '#cbd5e1';
              return (
                <g key={`pg-${idx}`}>
                  <rect x="45" y={yTop} width="38" height={h} fill={fill} stroke="#0b1120" strokeWidth="1" />
                  {h >= 14 && (
                    <text
                      x="64"
                      y={yTop + h / 2 + 3}
                      textAnchor="middle"
                      fill={txtColor}
                      fontSize="8.5"
                      fontWeight="bold"
                    >
                      {g.grade_permille >= 0 ? `+${g.grade_permille.toFixed(0)}` : g.grade_permille.toFixed(0)}
                    </text>
                  )}
                </g>
              );
            })}

            {/* Upcoming Speed / TSR / Coasting / Station Events */}
            {(planning?.events || []).map((ev, idx) => {
              const y = paY(ev.offset_m);
              const isDrop = ev.type === 'speed_drop' || ev.type === 'tsr_start';
              const isRise = ev.type === 'speed_rise' || ev.type === 'tsr_end';
              const isCoast = ev.type === 'coast_start';
              const isStop = ev.type === 'station' || ev.type === 'eoa';
              const color = isStop
                ? '#ef4444'
                : ev.type === 'tsr_start'
                  ? '#f59e0b'
                  : isDrop
                    ? '#facc15'
                    : isCoast
                      ? '#a3e635'
                      : '#34d399';
              const badgeText = isStop
                ? `■ ${ev.label}`
                : ev.type === 'tsr_start'
                  ? `▼ TSR ${ev.value_kmh?.toFixed(0)}`
                  : isDrop
                    ? `▼ ${ev.value_kmh?.toFixed(0)} km/h`
                    : isRise
                      ? `▲ ${ev.value_kmh ? `${ev.value_kmh.toFixed(0)} km/h` : ev.label}`
                      : `⚡ ${ev.label}`;

              return (
                <g key={`pe-${idx}`}>
                  <line x1="92" y1={y} x2="252" y2={y} stroke={color} strokeWidth={isStop ? 2 : 1.2} opacity={0.85} />
                  <rect x="96" y={y - 10} width="112" height="14" rx="3" fill="#0b1120" stroke={color} strokeWidth="0.8" />
                  <text x="101" y={y} fill={color} fontSize="8.5" fontWeight="bold">
                    {badgeText.slice(0, 18)}
                  </text>
                  <text x="248" y={y} textAnchor="end" fill="#94a3b8" fontSize="8">
                    {ev.offset_m >= 1000 ? `${(ev.offset_m / 1000).toFixed(1)}k` : `${Math.round(ev.offset_m)}m`}
                  </text>
                </g>
              );
            })}

            {/* Train nose baseline (0 m) */}
            <line x1="40" y1={paY(0)} x2="252" y2={paY(0)} stroke="#22d3ee" strokeWidth="2.5" />
          </svg>
        </div>

        {/* Right: Cab Controls & Live Telemetry */}
        <div className="flex flex-col justify-between rounded-xl border border-slate-800 bg-[#0e1525] p-4 lg:col-span-4">
          <div>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="flex gap-2">
                <button
                  onClick={() => sendInput('manual', throttle, brake)}
                  className={`rounded-lg px-3 py-1.5 text-xs font-semibold ${
                    mode === 'manual' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'
                  }`}
                >
                  MANUAL CAB
                </button>
                <button
                  onClick={() => sendInput('ato', 0, 0)}
                  className={`rounded-lg px-3 py-1.5 text-xs font-semibold ${
                    mode === 'ato' ? 'bg-emerald-500 text-slate-950' : 'bg-slate-800 text-slate-300'
                  }`}
                >
                  ATO ECO-PILOT
                </button>
              </div>

              <button
                onClick={resetSession}
                className="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
              >
                Reset
              </button>
            </div>

            <div className="space-y-3">
              <div className="rounded-lg border border-slate-800 bg-[#070b14] p-3">
                <div className="mb-1.5 flex justify-between text-xs">
                  <span className="font-semibold text-cyan-400">THROTTLE NOTCH</span>
                  <span>{Math.round((frame?.active_throttle ?? throttle) * 100)}%</span>
                </div>
                <input
                  type="range"
                  min={0}
                  max={100}
                  disabled={mode === 'ato'}
                  value={Math.round((mode === 'ato' ? (frame?.active_throttle ?? 0) : throttle) * 100)}
                  onChange={(e) => sendInput('manual', Number(e.target.value) / 100, 0)}
                  className="w-full accent-cyan-400"
                />
                <button
                  disabled={mode === 'ato'}
                  onClick={() => sendInput('manual', 0, 0)}
                  className="mt-2 w-full rounded bg-slate-800 py-1 text-xs font-semibold text-lime-300 hover:bg-slate-700 disabled:opacity-40"
                >
                  COAST (Key: C)
                </button>
              </div>

              <div className="rounded-lg border border-slate-800 bg-[#070b14] p-3">
                <div className="mb-1.5 flex justify-between text-xs">
                  <span className="font-semibold text-amber-400">SERVICE BRAKE</span>
                  <span>{Math.round((frame?.active_brake ?? brake) * 100)}%</span>
                </div>
                <input
                  type="range"
                  min={0}
                  max={100}
                  disabled={mode === 'ato'}
                  value={Math.round((mode === 'ato' ? (frame?.active_brake ?? 0) : brake) * 100)}
                  onChange={(e) => sendInput('manual', 0, Number(e.target.value) / 100)}
                  className="w-full accent-amber-400"
                />
                <button
                  onClick={() => sendInput('manual', 0, 1, true)}
                  className="mt-2 w-full rounded bg-red-600 py-1.5 text-xs font-bold text-white hover:bg-red-500"
                >
                  EMERGENCY STOP (EBI • Space)
                </button>
              </div>
            </div>
          </div>

          <div className="mt-3 text-[10px] text-slate-500">
            Keys (Manual): <b className="text-slate-300">W/↑</b> Throttle • <b className="text-slate-300">S/↓</b> Brake •{' '}
            <b className="text-slate-300">C</b> Coast • <b className="text-slate-300">Space</b> EBI
          </div>
        </div>
      </div>

      {/* Live Telemetry Readout Strip */}
      <div className="grid grid-cols-2 gap-3 rounded-xl border border-slate-800 bg-[#0e1525] p-3 text-xs sm:grid-cols-3 lg:grid-cols-6">
        <div className="rounded-lg bg-[#070b14] p-3">
          <div className="text-slate-400">Position</div>
          <div className="text-base font-bold text-slate-100">
            {((frame?.telemetry.position_m ?? 0) / 1000).toFixed(2)} km
          </div>
        </div>
        <div className="rounded-lg bg-[#070b14] p-3">
          <div className="text-slate-400">Next Stop ({frame?.next_station_name || '-'})</div>
          <div className="text-base font-bold text-cyan-300">
            {((frame?.dist_to_next_station_m ?? 0) / 1000).toFixed(2)} km
          </div>
        </div>
        <div className="rounded-lg bg-[#070b14] p-3">
          <div className="text-slate-400">Eff. Grade / Regime</div>
          <div className="text-sm font-bold text-amber-300">
            {(frame?.telemetry.grade_permille ?? 0).toFixed(1)}‰ | {frame?.telemetry.regime ?? 'dwell'}
          </div>
        </div>
        <div className="rounded-lg bg-[#070b14] p-3">
          <div className="text-slate-400">Brake Temp</div>
          <div
            className={`text-base font-bold ${
              brakeTemp >= 350 ? 'text-red-400' : brakeTemp >= 220 ? 'text-amber-300' : 'text-slate-100'
            }`}
          >
            {brakeTemp.toFixed(0)}°C
          </div>
        </div>
        <div className="rounded-lg bg-[#070b14] p-3">
          <div className="text-slate-400">Dyn / Pneu Brake</div>
          <div className="text-sm font-bold text-slate-200">
            {((frame?.telemetry.dynamic_brake_kgf ?? 0) / 1000).toFixed(1)}t /{' '}
            {((frame?.telemetry.pneumatic_brake_kgf ?? 0) / 1000).toFixed(1)}t
          </div>
        </div>
        <div className="rounded-lg bg-[#070b14] p-3">
          <div className="text-slate-400">Cum. Fuel / Energy</div>
          <div className="text-base font-bold text-emerald-400">
            {train.locomotive.propulsion === 'diesel_electric'
              ? `${(frame?.telemetry.cum_fuel_liters ?? 0).toFixed(1)} L`
              : `${(frame?.telemetry.cum_energy_kwh ?? 0).toFixed(1)} kWh`}
          </div>
        </div>
      </div>
    </div>
  );
};

import React, { useEffect, useMemo, useRef, useState } from 'react';
import { getCabWebSocketURL } from '../api/client';
import {
  ATPStatus,
  CabMode,
  CabTelemetryFrame,
  CoastZone,
  EnvironmentConfig,
  TrackRoute,
  TrainConsist,
} from '../types/railmotion';

interface Props {
  train: TrainConsist;
  route: TrackRoute;
  coastZones: CoastZone[];
  environment: EnvironmentConfig;
}

const ATP_BADGES: Record<ATPStatus, { label: string; cls: string }> = {
  normal: { label: 'ATP NORMAL', cls: 'bg-emerald-950 text-emerald-400 border-emerald-700' },
  overspeed: { label: 'OVERSPEED', cls: 'bg-amber-950 text-amber-300 border-amber-600' },
  warning: { label: 'ATP WARNING', cls: 'bg-orange-950 text-orange-400 border-orange-600' },
  sbi_active: { label: 'SBI INTERVENTION', cls: 'bg-red-950 text-red-400 border-red-600 animate-pulse' },
  ebi_active: { label: 'EBI EMERGENCY', cls: 'bg-red-900 text-white border-red-500 animate-pulse' },
};

export const LiveCabPanel: React.FC<Props> = ({ train, route, coastZones, environment }) => {
  const wsRef = useRef<WebSocket | null>(null);
  const [connected, setConnected] = useState(false);
  const [mode, setMode] = useState<CabMode>('manual');
  const [throttle, setThrottle] = useState(0);
  const [brake, setBrake] = useState(0);
  const [frame, setFrame] = useState<CabTelemetryFrame | null>(null);

  const safeSend = (payload: object) => {
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(payload));
    }
  };

  // Keep a ref to latest route TSRs so mid-run TSR edits update over the open WS without resetting the train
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
          environment,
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
  }, [train, routeKey, coastZones, environment]);

  // Mid-run live TSR injection into open cab WebSocket
  useEffect(() => {
    safeSend({
      type: 'tsr',
      tsrs: route.tsrs || [],
    });
  }, [route.tsrs]);

  const sendInput = (nextMode: CabMode, nextThrottle: number, nextBrake: number, eStop = false) => {
    setMode(nextMode);
    setThrottle(nextThrottle);
    setBrake(nextBrake);
    safeSend({
      type: 'input',
      input: {
        mode: nextMode,
        throttle_notch: nextThrottle,
        brake_command: nextBrake,
        emergency_stop: eStop,
      },
    });
  };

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

  // ETCS DMI Circular Speedometer math (270-degree sweep from -225 deg to +45 deg)
  // Dynamic dial ceiling & tick spacing supports up to 260+ km/h EMUs cleanly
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
  const brakeTemp = frame?.telemetry.brake_temp_c ?? environment.ambient_temp_c;
  const angleFor = (v: number) => -225 + (Math.min(v, maxDial) / maxDial) * 270;

  const badge = ATP_BADGES[frame?.atp_status || 'normal'];

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
      {/* ETCS DMI Gauge */}
      <div className="flex flex-col items-center justify-center rounded-xl border border-slate-800 bg-[#0e1525] p-5">
        <div className="mb-3 flex w-full items-center justify-between text-xs">
          <span className="font-semibold text-slate-300">ETCS CAB DMI</span>
          <span className={`rounded border px-2 py-0.5 text-[11px] font-bold ${badge.cls}`}>
            {badge.label}
          </span>
        </div>

        <svg viewBox="0 0 220 220" className="h-56 w-56">
          <circle cx="110" cy="110" r="95" fill="#070b14" stroke="#1e293b" strokeWidth="3" />
          {/* Dynamic tick marks up to maxDial */}
          {dialTicks.map((v) => {
            const rad = (angleFor(v) * Math.PI) / 180;
            const x1 = 110 + Math.cos(rad) * 78;
            const y1 = 110 + Math.sin(rad) * 78;
            const x2 = 110 + Math.cos(rad) * 88;
            const y2 = 110 + Math.sin(rad) * 88;
            const tx = 110 + Math.cos(rad) * 63;
            const ty = 110 + Math.sin(rad) * 63 + 3;
            return (
              <g key={v}>
                <line x1={x1} y1={y1} x2={x2} y2={y2} stroke="#475569" strokeWidth="1.5" />
                <text x={tx} y={ty} textAnchor="middle" fill="#64748b" fontSize="8.5">
                  {v}
                </text>
              </g>
            );
          })}

          {/* Permitted speed hook */}
          {(() => {
            const rad = (angleFor(perm) * Math.PI) / 180;
            const hx1 = 110 + Math.cos(rad) * 75;
            const hy1 = 110 + Math.sin(rad) * 75;
            const hx2 = 110 + Math.cos(rad) * 92;
            const hy2 = 110 + Math.sin(rad) * 92;
            return <line x1={hx1} y1={hy1} x2={hx2} y2={hy2} stroke="#f59e0b" strokeWidth="3.5" />;
          })()}

          {/* Speed needle */}
          {(() => {
            const rad = (angleFor(speed) * Math.PI) / 180;
            const nx = 110 + Math.cos(rad) * 72;
            const ny = 110 + Math.sin(rad) * 72;
            const needleColor = frame?.atp_intervention ? '#ef4444' : '#22d3ee';
            return (
              <>
                <line x1="110" y1="110" x2={nx} y2={ny} stroke={needleColor} strokeWidth="3" strokeLinecap="round" />
                <circle cx="110" cy="110" r="8" fill={needleColor} />
              </>
            );
          })()}

          <text x="110" y="155" textAnchor="middle" fill="#f8fafc" fontSize="22" fontWeight="bold">
            {speed.toFixed(1)}
          </text>
          <text x="110" y="170" textAnchor="middle" fill="#64748b" fontSize="10">
            km/h (V_perm: {perm.toFixed(0)})
          </text>
        </svg>

        <div className="mt-2 flex flex-wrap items-center justify-center gap-2 text-xs text-slate-400">
          <span>
            WS: {connected ? <span className="text-emerald-400">LIVE</span> : <span className="text-red-400">DISCONNECTED</span>}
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

      {/* Cab Controls */}
      <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-5 lg:col-span-2">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div className="flex gap-2">
            <button
              onClick={() => sendInput('manual', throttle, brake)}
              className={`rounded-lg px-4 py-2 text-xs font-semibold ${
                mode === 'manual' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'
              }`}
            >
              MANUAL CAB
            </button>
            <button
              onClick={() => sendInput('ato', 0, 0)}
              className={`rounded-lg px-4 py-2 text-xs font-semibold ${
                mode === 'ato' ? 'bg-emerald-500 text-slate-950' : 'bg-slate-800 text-slate-300'
              }`}
            >
              ATO AUTO-PILOT (ECO)
            </button>
          </div>

          <button
            onClick={resetSession}
            className="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
          >
            Reset Run
          </button>
        </div>

        <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
          <div className="rounded-lg border border-slate-800 bg-[#070b14] p-4">
            <div className="mb-2 flex justify-between text-xs">
              <span className="font-semibold text-cyan-400">THROTTLE NOTCH</span>
              <span>{Math.round((frame?.active_throttle ?? throttle) * 100)}%</span>
            </div>
            <input
              type="range"
              min={0}
              max={100}
              disabled={mode === 'ato'}
              value={Math.round(throttle * 100)}
              onChange={(e) => sendInput('manual', Number(e.target.value) / 100, 0)}
              className="w-full accent-cyan-400"
            />
            <button
              disabled={mode === 'ato'}
              onClick={() => sendInput('manual', 0, 0)}
              className="mt-3 w-full rounded bg-slate-800 py-1.5 text-xs font-semibold text-lime-300 hover:bg-slate-700 disabled:opacity-40"
            >
              COAST (0% Throttle / 0% Brake)
            </button>
          </div>

          <div className="rounded-lg border border-slate-800 bg-[#070b14] p-4">
            <div className="mb-2 flex justify-between text-xs">
              <span className="font-semibold text-amber-400">SERVICE BRAKE</span>
              <span>{Math.round((frame?.active_brake ?? brake) * 100)}%</span>
            </div>
            <input
              type="range"
              min={0}
              max={100}
              disabled={mode === 'ato'}
              value={Math.round(brake * 100)}
              onChange={(e) => sendInput('manual', 0, Number(e.target.value) / 100)}
              className="w-full accent-amber-400"
            />
            <button
              onClick={() => sendInput('manual', 0, 1, true)}
              className="mt-3 w-full rounded bg-red-600 py-1.5 text-xs font-bold text-white hover:bg-red-500"
            >
              EMERGENCY STOP (EBI)
            </button>
          </div>
        </div>

        {/* Live Telemetry Readout */}
        <div className="mt-5 grid grid-cols-2 gap-3 text-xs sm:grid-cols-3 lg:grid-cols-6">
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
            <div className="text-xs font-bold text-slate-200">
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
    </div>
  );
};

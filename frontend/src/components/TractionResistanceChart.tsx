import React, { useMemo, useState } from 'react';
import {
  EnvironmentConfig,
  TelemetryPoint,
  TrainConsist,
} from '../types/railmotion';

interface Props {
  train: TrainConsist;
  environment: EnvironmentConfig;
  livePoint?: TelemetryPoint | null;
  defaultGradePermille: number;
  defaultCurveRadiusM: number;
  defaultInTunnel?: boolean;
}

// Mirror of backend Davis + Tunnel + Headwind + Curtius-Kniffler formulas for 60fps interactive probing
function weatherScale(cond: EnvironmentConfig['rail_condition']): number {
  if (cond === 'wet') return 0.72;
  if (cond === 'low_adhesion') return 0.45;
  return 1.0;
}

function curtiusKniffler(vKmh: number): number {
  return 7.5 / (Math.max(0, vKmh) + 44.0) + 0.161;
}

function adhesionLimitKgf(train: TrainConsist, vKmh: number, env: EnvironmentConfig): number {
  const tCon = train.locomotive.max_starting_te_kgf * train.num_locomotives;
  if (!env.use_curtius_kniffler && env.rail_condition === 'dry') return tCon;
  const loco = train.locomotive;
  const poweredRatio = loco.axles > 0 && loco.powered_axles > 0 ? loco.powered_axles / loco.axles : 1;
  const adhWeightKg = train.num_locomotives * loco.mass_ton * 1000 * poweredRatio;
  const psi0 = loco.adhesion_coeff_start || 0.33;
  const w = weatherScale(env.rail_condition);
  const mu = env.use_curtius_kniffler
    ? curtiusKniffler(vKmh) * (psi0 / curtiusKniffler(0)) * w
    : psi0 * w;
  return Math.min(tCon, mu * adhWeightKg);
}

function teAtKmh(train: TrainConsist, vKmh: number, env: EnvironmentConfig): { te: number; adh: number } {
  const tCon = train.locomotive.max_starting_te_kgf * train.num_locomotives;
  const kt = 270 * train.locomotive.transmission_eff * train.locomotive.engine_power_hp * train.num_locomotives;
  const raw = vKmh <= 0.1 ? tCon : Math.min(tCon, kt / vKmh);
  const adh = adhesionLimitKgf(train, vKmh, env);
  return { te: Math.min(raw, adh), adh };
}

function resistAtKmh(
  train: TrainConsist,
  vKmh: number,
  grade: number,
  curveR: number,
  inTunnel: boolean,
  headwindKmh: number
): number {
  const p = train.num_locomotives * train.locomotive.mass_ton;
  const q = train.num_wagons * train.wagon.mass_ton;
  const m = p + q;
  const nL = train.num_locomotives * train.locomotive.axles;
  const nW = train.num_wagons * train.wagon.axles;
  const wCurve = curveR > 0 ? 700 / curveR : 0;

  const q0 =
    p * train.locomotive.davis.a +
    q * train.wagon.davis.a +
    nL * train.locomotive.davis.b +
    nW * train.wagon.davis.b +
    m * (grade + wCurve);
  const q1 = p * train.locomotive.davis.c + q * train.wagon.davis.c;
  const q2 =
    train.num_locomotives * train.locomotive.davis.d * train.locomotive.davis.area_m2 +
    train.num_wagons * train.wagon.davis.d * train.wagon.davis.area_m2;
  const tunnelMult = inTunnel ? 1.8 : 1.0;
  const vRel = Math.max(0, vKmh + headwindKmh);
  return q0 + q1 * vKmh + tunnelMult * q2 * vRel * vRel;
}

export const TractionResistanceChart: React.FC<Props> = ({
  train,
  environment,
  livePoint,
  defaultGradePermille,
  defaultCurveRadiusM,
  defaultInTunnel = false,
}) => {
  const [syncLive, setSyncLive] = useState(true);
  const [manualGrade, setManualGrade] = useState(defaultGradePermille);
  const [manualTunnel, setManualTunnel] = useState(defaultInTunnel);

  const activeGrade = syncLive ? (livePoint?.grade_permille ?? defaultGradePermille) : manualGrade;
  const activeCurve = syncLive ? (livePoint?.curve_radius_m ?? defaultCurveRadiusM) : defaultCurveRadiusM;
  const activeTunnel = syncLive ? Boolean(livePoint?.in_tunnel ?? defaultInTunnel) : manualTunnel;

  const maxV = Math.max(100, train.locomotive.max_speed_kmh || 160);

  const { curves, vBal, canClimb, balForce } = useMemo(() => {
    const steps = 48;
    const pts: { v: number; te: number; adh: number; rr: number; rr0: number }[] = [];
    for (let i = 0; i <= steps; i++) {
      const v = (maxV * i) / steps;
      const { te, adh } = teAtKmh(train, v, environment);
      const rr = resistAtKmh(train, v, activeGrade, activeCurve, activeTunnel, environment.headwind_kmh);
      const rr0 = resistAtKmh(train, v, 0, 0, false, environment.headwind_kmh);
      pts.push({ v, te, adh, rr, rr0 });
    }

    // Solve instantaneous balancing speed via bisection on TE(v) - R_r(v) = 0
    const f = (v: number) =>
      teAtKmh(train, v, environment).te -
      resistAtKmh(train, v, activeGrade, activeCurve, activeTunnel, environment.headwind_kmh);

    if (f(0) < 0) {
      return { curves: pts, vBal: 0, canClimb: false, balForce: 0 };
    }
    let lo = 0;
    let hi = Math.max(maxV * 1.5, 300);
    while (f(hi) > 0 && hi < 2000) hi *= 1.5;
    for (let i = 0; i < 42; i++) {
      const mid = 0.5 * (lo + hi);
      if (f(mid) > 0) lo = mid;
      else hi = mid;
    }
    const vb = 0.5 * (lo + hi);
    const bf = resistAtKmh(train, vb, activeGrade, activeCurve, activeTunnel, environment.headwind_kmh);
    return { curves: pts, vBal: vb, canClimb: true, balForce: bf };
  }, [train, environment, activeGrade, activeCurve, activeTunnel, maxV]);

  const width = 480;
  const height = 240;
  const pad = { top: 20, right: 20, bottom: 32, left: 56 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  let maxForce = 10000;
  for (const p of curves) {
    if (p.te > maxForce) maxForce = p.te;
    if (p.adh > maxForce) maxForce = p.adh;
    if (p.rr > maxForce) maxForce = p.rr;
  }
  maxForce = Math.ceil(maxForce / 5000) * 5000;

  const xOf = (v: number) => pad.left + (Math.min(v, maxV) / maxV) * plotW;
  const yOf = (force: number) => pad.top + plotH - (Math.max(0, force) / maxForce) * plotH;

  const pathOf = (getter: (p: (typeof curves)[0]) => number) =>
    curves.map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(p.v).toFixed(1)},${yOf(getter(p)).toFixed(1)}`).join(' ');

  return (
    <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="font-semibold text-slate-200">
          TRACTION T<sub>E</sub>(v) vs RESISTANCE R<sub>r</sub>(v)
        </span>
        <div className="flex items-center gap-1.5">
          <button
            onClick={() => setSyncLive(true)}
            className={`rounded px-2 py-0.5 text-[10px] font-semibold ${
              syncLive ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-400'
            }`}
          >
            Live Sync
          </button>
          <button
            onClick={() => {
              setManualGrade(Number(activeGrade.toFixed(1)));
              setManualTunnel(activeTunnel);
              setSyncLive(false);
            }}
            className={`rounded px-2 py-0.5 text-[10px] font-semibold ${
              !syncLive ? 'bg-amber-500 text-slate-950' : 'bg-slate-800 text-slate-400'
            }`}
          >
            Probe Grade
          </button>
          <span className="rounded bg-cyan-950/70 px-2 py-0.5 text-[11px] font-medium text-cyan-300">
            V<sub>bal</sub> ({activeGrade >= 0 ? `+${activeGrade.toFixed(1)}` : activeGrade.toFixed(1)}‰):{' '}
            {canClimb ? `${vBal.toFixed(1)} km/h` : 'STALLED'}
          </span>
        </div>
      </div>

      {/* Independent grade probe slider when in Manual mode */}
      {!syncLive && (
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2 rounded-lg bg-[#070b14] px-3 py-1.5 text-[11px]">
          <div className="flex items-center gap-2">
            <span className="text-slate-400">Grade:</span>
            <input
              type="range"
              min={-30}
              max={35}
              step={1}
              value={manualGrade}
              onChange={(e) => setManualGrade(Number(e.target.value))}
              className="w-32 accent-amber-400"
            />
            <span className="w-12 font-semibold text-amber-300">
              {manualGrade >= 0 ? `+${manualGrade}` : manualGrade}‰
            </span>
          </div>
          <label className="flex items-center gap-1 text-slate-300">
            <input
              type="checkbox"
              checked={manualTunnel}
              onChange={(e) => setManualTunnel(e.target.checked)}
            />
            Tunnel (1.8× q₂)
          </label>
        </div>
      )}

      <svg viewBox={`0 0 ${width} ${height}`} className="w-full select-none">
        {[0, 0.25, 0.5, 0.75, 1].map((f) => {
          const val = Math.round(maxForce * f);
          const y = yOf(val);
          return (
            <g key={f}>
              <line x1={pad.left} y1={y} x2={width - pad.right} y2={y} stroke="#1e293b" strokeDasharray="3,3" />
              <text x={pad.left - 6} y={y + 4} textAnchor="end" fill="#64748b" fontSize="10">
                {(val / 1000).toFixed(0)}t
              </text>
            </g>
          );
        })}

        <path d={pathOf((p) => p.te)} fill="none" stroke="#22d3ee" strokeWidth="2.4" />
        <path
          d={pathOf((p) => p.adh)}
          fill="none"
          stroke="#fb7185"
          strokeWidth="1.4"
          strokeDasharray="4,3"
          opacity={0.8}
        />
        <path d={pathOf((p) => p.rr)} fill="none" stroke="#f59e0b" strokeWidth="2.2" />
        <path d={pathOf((p) => p.rr0)} fill="none" stroke="#64748b" strokeWidth="1.3" strokeDasharray="4,3" />

        {/* Balancing speed equilibrium dot */}
        {canClimb && vBal <= maxV && (
          <g>
            <line
              x1={xOf(vBal)}
              y1={yOf(balForce)}
              x2={xOf(vBal)}
              y2={height - pad.bottom}
              stroke="#10b981"
              strokeDasharray="3,3"
            />
            <circle cx={xOf(vBal)} cy={yOf(balForce)} r={5} fill="#10b981" stroke="#070b14" strokeWidth={1.8} />
          </g>
        )}

        {/* Live operating point (v_now, TE_now) synced from animation or chart hover */}
        {syncLive && livePoint && (
          <g>
            <circle
              cx={xOf(livePoint.speed_kmh)}
              cy={yOf(livePoint.tractive_effort_kgf)}
              r={5.5}
              fill="#facc15"
              stroke="#070b14"
              strokeWidth={1.8}
            />
          </g>
        )}

        {[0, 0.25, 0.5, 0.75, 1].map((f) => {
          const v = Math.round(maxV * f);
          return (
            <text key={f} x={xOf(v)} y={height - 10} textAnchor="middle" fill="#64748b" fontSize="10">
              {v} km/h
            </text>
          );
        })}
      </svg>

      <div className="mt-1 flex flex-wrap justify-center gap-3 text-[11px] text-slate-400">
        <span className="flex items-center gap-1"><i className="h-2 w-3 bg-[#22d3ee]" /> T_E(v)</span>
        <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t-2 border-dashed border-rose-400" /> μ(v) Limit</span>
        <span className="flex items-center gap-1">
          <i className="h-2 w-3 bg-[#f59e0b]" /> R_r({activeGrade.toFixed(1)}‰{activeTunnel ? ', T' : ''})
        </span>
        {syncLive && livePoint && (
          <span className="flex items-center gap-1 text-yellow-300">
            <i className="h-2 w-2 rounded-full bg-yellow-400" /> Operating Pt ({livePoint.speed_kmh.toFixed(0)} km/h)
          </span>
        )}
      </div>
    </div>
  );
};

import React from 'react';
import { BalancingSpeedResult, ForceSpeedPoint } from '../types/railmotion';

interface Props {
  points: ForceSpeedPoint[];
  balancing: BalancingSpeedResult;
  gradePermille: number;
}

export const TractionResistanceChart: React.FC<Props> = ({ points, balancing, gradePermille }) => {
  const width = 480;
  const height = 240;
  const pad = { top: 20, right: 20, bottom: 32, left: 56 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const maxV = points[points.length - 1]?.speed_kmh || 160;
  let maxForce = 10000;
  for (const p of points) {
    if (p.tractive_effort_kgf > maxForce) maxForce = p.tractive_effort_kgf;
    if ((p.adhesion_limit_kgf ?? 0) > maxForce) maxForce = p.adhesion_limit_kgf ?? 0;
    if (p.resistance_kgf > maxForce) maxForce = p.resistance_kgf;
  }
  maxForce = Math.ceil(maxForce / 5000) * 5000;
  const hasAdhesionCurve = points.some((p) => (p.adhesion_limit_kgf ?? 0) > 0);

  const xOf = (v: number) => pad.left + (v / maxV) * plotW;
  const yOf = (f: number) => pad.top + plotH - (Math.max(0, f) / maxForce) * plotH;

  const pathOf = (getter: (p: ForceSpeedPoint) => number) =>
    points.map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(p.speed_kmh).toFixed(1)},${yOf(getter(p)).toFixed(1)}`).join(' ');

  // Compute balancing speed force coordinate
  const balPoint = points.reduce((best, curr) =>
    Math.abs(curr.speed_kmh - balancing.balancing_speed_kmh) <
    Math.abs(best.speed_kmh - balancing.balancing_speed_kmh)
      ? curr
      : best
  , points[0]);

  return (
    <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3">
      <div className="mb-2 flex items-center justify-between text-xs">
        <span className="font-semibold text-slate-200">
          TRACTION T<sub>E</sub>(v) vs DAVIS RESISTANCE R<sub>r</sub>(v)
        </span>
        <span className="rounded bg-cyan-950/60 px-2 py-0.5 text-[11px] font-medium text-cyan-300">
          V<sub>bal</sub> ({gradePermille}‰): {balancing.can_climb ? `${balancing.balancing_speed_kmh.toFixed(1)} km/h` : 'STALLED'}
        </span>
      </div>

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

        <path d={pathOf((p) => p.tractive_effort_kgf)} fill="none" stroke="#22d3ee" strokeWidth="2.4" />
        {hasAdhesionCurve && (
          <path
            d={pathOf((p) => p.adhesion_limit_kgf ?? 0)}
            fill="none"
            stroke="#fb7185"
            strokeWidth="1.5"
            strokeDasharray="4,3"
            opacity={0.85}
          />
        )}
        <path d={pathOf((p) => p.resistance_kgf)} fill="none" stroke="#f59e0b" strokeWidth="2.2" />
        <path d={pathOf((p) => p.level_resist_kgf)} fill="none" stroke="#64748b" strokeWidth="1.4" strokeDasharray="4,3" />

        {balancing.can_climb && balPoint && (
          <g>
            <line
              x1={xOf(balancing.balancing_speed_kmh)}
              y1={yOf(balPoint.resistance_kgf)}
              x2={xOf(balancing.balancing_speed_kmh)}
              y2={height - pad.bottom}
              stroke="#10b981"
              strokeDasharray="3,3"
            />
            <circle
              cx={xOf(balancing.balancing_speed_kmh)}
              cy={yOf(balPoint.resistance_kgf)}
              r={5}
              fill="#10b981"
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

      <div className="mt-1 flex flex-wrap justify-center gap-4 text-[11px] text-slate-400">
        <span className="flex items-center gap-1"><i className="h-2 w-3 bg-[#22d3ee]" /> T_E(v)</span>
        {hasAdhesionCurve && (
          <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t-2 border-dashed border-rose-400" /> Adhesion μ(v)</span>
        )}
        <span className="flex items-center gap-1"><i className="h-2 w-3 bg-[#f59e0b]" /> R_r(v, {gradePermille}‰)</span>
        <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t border-dashed border-slate-400" /> Level R_r(v, 0‰)</span>
      </div>
    </div>
  );
};
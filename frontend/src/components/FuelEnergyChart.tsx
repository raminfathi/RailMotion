import React from 'react';
import { PropulsionType, TelemetryPoint } from '../types/railmotion';

interface Props {
  flatOutPoints: TelemetryPoint[];
  ecoPoints: TelemetryPoint[];
  propulsion: PropulsionType;
  totalLengthM: number;
}

export const FuelEnergyChart: React.FC<Props> = ({
  flatOutPoints,
  ecoPoints,
  propulsion,
  totalLengthM,
}) => {
  const width = 480;
  const height = 240;
  const pad = { top: 20, right: 20, bottom: 32, left: 56 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const isDiesel = propulsion === 'diesel_electric';
  const getter = (p: TelemetryPoint) => (isDiesel ? p.cum_fuel_liters : p.cum_energy_kwh);

  let maxY = 10;
  for (const p of flatOutPoints) if (getter(p) > maxY) maxY = getter(p);
  for (const p of ecoPoints) if (getter(p) > maxY) maxY = getter(p);
  maxY = Math.ceil(maxY * 1.1);

  const xOf = (m: number) => pad.left + (m / Math.max(1, totalLengthM)) * plotW;
  const yOf = (val: number) => pad.top + plotH - (Math.max(0, val) / maxY) * plotH;

  const pathOf = (pts: TelemetryPoint[]) =>
    pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(p.position_m).toFixed(1)},${yOf(getter(p)).toFixed(1)}`).join(' ');

  return (
    <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3">
      <div className="mb-2 flex items-center justify-between text-xs">
        <span className="font-semibold text-slate-200">
          {isDiesel ? 'CUMULATIVE DIESEL CONSUMPTION (LITERS)' : 'CUMULATIVE NET ELECTRIC ENERGY (kWh)'}
        </span>
        <span className="text-[11px] text-emerald-400">Flat-Out vs ATO Eco-Driving</span>
      </div>

      <svg viewBox={`0 0 ${width} ${height}`} className="w-full select-none">
        {[0, 0.25, 0.5, 0.75, 1].map((f) => {
          const val = Math.round(maxY * f);
          const y = yOf(val);
          return (
            <g key={f}>
              <line x1={pad.left} y1={y} x2={width - pad.right} y2={y} stroke="#1e293b" strokeDasharray="3,3" />
              <text x={pad.left - 6} y={y + 4} textAnchor="end" fill="#64748b" fontSize="10">
                {val}
              </text>
            </g>
          );
        })}

        <path d={pathOf(flatOutPoints)} fill="none" stroke="#f59e0b" strokeWidth="2" strokeDasharray="5,3" />
        <path d={pathOf(ecoPoints)} fill="none" stroke="#10b981" strokeWidth="2.5" />

        {[0, 0.25, 0.5, 0.75, 1].map((f) => {
          const m = totalLengthM * f;
          return (
            <text key={f} x={xOf(m)} y={height - 10} textAnchor="middle" fill="#64748b" fontSize="10">
              {(m / 1000).toFixed(1)} km
            </text>
          );
        })}
      </svg>

      <div className="mt-1 flex justify-center gap-4 text-[11px] text-slate-400">
        <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t-2 border-dashed border-amber-400" /> Flat-Out</span>
        <span className="flex items-center gap-1"><i className="h-2 w-3 bg-emerald-500" /> ATO Eco-Driving</span>
      </div>
    </div>
  );
};
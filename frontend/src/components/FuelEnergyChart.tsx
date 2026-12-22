import React, { useState } from 'react';
import { PropulsionType, TelemetryPoint } from '../types/railmotion';

interface Props {
  flatOutPoints: TelemetryPoint[];
  ecoPoints: TelemetryPoint[];
  propulsion: PropulsionType;
  totalLengthM: number;
  currentTrainPosM?: number;
}

type ChartMode = 'cumulative' | 'rate' | 'thermal';

export const FuelEnergyChart: React.FC<Props> = ({
  flatOutPoints,
  ecoPoints,
  propulsion,
  totalLengthM,
  currentTrainPosM = 0,
}) => {
  const [mode, setMode] = useState<ChartMode>('cumulative');

  const width = 480;
  const height = 240;
  const pad = { top: 20, right: 20, bottom: 32, left: 56 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const isDiesel = propulsion === 'diesel_electric';

  // Compute y-range & paths according to active mode
  let yMin = 0;
  let yMax = 10;
  let unit = isDiesel ? 'L' : 'kWh';
  let title = isDiesel ? 'CUMULATIVE DIESEL CONSUMPTION (L)' : 'CUMULATIVE ELECTRIC ENERGY & REGEN (kWh)';

  const getterFlat = (p: TelemetryPoint): number => {
    if (mode === 'thermal') return p.brake_temp_c ?? 20;
    if (mode === 'rate') return isDiesel ? p.fuel_rate_lph : p.power_wheel_kw;
    return isDiesel ? p.cum_fuel_liters : p.cum_energy_kwh;
  };

  const getterEco = getterFlat;

  if (mode === 'rate') {
    unit = isDiesel ? 'L/h' : 'kW';
    title = isDiesel ? 'INSTANTANEOUS FUEL FLOW (L/h) & SPECIFIC L/km' : 'INSTANTANEOUS WHEEL TRACTION POWER (kW)';
  } else if (mode === 'thermal') {
    unit = '°C';
    title = 'PNEUMATIC BRAKE DISC / SHOE TEMPERATURE (°C)';
  }

  for (const p of flatOutPoints) {
    const v = getterFlat(p);
    if (v > yMax) yMax = v;
    if (v < yMin) yMin = v;
    if (!isDiesel && mode === 'cumulative') {
      const gross = p.cum_energy_kwh + p.cum_regen_kwh;
      if (gross > yMax) yMax = gross;
    }
  }
  for (const p of ecoPoints) {
    const v = getterEco(p);
    if (v > yMax) yMax = v;
    if (v < yMin) yMin = v;
    if (!isDiesel && mode === 'cumulative') {
      const gross = p.cum_energy_kwh + p.cum_regen_kwh;
      if (gross > yMax) yMax = gross;
    }
  }
  if (mode === 'thermal') {
    yMax = Math.max(120, Math.ceil((yMax * 1.1) / 50) * 50);
    yMin = 0;
  } else {
    yMax = Math.ceil(yMax * 1.12);
    if (yMin < 0) yMin = Math.floor(yMin * 1.1);
  }

  const xOf = (m: number) => pad.left + (m / Math.max(1, totalLengthM)) * plotW;
  const yOf = (val: number) =>
    pad.top + plotH - ((val - yMin) / Math.max(1e-6, yMax - yMin)) * plotH;

  const pathOf = (pts: TelemetryPoint[], fn: (p: TelemetryPoint) => number) =>
    pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(p.position_m).toFixed(1)},${yOf(fn(p)).toFixed(1)}`).join(' ');

  // Compute average L/km for diesel rate legend
  const lastEco = ecoPoints[ecoPoints.length - 1];
  const avgLPerKm =
    isDiesel && totalLengthM > 0 && lastEco ? lastEco.cum_fuel_liters / (totalLengthM / 1000) : 0;

  return (
    <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="font-semibold text-slate-200">{title}</span>
        <div className="flex overflow-hidden rounded border border-slate-700 bg-[#070b14] text-[10px]">
          <button
            onClick={() => setMode('cumulative')}
            className={`px-2 py-0.5 font-semibold ${
              mode === 'cumulative' ? 'bg-emerald-500 text-slate-950' : 'text-slate-400'
            }`}
          >
            {isDiesel ? 'Cumulative' : 'Net + Regen'}
          </button>
          <button
            onClick={() => setMode('rate')}
            className={`px-2 py-0.5 font-semibold ${
              mode === 'rate' ? 'bg-cyan-500 text-slate-950' : 'text-slate-400'
            }`}
          >
            {isDiesel ? 'Rate (L/h)' : 'Power (kW)'}
          </button>
          <button
            onClick={() => setMode('thermal')}
            className={`px-2 py-0.5 font-semibold ${
              mode === 'thermal' ? 'bg-amber-500 text-slate-950' : 'text-slate-400'
            }`}
          >
            Brake °C
          </button>
        </div>
      </div>

      <svg viewBox={`0 0 ${width} ${height}`} className="w-full select-none">
        {[0, 0.25, 0.5, 0.75, 1].map((f) => {
          const val = yMin + (yMax - yMin) * f;
          const y = yOf(val);
          return (
            <g key={f}>
              <line x1={pad.left} y1={y} x2={width - pad.right} y2={y} stroke="#1e293b" strokeDasharray="3,3" />
              <text x={pad.left - 6} y={y + 4} textAnchor="end" fill="#64748b" fontSize="10">
                {Math.round(val)}
              </text>
            </g>
          );
        })}

        {/* Thermal warning threshold line (350°C) */}
        {mode === 'thermal' && yMax >= 350 && (
          <g>
            <line
              x1={pad.left}
              y1={yOf(350)}
              x2={width - pad.right}
              y2={yOf(350)}
              stroke="#ef4444"
              strokeDasharray="4,3"
              opacity={0.85}
            />
            <text x={width - pad.right - 4} y={yOf(350) - 4} textAnchor="end" fill="#f87171" fontSize="9">
              Thermal Limit 350°C
            </text>
          </g>
        )}

        {/* Electric EMU Gross + Separate Regen curves in cumulative mode */}
        {!isDiesel && mode === 'cumulative' && (
          <>
            <path
              d={pathOf(ecoPoints, (p) => p.cum_energy_kwh + p.cum_regen_kwh)}
              fill="none"
              stroke="#38bdf8"
              strokeWidth="1.5"
              strokeDasharray="3,3"
              opacity={0.75}
            />
            <path
              d={pathOf(ecoPoints, (p) => p.cum_regen_kwh)}
              fill="none"
              stroke="#a3e635"
              strokeWidth="2.0"
            />
          </>
        )}

        {/* Flat-out vs Eco */}
        <path
          d={pathOf(flatOutPoints, getterFlat)}
          fill="none"
          stroke={mode === 'thermal' ? '#f97316' : '#f59e0b'}
          strokeWidth="1.8"
          strokeDasharray="5,3"
          opacity={0.85}
        />
        <path
          d={pathOf(ecoPoints, getterEco)}
          fill="none"
          stroke={mode === 'thermal' ? '#ef4444' : mode === 'rate' ? '#22d3ee' : '#10b981'}
          strokeWidth="2.4"
        />

        {/* Live position cursor */}
        {currentTrainPosM > 0 && (
          <line
            x1={xOf(currentTrainPosM)}
            y1={pad.top}
            x2={xOf(currentTrainPosM)}
            y2={height - pad.bottom}
            stroke="#22d3ee"
            strokeWidth="1"
            strokeDasharray="3,3"
            opacity={0.7}
          />
        )}

        {[0, 0.25, 0.5, 0.75, 1].map((f) => {
          const m = totalLengthM * f;
          return (
            <text key={f} x={xOf(m)} y={height - 10} textAnchor="middle" fill="#64748b" fontSize="10">
              {(m / 1000).toFixed(1)} km
            </text>
          );
        })}
      </svg>

      <div className="mt-1 flex flex-wrap justify-center gap-3 text-[11px] text-slate-400">
        {mode === 'cumulative' && (
          <>
            <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t-2 border-dashed border-amber-400" /> Flat-Out ({unit})</span>
            <span className="flex items-center gap-1"><i className="h-2 w-3 bg-emerald-500" /> ATO Eco ({unit})</span>
            {!isDiesel && (
              <>
                <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t border-dashed border-sky-400" /> Gross Draw</span>
                <span className="flex items-center gap-1 text-lime-300"><i className="h-2 w-3 bg-lime-400" /> Regen Recovered</span>
              </>
            )}
          </>
        )}
        {mode === 'rate' && (
          <>
            <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t-2 border-dashed border-amber-400" /> Flat-Out ({unit})</span>
            <span className="flex items-center gap-1"><i className="h-2 w-3 bg-cyan-400" /> ATO Eco ({unit})</span>
            {isDiesel && <span className="text-emerald-300">Avg: {avgLPerKm.toFixed(2)} L/km</span>}
          </>
        )}
        {mode === 'thermal' && (
          <>
            <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t-2 border-dashed border-orange-400" /> Flat-Out Temp</span>
            <span className="flex items-center gap-1"><i className="h-2 w-3 bg-red-500" /> Eco Brake Temp (°C)</span>
          </>
        )}
      </div>
    </div>
  );
};

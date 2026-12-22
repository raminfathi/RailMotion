import React, { useState } from 'react';
import { Sparkles } from 'lucide-react';
import { CoastZone, LegSpeedCap, ParetoPoint, PropulsionType } from '../types/railmotion';

interface Props {
  pareto: ParetoPoint[];
  propulsion: PropulsionType;
  activeSlackPct: number;
  coastZones: CoastZone[];
  cruiseCaps?: LegSpeedCap[];
  onSelectSlackPct: (slackPct: number) => void;
}

export const ParetoFrontierChart: React.FC<Props> = ({
  pareto,
  propulsion,
  activeSlackPct,
  coastZones,
  cruiseCaps,
  onSelectSlackPct,
}) => {
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);
  const safeCoastZones = coastZones ?? [];
  const safeCruiseCaps = cruiseCaps ?? [];
  if (!pareto || pareto.length < 2) return null;

  const isDiesel = propulsion === 'diesel_electric';
  const unit = isDiesel ? 'L' : 'kWh';
  const costOf = (p: ParetoPoint) => (isDiesel ? p.fuel_liters : p.net_energy_kwh);
  const savedPctOf = (p: ParetoPoint) => (isDiesel ? p.fuel_saved_pct : p.energy_saved_pct);

  const width = 960;
  const height = 210;
  const pad = { top: 24, right: 30, bottom: 34, left: 64 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const maxX = Math.max(15, ...pareto.map((p) => p.time_added_pct));
  const costs = pareto.map(costOf);
  const maxCost = Math.max(...costs);
  const minCost = Math.min(...costs);
  const spanY = Math.max(1, maxCost - minCost);
  const yMin = Math.max(0, minCost - spanY * 0.18);
  const yMax = maxCost + spanY * 0.12;

  const xOf = (pct: number) => pad.left + (pct / Math.max(1, maxX)) * plotW;
  const yOf = (val: number) => pad.top + plotH - ((val - yMin) / Math.max(1e-6, yMax - yMin)) * plotH;

  const linePath = pareto
    .map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(p.time_added_pct).toFixed(1)},${yOf(costOf(p)).toFixed(1)}`)
    .join(' ');

  const flatCostY = yOf(costOf(pareto[0]));
  const savingsAreaPath = [
    `M${xOf(pareto[0].time_added_pct).toFixed(1)},${flatCostY.toFixed(1)}`,
    ...pareto.map((p) => `L${xOf(p.time_added_pct).toFixed(1)},${yOf(costOf(p)).toFixed(1)}`),
    `L${xOf(pareto[pareto.length - 1].time_added_pct).toFixed(1)},${flatCostY.toFixed(1)}`,
    'Z',
  ].join(' ');

  const kneePt = pareto.find((p) => p.is_knee_point);
  const hoverPt = hoveredIdx !== null ? pareto[hoveredIdx] : null;

  return (
    <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex items-center gap-2">
          <Sparkles className="h-4 w-4 text-emerald-400" />
          <span className="font-semibold tracking-wide text-slate-100">
            PONTRYAGIN ATO PARETO FRONTIER — TRIP TIME SLACK vs {isDiesel ? 'DIESEL FUEL' : 'NET ELECTRIC ENERGY'}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-[11px]">
          {kneePt && (
            <button
              onClick={() => onSelectSlackPct(Math.max(1, Math.round(kneePt.time_slack_target_pct)))}
              className="rounded-md border border-emerald-600/70 bg-emerald-950/50 px-2.5 py-0.5 font-semibold text-emerald-300 hover:bg-emerald-900/60"
            >
              ★ Knee Point: +{kneePt.time_added_pct.toFixed(1)}% time → -{savedPctOf(kneePt).toFixed(1)}%{' '}
              {isDiesel ? 'fuel' : 'energy'} (Click to Apply)
            </button>
          )}
          <span className="text-slate-400">Click any point to load strategy</span>
        </div>
      </div>

      <svg viewBox={`0 0 ${width} ${height}`} className="w-full select-none">
        <defs>
          <linearGradient id="paretoSaveFill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#10b981" stopOpacity="0.25" />
            <stop offset="100%" stopColor="#10b981" stopOpacity="0.03" />
          </linearGradient>
        </defs>

        {/* Horizontal grid */}
        {[0, 0.25, 0.5, 0.75, 1].map((f) => {
          const val = yMin + (yMax - yMin) * f;
          const y = yOf(val);
          return (
            <g key={`py-${f}`}>
              <line x1={pad.left} y1={y} x2={width - pad.right} y2={y} stroke="#1e293b" strokeDasharray="3,3" />
              <text x={pad.left - 8} y={y + 4} textAnchor="end" fill="#64748b" fontSize="10">
                {val.toFixed(0)} {unit}
              </text>
            </g>
          );
        })}

        {/* Vertical grid */}
        {[0, 3, 6, 9, 12, 15].map((pct) => {
          const x = xOf(pct);
          return (
            <g key={`px-${pct}`}>
              <line x1={x} y1={pad.top} x2={x} y2={height - pad.bottom} stroke="#1e293b" strokeDasharray="3,3" />
              <text x={x} y={height - 14} textAnchor="middle" fill="#64748b" fontSize="10">
                +{pct}%
              </text>
            </g>
          );
        })}

        {/* Flat-out reference line */}
        <line
          x1={pad.left}
          y1={flatCostY}
          x2={width - pad.right}
          y2={flatCostY}
          stroke="#f59e0b"
          strokeDasharray="4,4"
          opacity={0.55}
        />

        {/* Shaded savings area & Pareto curve */}
        <path d={savingsAreaPath} fill="url(#paretoSaveFill)" />
        <path d={linePath} fill="none" stroke="#10b981" strokeWidth="2.4" />

        {/* Interactive Pareto Points */}
        {pareto.map((pt, idx) => {
          const cx = xOf(pt.time_added_pct);
          const cy = yOf(costOf(pt));
          const isSelected = Math.abs(pt.time_slack_target_pct - activeSlackPct) < 0.6;
          const isKnee = Boolean(pt.is_knee_point);
          const isZero = idx === 0;

          return (
            <g
              key={`pt-${idx}`}
              className="cursor-pointer"
              onMouseEnter={() => setHoveredIdx(idx)}
              onMouseLeave={() => setHoveredIdx(null)}
              onClick={() => {
                if (pt.time_slack_target_pct >= 1) {
                  onSelectSlackPct(Math.round(pt.time_slack_target_pct));
                }
              }}
            >
              {isKnee && (
                <circle cx={cx} cy={cy} r={10} fill="#10b981" fillOpacity={0.2} stroke="#10b981" strokeWidth={1.2} />
              )}
              <circle
                cx={cx}
                cy={cy}
                r={isSelected ? 6.5 : isKnee ? 6 : 4.5}
                fill={isSelected ? '#22d3ee' : isKnee ? '#10b981' : isZero ? '#f59e0b' : '#34d399'}
                stroke="#070b14"
                strokeWidth={1.8}
              />
              {isKnee && (
                <text x={cx + 10} y={cy - 8} fill="#34d399" fontSize="10" fontWeight="bold">
                  KNEE (-{savedPctOf(pt).toFixed(1)}%)
                </text>
              )}
            </g>
          );
        })}

        {/* Hover readout */}
        {hoverPt && (
          <g>
            <rect
              x={Math.min(width - 235, xOf(hoverPt.time_added_pct) + 10)}
              y={pad.top + 4}
              width={220}
              height={46}
              rx={6}
              fill="#070b14"
              stroke="#334155"
              opacity={0.95}
            />
            <text
              x={Math.min(width - 227, xOf(hoverPt.time_added_pct) + 18)}
              y={pad.top + 20}
              fill="#e2e8f0"
              fontSize="10"
              fontWeight="bold"
            >
              Slack +{hoverPt.time_added_pct.toFixed(1)}% (+{hoverPt.time_added_s.toFixed(0)}s)
            </text>
            <text
              x={Math.min(width - 227, xOf(hoverPt.time_added_pct) + 18)}
              y={pad.top + 36}
              fill="#34d399"
              fontSize="10"
            >
              {costOf(hoverPt).toFixed(1)} {unit} (-{savedPctOf(hoverPt).toFixed(1)}%) | -{hoverPt.co2_saved_kg.toFixed(0)} kg CO₂
            </text>
          </g>
        )}

        <text x={width / 2} y={height - 2} textAnchor="middle" fill="#94a3b8" fontSize="10">
          Allowed Trip Time Increase vs Flat-Out (%)
        </text>
      </svg>

      {/* Active Pontryagin Strategy Badges (Cruise Caps + Coasting Zones) */}
      <div className="mt-2 flex flex-wrap items-center gap-2 border-t border-slate-800/80 pt-2 text-[11px]">
        <span className="font-semibold text-slate-400">ACTIVE ECO STRATEGY:</span>
        {safeCruiseCaps.length === 0 && safeCoastZones.length === 0 && (
          <span className="text-slate-500">Flat-Out (No cruise cap or coasting)</span>
        )}
        {safeCruiseCaps.map((cap, idx) => (
          <span
            key={`cap-${idx}`}
            className="rounded border border-cyan-800/70 bg-cyan-950/40 px-2 py-0.5 text-cyan-300"
          >
            Cruise Cap {(cap.start_m / 1000).toFixed(1)}–{(cap.end_m / 1000).toFixed(1)} km: ≤{cap.max_speed_kmh} km/h
          </span>
        ))}
        {safeCoastZones.map((cz, idx) => (
          <span
            key={`cz-${idx}`}
            className={`rounded border px-2 py-0.5 ${
              cz.reason === 'crest'
                ? 'border-amber-700/70 bg-amber-950/40 text-amber-300'
                : 'border-lime-700/70 bg-lime-950/40 text-lime-300'
            }`}
          >
            {cz.reason === 'crest' ? 'Crest Coast' : 'Approach Coast'} {(cz.start_m / 1000).toFixed(1)}–
            {(cz.end_m / 1000).toFixed(1)} km
          </span>
        ))}
      </div>
    </div>
  );
};

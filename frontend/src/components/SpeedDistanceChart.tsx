import React, { useMemo, useState } from 'react';
import {
  ATPCurvePoint,
  DrivingRegime,
  StationStop,
  TelemetryPoint,
} from '../types/railmotion';

interface Props {
  flatOutPoints: TelemetryPoint[];
  ecoPoints: TelemetryPoint[];
  atpCurves: ATPCurvePoint[];
  stations: StationStop[];
  totalLengthM: number;
  currentTrainPosM: number;
  currentTrainSpeedKmh: number;
  showATP: boolean;
  showFlatOut: boolean;
}

const REGIME_COLORS: Record<DrivingRegime, string> = {
  accel_adhesion: '#22d3ee', // Cyan
  accel_power: '#3b82f6',    // Blue
  cruise: '#10b981',         // Emerald
  coast: '#a3e635',          // Lime (Eco Coasting)
  service_brake: '#f59e0b',  // Amber
  emergency_brake: '#ef4444',// Red
  dwell: '#64748b',          // Slate
};

export const SpeedDistanceChart: React.FC<Props> = ({
  flatOutPoints,
  ecoPoints,
  atpCurves,
  stations,
  totalLengthM,
  currentTrainPosM,
  currentTrainSpeedKmh,
  showATP,
  showFlatOut,
}) => {
  const [hoverM, setHoverM] = useState<number | null>(null);

  const width = 960;
  const height = 270;
  const pad = { top: 20, right: 24, bottom: 28, left: 48 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const maxSpeed = useMemo(() => {
    let m = 100;
    for (const c of atpCurves) if (c.ebi_kmh > m) m = c.ebi_kmh;
    for (const p of flatOutPoints) if (p.speed_kmh > m) m = p.speed_kmh;
    return Math.ceil(m / 20) * 20;
  }, [atpCurves, flatOutPoints]);

  const xOf = (m: number) => pad.left + (m / Math.max(1, totalLengthM)) * plotW;
  const yOf = (kmh: number) => pad.top + plotH - (kmh / maxSpeed) * plotH;

  // Build polyline path strings for ATP and Flat-Out
  const buildPath = (pts: { x: number; y: number }[]) =>
    pts.map((p, idx) => `${idx === 0 ? 'M' : 'L'}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');

  const ebiPath = useMemo(
    () => buildPath(atpCurves.map((c) => ({ x: xOf(c.position_m), y: yOf(c.ebi_kmh) }))),
    [atpCurves, totalLengthM, maxSpeed]
  );
  const sbiPath = useMemo(
    () => buildPath(atpCurves.map((c) => ({ x: xOf(c.position_m), y: yOf(c.sbi_kmh) }))),
    [atpCurves, totalLengthM, maxSpeed]
  );
  const permPath = useMemo(
    () => buildPath(atpCurves.map((c) => ({ x: xOf(c.position_m), y: yOf(c.permitted_kmh) }))),
    [atpCurves, totalLengthM, maxSpeed]
  );
  const flatPath = useMemo(
    () => buildPath(flatOutPoints.map((p) => ({ x: xOf(p.position_m), y: yOf(p.speed_kmh) }))),
    [flatOutPoints, totalLengthM, maxSpeed]
  );

  // Group contiguous Eco points by driving regime for multi-colored path segments
  const ecoSegments = useMemo(() => {
    const segs: { regime: DrivingRegime; d: string }[] = [];
    if (ecoPoints.length < 2) return segs;
    let currRegime = ecoPoints[0].regime;
    let currPts: { x: number; y: number }[] = [
      { x: xOf(ecoPoints[0].position_m), y: yOf(ecoPoints[0].speed_kmh) },
    ];
    for (let i = 1; i < ecoPoints.length; i++) {
      const pt = ecoPoints[i];
      const xy = { x: xOf(pt.position_m), y: yOf(pt.speed_kmh) };
      currPts.push(xy);
      if (pt.regime !== currRegime || i === ecoPoints.length - 1) {
        segs.push({ regime: currRegime, d: buildPath(currPts) });
        currRegime = pt.regime;
        currPts = [xy];
      }
    }
    return segs;
  }, [ecoPoints, totalLengthM, maxSpeed]);

  const hoveredPoint = useMemo(() => {
    if (hoverM === null || ecoPoints.length === 0) return null;
    let best = ecoPoints[0];
    let bestDiff = Math.abs(best.position_m - hoverM);
    for (const pt of ecoPoints) {
      const d = Math.abs(pt.position_m - hoverM);
      if (d < bestDiff) {
        bestDiff = d;
        best = pt;
      }
    }
    return best;
  }, [hoverM, ecoPoints]);

  const handleMouseMove = (e: React.MouseEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = ((e.clientX - rect.left) / rect.width) * width;
    const posM = ((relX - pad.left) / plotW) * totalLengthM;
    if (posM >= 0 && posM <= totalLengthM) setHoverM(posM);
    else setHoverM(null);
  };

  return (
    <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="font-semibold tracking-wide text-slate-200">
          SPEED–DISTANCE PROFILE &amp; ETCS/ATP SUPERVISION
        </span>
        <div className="flex flex-wrap items-center gap-3 text-[11px] text-slate-300">
          <span className="flex items-center gap-1"><i className="h-2 w-3 rounded-sm bg-[#22d3ee]" /> Adhesion Accel</span>
          <span className="flex items-center gap-1"><i className="h-2 w-3 rounded-sm bg-[#3b82f6]" /> Power Accel</span>
          <span className="flex items-center gap-1"><i className="h-2 w-3 rounded-sm bg-[#10b981]" /> Cruise</span>
          <span className="flex items-center gap-1"><i className="h-2 w-3 rounded-sm bg-[#a3e635]" /> Coast (ATO)</span>
          <span className="flex items-center gap-1"><i className="h-2 w-3 rounded-sm bg-[#f59e0b]" /> Brake</span>
          {showFlatOut && <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t border-dashed border-slate-400" /> Flat-Out</span>}
          {showATP && <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t-2 border-red-500" /> EBI / SBI</span>}
        </div>
      </div>

      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="w-full select-none"
        onMouseMove={handleMouseMove}
        onMouseLeave={() => setHoverM(null)}
      >
        {/* Y-Axis grid lines */}
        {[0, 0.25, 0.5, 0.75, 1].map((f) => {
          const v = Math.round(maxSpeed * f);
          const y = yOf(v);
          return (
            <g key={f}>
              <line x1={pad.left} y1={y} x2={width - pad.right} y2={y} stroke="#1e293b" strokeDasharray="3,3" />
              <text x={pad.left - 6} y={y + 4} textAnchor="end" fill="#64748b" fontSize="10">
                {v}
              </text>
            </g>
          );
        })}

        {/* Station vertical markers */}
        {stations.map((st) => {
          const sx = xOf(st.position_m);
          return (
            <g key={st.name + st.position_m}>
              <line x1={sx} y1={pad.top} x2={sx} y2={height - pad.bottom} stroke="#334155" strokeDasharray="4,4" />
              <text x={sx} y={pad.top - 5} textAnchor="middle" fill="#94a3b8" fontSize="10">
                {st.name}
              </text>
            </g>
          );
        })}

        {/* ATP / ETCS Curves */}
        {showATP && (
          <>
            <path d={ebiPath} fill="none" stroke="#ef4444" strokeWidth="1.4" strokeDasharray="5,3" opacity={0.85} />
            <path d={sbiPath} fill="none" stroke="#f97316" strokeWidth="1.3" strokeDasharray="3,3" opacity={0.85} />
            <path d={permPath} fill="none" stroke="#94a3b8" strokeWidth="1.2" opacity={0.7} />
          </>
        )}

        {/* Flat-Out baseline */}
        {showFlatOut && (
          <path d={flatPath} fill="none" stroke="#64748b" strokeWidth="1.6" strokeDasharray="4,4" opacity={0.8} />
        )}

        {/* Eco-Driving color-coded speed trajectory */}
        {ecoSegments.map((seg, i) => (
          <path
            key={i}
            d={seg.d}
            fill="none"
            stroke={REGIME_COLORS[seg.regime] || '#22d3ee'}
            strokeWidth="2.6"
            strokeLinecap="round"
          />
        ))}

        {/* Live animated train marker */}
        <circle
          cx={xOf(currentTrainPosM)}
          cy={yOf(currentTrainSpeedKmh)}
          r={5.5}
          fill="#22d3ee"
          stroke="#070b14"
          strokeWidth={2}
        />

        {/* Hover crosshair */}
        {hoveredPoint && (
          <g>
            <line
              x1={xOf(hoveredPoint.position_m)}
              y1={pad.top}
              x2={xOf(hoveredPoint.position_m)}
              y2={height - pad.bottom}
              stroke="#475569"
              strokeWidth={1}
            />
            <rect
              x={Math.min(width - 195, xOf(hoveredPoint.position_m) + 8)}
              y={pad.top + 6}
              width={185}
              height={68}
              rx={6}
              fill="#070b14"
              stroke="#334155"
              opacity={0.95}
            />
            <text
              x={Math.min(width - 187, xOf(hoveredPoint.position_m) + 16)}
              y={pad.top + 22}
              fill="#e2e8f0"
              fontSize="10"
              fontWeight="bold"
            >
              {(hoveredPoint.position_m / 1000).toFixed(2)} km | {hoveredPoint.speed_kmh.toFixed(1)} km/h
            </text>
            <text
              x={Math.min(width - 187, xOf(hoveredPoint.position_m) + 16)}
              y={pad.top + 38}
              fill="#94a3b8"
              fontSize="10"
            >
              Regime: {hoveredPoint.regime} | Grade: {hoveredPoint.grade_permille}‰
            </text>
            <text
              x={Math.min(width - 187, xOf(hoveredPoint.position_m) + 16)}
              y={pad.top + 54}
              fill="#22d3ee"
              fontSize="10"
            >
              TE: {Math.round(hoveredPoint.tractive_effort_kgf)} kgf | Fuel: {hoveredPoint.cum_fuel_liters.toFixed(1)} L
            </text>
          </g>
        )}

        {/* X-Axis labels (km) */}
        {[0, 0.2, 0.4, 0.6, 0.8, 1].map((f) => {
          const m = totalLengthM * f;
          return (
            <text key={f} x={xOf(m)} y={height - 8} textAnchor="middle" fill="#64748b" fontSize="10">
              {(m / 1000).toFixed(1)} km
            </text>
          );
        })}
        <text x={14} y={height / 2} transform={`rotate(-90 14 ${height / 2})`} textAnchor="middle" fill="#64748b" fontSize="10">
          Speed (km/h)
        </text>
      </svg>
    </div>
  );
};
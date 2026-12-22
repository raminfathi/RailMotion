import React, { useMemo, useState } from 'react';
import {
  ATPCurvePoint,
  DrivingRegime,
  PropulsionType,
  StationStop,
  TelemetryPoint,
  TemporarySpeedRestriction,
  TrackSegment,
} from '../types/railmotion';

interface Props {
  flatOutPoints: TelemetryPoint[];
  ecoPoints: TelemetryPoint[];
  atpCurves: ATPCurvePoint[];
  stations: StationStop[];
  segments: TrackSegment[];
  tsrs?: TemporarySpeedRestriction[];
  propulsion: PropulsionType;
  totalLengthM: number;
  currentTrainPosM: number;
  currentTrainSpeedKmh: number;
  showATP: boolean;
  showFlatOut: boolean;
  onHoverPoint?: (pt: TelemetryPoint | null) => void;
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
  segments,
  tsrs = [],
  propulsion,
  totalLengthM,
  currentTrainPosM,
  currentTrainSpeedKmh,
  showATP,
  showFlatOut,
  onHoverPoint,
}) => {
  const [hoverM, setHoverM] = useState<number | null>(null);

  const width = 960;
  const height = 275;
  const pad = { top: 20, right: 24, bottom: 28, left: 48 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const isDiesel = propulsion === 'diesel_electric';

  const maxSpeed = useMemo(() => {
    let m = 100;
    for (const c of atpCurves) if (c.ebi_kmh > m) m = c.ebi_kmh;
    for (const p of flatOutPoints) if (p.speed_kmh > m) m = p.speed_kmh;
    return Math.ceil(m / 20) * 20;
  }, [atpCurves, flatOutPoints]);

  const xOf = (m: number) => pad.left + (m / Math.max(1, totalLengthM)) * plotW;
  const yOf = (kmh: number) => pad.top + plotH - (kmh / maxSpeed) * plotH;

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
  const indPath = useMemo(
    () => buildPath(atpCurves.map((c) => ({ x: xOf(c.position_m), y: yOf(c.indication_kmh ?? c.permitted_kmh) }))),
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

  // Sample wheel-slip markers (decimated for crisp rendering)
  const slipMarkers = useMemo(() => {
    const out: { x: number; y: number }[] = [];
    let lastX = -999;
    for (const pt of ecoPoints) {
      if (pt.wheel_slip_active) {
        const x = xOf(pt.position_m);
        if (x - lastX >= 6) {
          out.push({ x, y: yOf(pt.speed_kmh) });
          lastX = x;
        }
      }
    }
    return out;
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
    if (posM >= 0 && posM <= totalLengthM) {
      setHoverM(posM);
      if (onHoverPoint && ecoPoints.length > 0) {
        let best = ecoPoints[0];
        let bestDiff = Math.abs(best.position_m - posM);
        for (const pt of ecoPoints) {
          const d = Math.abs(pt.position_m - posM);
          if (d < bestDiff) {
            bestDiff = d;
            best = pt;
          }
        }
        onHoverPoint(best);
      }
    } else {
      setHoverM(null);
      onHoverPoint?.(null);
    }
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
          {slipMarkers.length > 0 && (
            <span className="flex items-center gap-1 text-rose-400">
              <i className="h-2 w-2 rounded-full bg-rose-500" /> Wheel-Slip
            </span>
          )}
          {showFlatOut && <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t border-dashed border-slate-400" /> Flat-Out</span>}
          {showATP && <span className="flex items-center gap-1"><i className="h-0.5 w-3 border-t-2 border-red-500" /> EBI / SBI</span>}
        </div>
      </div>

      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="w-full select-none"
        onMouseMove={handleMouseMove}
        onMouseLeave={() => {
          setHoverM(null);
          onHoverPoint?.(null);
        }}
      >
        {/* Tunnel shading */}
        {segments
          .filter((sg) => sg.is_tunnel)
          .map((sg, idx) => (
            <g key={`tun-${idx}`}>
              <rect
                x={xOf(sg.start_m)}
                y={pad.top}
                width={Math.max(2, xOf(sg.end_m) - xOf(sg.start_m))}
                height={plotH}
                fill="#6366f1"
                opacity={0.09}
              />
              <text
                x={xOf(0.5 * (sg.start_m + sg.end_m))}
                y={pad.top + 12}
                textAnchor="middle"
                fill="#818cf8"
                fontSize="9"
                opacity={0.85}
              >
                TUNNEL
              </text>
            </g>
          ))}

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

        {/* Active TSR shading */}
        {tsrs
          .filter((t) => t.active && t.end_m > t.start_m)
          .map((tsr) => (
            <g key={`sd-tsr-${tsr.id}`}>
              <rect
                x={xOf(tsr.start_m)}
                y={pad.top}
                width={Math.max(4, xOf(tsr.end_m) - xOf(tsr.start_m))}
                height={plotH}
                fill="#f59e0b"
                opacity={0.14}
              />
              <line
                x1={xOf(tsr.start_m)}
                y1={yOf(tsr.speed_limit_kmh)}
                x2={xOf(tsr.end_m)}
                y2={yOf(tsr.speed_limit_kmh)}
                stroke="#f59e0b"
                strokeWidth="2.2"
              />
              <text
                x={xOf(0.5 * (tsr.start_m + tsr.end_m))}
                y={Math.max(pad.top + 22, yOf(tsr.speed_limit_kmh) - 6)}
                textAnchor="middle"
                fill="#fbbf24"
                fontSize="9.5"
                fontWeight="bold"
              >
                TSR {tsr.speed_limit_kmh}
              </text>
            </g>
          ))}

        {/* ATP / ETCS Curves (SUBSET-026: EBI, SBI, Permitted, Indication) */}
        {showATP && (
          <>
            <path d={ebiPath} fill="none" stroke="#ef4444" strokeWidth="1.4" strokeDasharray="5,3" opacity={0.85} />
            <path d={sbiPath} fill="none" stroke="#f97316" strokeWidth="1.3" strokeDasharray="3,3" opacity={0.85} />
            <path d={permPath} fill="none" stroke="#94a3b8" strokeWidth="1.2" opacity={0.75} />
            <path d={indPath} fill="none" stroke="#38bdf8" strokeWidth="1.0" strokeDasharray="2,3" opacity={0.55} />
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

        {/* Wheel-Slip dots */}
        {slipMarkers.map((pt, i) => (
          <circle key={`slip-${i}`} cx={pt.x} cy={pt.y} r={2.3} fill="#f43f5e" opacity={0.9} />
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
              x={Math.min(width - 230, xOf(hoveredPoint.position_m) + 8)}
              y={pad.top + 6}
              width={220}
              height={84}
              rx={6}
              fill="#070b14"
              stroke="#334155"
              opacity={0.96}
            />
            <text
              x={Math.min(width - 222, xOf(hoveredPoint.position_m) + 16)}
              y={pad.top + 22}
              fill="#e2e8f0"
              fontSize="10"
              fontWeight="bold"
            >
              {(hoveredPoint.position_m / 1000).toFixed(2)} km | {hoveredPoint.speed_kmh.toFixed(1)} km/h
              {hoveredPoint.in_tunnel ? ' [TUNNEL]' : ''}
            </text>
            <text
              x={Math.min(width - 222, xOf(hoveredPoint.position_m) + 16)}
              y={pad.top + 38}
              fill="#94a3b8"
              fontSize="10"
            >
              Regime: {hoveredPoint.regime} | Eff Grade: {hoveredPoint.grade_permille.toFixed(1)}‰
            </text>
            <text
              x={Math.min(width - 222, xOf(hoveredPoint.position_m) + 16)}
              y={pad.top + 54}
              fill="#22d3ee"
              fontSize="10"
            >
              TE: {Math.round(hoveredPoint.tractive_effort_kgf)} kgf |{' '}
              {isDiesel
                ? `Fuel: ${hoveredPoint.cum_fuel_liters.toFixed(1)} L`
                : `Net: ${hoveredPoint.cum_energy_kwh.toFixed(1)} kWh`}
            </text>
            <text
              x={Math.min(width - 222, xOf(hoveredPoint.position_m) + 16)}
              y={pad.top + 70}
              fill={
                hoveredPoint.wheel_slip_active
                  ? '#fb7185'
                  : (hoveredPoint.brake_temp_c ?? 20) >= 350
                    ? '#f59e0b'
                    : '#94a3b8'
              }
              fontSize="10"
            >
              Brake Temp: {(hoveredPoint.brake_temp_c ?? 20).toFixed(0)}°C
              {hoveredPoint.wheel_slip_active
                ? ' | WHEEL-SLIP ACTIVE'
                : ` | DynBrk: ${Math.round(hoveredPoint.dynamic_brake_kgf ?? 0)} kgf`}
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

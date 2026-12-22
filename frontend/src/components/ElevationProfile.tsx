import React, { useMemo } from 'react';
import { TrackRoute } from '../types/railmotion';

interface Props {
  route: TrackRoute;
  currentTrainPosM: number;
  trainLengthM: number;
}

export const ElevationProfile: React.FC<Props> = ({ route, currentTrainPosM, trainLengthM }) => {
  const width = 960;
  const height = 145;
  const pad = { top: 20, right: 24, bottom: 26, left: 48 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const totalLengthM = route.segments[route.segments.length - 1]?.end_m || 1;

  const { vertices, minElev, maxElev } = useMemo(() => {
    const pts: { posM: number; elevM: number; grade: number; curve: number }[] = [
      {
        posM: 0,
        elevM: 0,
        grade: route.segments[0]?.grade_permille || 0,
        curve: route.segments[0]?.curve_radius_m || 0,
      },
    ];
    let elev = 0;
    let minE = 0;
    let maxE = 0;
    for (const seg of route.segments) {
      const len = seg.end_m - seg.start_m;
      elev += (seg.grade_permille / 1000) * len;
      if (elev < minE) minE = elev;
      if (elev > maxE) maxE = elev;
      pts.push({ posM: seg.end_m, elevM: elev, grade: seg.grade_permille, curve: seg.curve_radius_m });
    }
    if (maxE - minE < 10) {
      maxE += 10;
      minE -= 5;
    }
    return { vertices: pts, minElev: minE, maxElev: maxE };
  }, [route]);

  const xOf = (m: number) => pad.left + (m / Math.max(1, totalLengthM)) * plotW;
  const yOf = (e: number) =>
    pad.top + plotH - ((e - minElev) / Math.max(1, maxElev - minElev)) * plotH;

  const elevAt = (posM: number) => {
    const clamped = Math.max(0, Math.min(totalLengthM, posM));
    for (let i = 0; i < vertices.length - 1; i++) {
      const a = vertices[i];
      const b = vertices[i + 1];
      if (clamped >= a.posM && clamped <= b.posM) {
        const span = Math.max(1, b.posM - a.posM);
        return a.elevM + ((clamped - a.posM) / span) * (b.elevM - a.elevM);
      }
    }
    return vertices[vertices.length - 1]?.elevM || 0;
  };

  const trainElev = elevAt(currentTrainPosM);
  const tailPosM = Math.max(0, currentTrainPosM - Math.max(0, trainLengthM));
  const tailElev = elevAt(tailPosM);

  const polyPoints = [
    `${xOf(0)},${height - pad.bottom}`,
    ...vertices.map((v) => `${xOf(v.posM).toFixed(1)},${yOf(v.elevM).toFixed(1)}`),
    `${xOf(totalLengthM)},${height - pad.bottom}`,
  ].join(' ');

  const linePath = vertices
    .map((v, i) => `${i === 0 ? 'M' : 'L'}${xOf(v.posM).toFixed(1)},${yOf(v.elevM).toFixed(1)}`)
    .join(' ');

  return (
    <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3">
      <div className="mb-1 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="font-semibold tracking-wide text-slate-200">
          TRACK ELEVATION, GRADIENT (‰), CURVATURE &amp; TUNNELS
        </span>
        <span className="text-[11px] text-cyan-400">
          Head: {(currentTrainPosM / 1000).toFixed(2)} km | Length: {trainLengthM.toFixed(0)} m | Elev: {trainElev.toFixed(1)} m
        </span>
      </div>

      <svg viewBox={`0 0 ${width} ${height}`} className="w-full select-none">
        <defs>
          <linearGradient id="terrainGrad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#0ea5e9" stopOpacity="0.32" />
            <stop offset="100%" stopColor="#070b14" stopOpacity="0.05" />
          </linearGradient>
        </defs>

        {/* Tunnel bands */}
        {route.segments
          .filter((sg) => sg.is_tunnel)
          .map((sg, idx) => (
            <g key={`el-tun-${idx}`}>
              <rect
                x={xOf(sg.start_m)}
                y={pad.top}
                width={Math.max(2, xOf(sg.end_m) - xOf(sg.start_m))}
                height={plotH}
                fill="#6366f1"
                opacity={0.14}
              />
              <line
                x1={xOf(sg.start_m)}
                y1={pad.top}
                x2={xOf(sg.end_m)}
                y2={pad.top}
                stroke="#818cf8"
                strokeWidth="2.5"
              />
            </g>
          ))}

        <polygon points={polyPoints} fill="url(#terrainGrad)" />
        <path d={linePath} fill="none" stroke="#38bdf8" strokeWidth="2" />

        {/* Station markers */}
        {route.stations.map((st, idx) => {
          const sx = xOf(st.position_m);
          const sy = yOf(elevAt(st.position_m));
          return (
            <g key={`st-${idx}`}>
              <line x1={sx} y1={pad.top} x2={sx} y2={height - pad.bottom} stroke="#334155" strokeDasharray="3,3" />
              <circle cx={sx} cy={sy} r={3} fill="#e2e8f0" stroke="#070b14" strokeWidth={1.2} />
            </g>
          );
        })}

        {/* Segment grade & curve labels */}
        {route.segments.map((seg, idx) => {
          const segPx = xOf(seg.end_m) - xOf(seg.start_m);
          if (segPx < 42) return null;
          const midX = xOf(0.5 * (seg.start_m + seg.end_m));
          const color = seg.is_tunnel
            ? '#a5b4fc'
            : seg.grade_permille > 15
              ? '#f59e0b'
              : seg.grade_permille < -15
                ? '#ef4444'
                : '#94a3b8';
          return (
            <text key={idx} x={midX} y={height - 7} textAnchor="middle" fill={color} fontSize="9.5">
              {seg.grade_permille >= 0 ? `+${seg.grade_permille}` : seg.grade_permille}‰
              {seg.curve_radius_m > 0 ? ` R${seg.curve_radius_m}` : ''}
              {seg.is_tunnel ? ' [T]' : ''}
            </text>
          );
        })}

        {/* Distributed Physical Train Span [tail, head] */}
        {trainLengthM > 0 && currentTrainPosM > 0 && (
          <line
            x1={xOf(tailPosM)}
            y1={yOf(tailElev)}
            x2={xOf(currentTrainPosM)}
            y2={yOf(trainElev)}
            stroke="#22d3ee"
            strokeWidth="5"
            strokeLinecap="round"
            opacity={0.9}
          />
        )}

        {/* Animated Train Head Icon */}
        <g transform={`translate(${xOf(currentTrainPosM)}, ${yOf(trainElev)})`}>
          <rect x={-9} y={-8} width={18} height={8} rx={2} fill="#22d3ee" stroke="#070b14" strokeWidth={1.2} />
          <circle cx={-5} cy={0} r={1.8} fill="#f8fafc" />
          <circle cx={5} cy={0} r={1.8} fill="#f8fafc" />
        </g>

        <text x={14} y={height / 2} transform={`rotate(-90 14 ${height / 2})`} textAnchor="middle" fill="#64748b" fontSize="10">
          Elev (m)
        </text>
      </svg>
    </div>
  );
};

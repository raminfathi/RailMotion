import React, { useMemo } from 'react';
import { TrackRoute } from '../types/railmotion';

interface Props {
  route: TrackRoute;
  currentTrainPosM: number;
}

export const ElevationProfile: React.FC<Props> = ({ route, currentTrainPosM }) => {
  const width = 960;
  const height = 135;
  const pad = { top: 18, right: 24, bottom: 24, left: 48 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const totalLengthM = route.segments[route.segments.length - 1]?.end_m || 1;

  const { vertices, minElev, maxElev } = useMemo(() => {
    const pts: { posM: number; elevM: number; grade: number; curve: number }[] = [
      { posM: 0, elevM: 0, grade: route.segments[0]?.grade_permille || 0, curve: route.segments[0]?.curve_radius_m || 0 },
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

  // Compute current train elevation by linear interpolation
  const trainElev = useMemo(() => {
    for (let i = 0; i < vertices.length - 1; i++) {
      const a = vertices[i];
      const b = vertices[i + 1];
      if (currentTrainPosM >= a.posM && currentTrainPosM <= b.posM) {
        const span = Math.max(1, b.posM - a.posM);
        return a.elevM + ((currentTrainPosM - a.posM) / span) * (b.elevM - a.elevM);
      }
    }
    return vertices[vertices.length - 1]?.elevM || 0;
  }, [vertices, currentTrainPosM]);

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
      <div className="mb-1 flex items-center justify-between text-xs">
        <span className="font-semibold tracking-wide text-slate-200">
          TRACK ELEVATION, GRADIENT (‰) &amp; CURVATURE PROFILE
        </span>
        <span className="text-[11px] text-cyan-400">
          Train Position: {(currentTrainPosM / 1000).toFixed(2)} km | Elev: {trainElev.toFixed(1)} m
        </span>
      </div>

      <svg viewBox={`0 0 ${width} ${height}`} className="w-full select-none">
        <defs>
          <linearGradient id="terrainGrad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#0ea5e9" stopOpacity="0.32" />
            <stop offset="100%" stopColor="#070b14" stopOpacity="0.05" />
          </linearGradient>
        </defs>

        <polygon points={polyPoints} fill="url(#terrainGrad)" />
        <path d={linePath} fill="none" stroke="#38bdf8" strokeWidth="2" />

        {/* Segment grade & curve labels */}
        {route.segments.map((seg, idx) => {
          const midX = xOf(0.5 * (seg.start_m + seg.end_m));
          const color = seg.grade_permille > 15 ? '#f59e0b' : seg.grade_permille < -15 ? '#ef4444' : '#94a3b8';
          return (
            <text key={idx} x={midX} y={height - 6} textAnchor="middle" fill={color} fontSize="10">
              {seg.grade_permille >= 0 ? `+${seg.grade_permille}` : seg.grade_permille}‰
              {seg.curve_radius_m > 0 ? ` (R${seg.curve_radius_m})` : ''}
            </text>
          );
        })}

        {/* Animated Train Icon */}
        <g transform={`translate(${xOf(currentTrainPosM)}, ${yOf(trainElev)})`}>
          <rect x={-10} y={-8} width={20} height={8} rx={2} fill="#22d3ee" stroke="#070b14" strokeWidth={1.2} />
          <circle cx={-6} cy={0} r={2} fill="#f8fafc" />
          <circle cx={6} cy={0} r={2} fill="#f8fafc" />
        </g>

        <text x={14} y={height / 2} transform={`rotate(-90 14 ${height / 2})`} textAnchor="middle" fill="#64748b" fontSize="10">
          Elev (m)
        </text>
      </svg>
    </div>
  );
};
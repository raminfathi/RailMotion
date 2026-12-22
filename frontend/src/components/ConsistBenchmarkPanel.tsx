import React, { useEffect, useMemo, useState } from 'react';
import { ArrowLeftRight, Scale, ShieldAlert } from 'lucide-react';
import { runBenchmark } from '../api/client';
import {
  BenchmarkEntry,
  BenchmarkResponse,
  EnvironmentConfig,
  TrackRoute,
  TrainConsist,
} from '../types/railmotion';

interface Props {
  presetTrains: TrainConsist[];
  route: TrackRoute;
  timeSlackPct: number;
  rulingGrade: number;
  environment: EnvironmentConfig;
}

export const ConsistBenchmarkPanel: React.FC<Props> = ({
  presetTrains,
  route,
  timeSlackPct,
  rulingGrade,
  environment,
}) => {
  const [trainA, setTrainA] = useState<TrainConsist>(() => JSON.parse(JSON.stringify(presetTrains[0])));
  const [trainB, setTrainB] = useState<TrainConsist>(() =>
    JSON.parse(JSON.stringify(presetTrains[1] || presetTrains[0]))
  );
  const [data, setData] = useState<BenchmarkResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    const timer = setTimeout(() => {
      runBenchmark(trainA, trainB, route, timeSlackPct, rulingGrade, 300, environment)
        .then((res) => {
          if (cancelled) return;
          setData(res);
          setError(null);
        })
        .catch((err) => {
          if (cancelled) return;
          setError(err instanceof Error ? err.message : 'Benchmark failed');
        })
        .finally(() => {
          if (!cancelled) setLoading(false);
        });
    }, 140);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [trainA, trainB, route, timeSlackPct, rulingGrade, environment]);

  const totalLenM = route.segments[route.segments.length - 1]?.end_m || 1;
  const ptsA = data?.result_a.optimization.eco.points || [];
  const ptsB = data?.result_b.optimization.eco.points || [];

  const width = 960;
  const height = 250;
  const pad = { top: 20, right: 24, bottom: 30, left: 50 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const maxSpeed = useMemo(() => {
    let m = 100;
    for (const p of ptsA) if (p.speed_kmh > m) m = p.speed_kmh;
    for (const p of ptsB) if (p.speed_kmh > m) m = p.speed_kmh;
    return Math.ceil(m / 20) * 20;
  }, [ptsA, ptsB]);

  const xOf = (m: number) => pad.left + (m / Math.max(1, totalLenM)) * plotW;
  const yOf = (v: number) => pad.top + plotH - (v / maxSpeed) * plotH;

  const pathOf = (pts: { position_m: number; speed_kmh: number }[]) =>
    pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(p.position_m).toFixed(1)},${yOf(p.speed_kmh).toFixed(1)}`).join(' ');

  const renderConsistSelector = (
    label: string,
    colorCls: string,
    consist: TrainConsist,
    setConsist: (t: TrainConsist) => void
  ) => (
    <div className="rounded-xl border border-slate-800 bg-[#0e1525] p-3.5 text-xs">
      <div className={`mb-2 text-[11px] font-bold uppercase tracking-wide ${colorCls}`}>{label}</div>
      <div className="flex flex-wrap items-center gap-2">
        <select
          value={consist.name}
          onChange={(e) => {
            const found = presetTrains.find((t) => t.name === e.target.value);
            if (found) setConsist(JSON.parse(JSON.stringify(found)));
          }}
          className="min-w-[200px] flex-1 rounded-lg border border-slate-700 bg-[#070b14] px-2.5 py-1.5 text-xs"
        >
          {presetTrains.map((t) => (
            <option key={t.name} value={t.name}>
              {t.name}
            </option>
          ))}
        </select>

        <div className="flex items-center gap-1.5">
          <input
            type="number"
            min={1}
            max={4}
            value={consist.num_locomotives}
            onChange={(e) => setConsist({ ...consist, num_locomotives: Math.max(1, Number(e.target.value)) })}
            className="w-12 rounded border border-slate-700 bg-[#070b14] px-1.5 py-1 text-xs"
            title="Locomotives"
          />
          <span className="text-slate-500">L +</span>
          <input
            type="number"
            min={0}
            max={80}
            value={consist.num_wagons}
            onChange={(e) => setConsist({ ...consist, num_wagons: Math.max(0, Number(e.target.value)) })}
            className="w-14 rounded border border-slate-700 bg-[#070b14] px-1.5 py-1 text-xs"
            title="Wagons"
          />
          <span className="text-slate-500">W</span>
        </div>
      </div>
    </div>
  );

  const fmtEnergy = (e: BenchmarkEntry) =>
    e.propulsion === 'diesel_electric'
      ? `${e.optimization.eco.summary.total_fuel_liters.toFixed(1)} L`
      : `${e.optimization.eco.summary.net_energy_kwh.toFixed(1)} kWh`;

  const fmtIntensity = (e: BenchmarkEntry) =>
    e.propulsion === 'diesel_electric'
      ? `${e.optimization.eco.summary.fuel_per_1000_gtkm.toFixed(2)} L/1000 GTKM`
      : `Regen +${e.optimization.eco.summary.regen_recovered_kwh.toFixed(1)} kWh`;

  return (
    <div className="space-y-4">
      {/* Dual Consist Pickers */}
      <section className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        {renderConsistSelector('CONSIST A (CYAN)', 'text-cyan-400', trainA, setTrainA)}
        {renderConsistSelector('CONSIST B (AMBER)', 'text-amber-400', trainB, setTrainB)}
      </section>

      {error && (
        <div className="rounded-xl border border-red-800 bg-red-950/50 px-4 py-2.5 text-xs text-red-200">
          {error}
        </div>
      )}

      {/* Overlaid Speed-Distance Comparison Chart */}
      <section className="rounded-xl border border-slate-800 bg-[#0e1525] p-4">
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex items-center gap-2">
            <ArrowLeftRight className="h-4 w-4 text-cyan-400" />
            <span className="font-semibold tracking-wide text-slate-100">
              SIDE-BY-SIDE ECO SPEED–DISTANCE OVERLAY — {route.name}
            </span>
          </div>
          <div className="flex items-center gap-4 text-[11px]">
            <span className="flex items-center gap-1.5 text-cyan-300">
              <i className="h-1 w-4 bg-cyan-400" /> Consist A
            </span>
            <span className="flex items-center gap-1.5 text-amber-300">
              <i className="h-1 w-4 bg-amber-400" /> Consist B
            </span>
            {loading && <span className="text-cyan-400">Benchmarking in parallel...</span>}
          </div>
        </div>

        <svg viewBox={`0 0 ${width} ${height}`} className="w-full select-none">
          {[0, 0.25, 0.5, 0.75, 1].map((f) => {
            const v = Math.round(maxSpeed * f);
            const y = yOf(v);
            return (
              <g key={`by-${f}`}>
                <line x1={pad.left} y1={y} x2={width - pad.right} y2={y} stroke="#1e293b" strokeDasharray="3,3" />
                <text x={pad.left - 8} y={y + 4} textAnchor="end" fill="#64748b" fontSize="10">
                  {v}
                </text>
              </g>
            );
          })}

          {route.stations.map((st) => {
            const sx = xOf(st.position_m);
            return (
              <g key={`bst-${st.name}-${st.position_m}`}>
                <line x1={sx} y1={pad.top} x2={sx} y2={height - pad.bottom} stroke="#334155" strokeDasharray="4,4" />
                <text x={sx} y={pad.top - 5} textAnchor="middle" fill="#94a3b8" fontSize="9.5">
                  {st.name}
                </text>
              </g>
            );
          })}

          {ptsA.length > 1 && <path d={pathOf(ptsA)} fill="none" stroke="#22d3ee" strokeWidth="2.5" />}
          {ptsB.length > 1 && (
            <path d={pathOf(ptsB)} fill="none" stroke="#f59e0b" strokeWidth="2.3" strokeDasharray="6,3" />
          )}

          {[0, 0.2, 0.4, 0.6, 0.8, 1].map((f) => {
            const m = totalLenM * f;
            return (
              <text key={`bx-${f}`} x={xOf(m)} y={height - 10} textAnchor="middle" fill="#64748b" fontSize="10">
                {(m / 1000).toFixed(1)} km
              </text>
            );
          })}
        </svg>
      </section>

      {/* Side-by-Side Engineering Scorecard Table */}
      {data && (
        <section className="overflow-x-auto rounded-xl border border-slate-800 bg-[#0e1525] p-4">
          <div className="mb-3 flex items-center gap-2 text-xs font-semibold text-slate-200">
            <Scale className="h-4 w-4 text-emerald-400" />
            <span>ENGINEERING PERFORMANCE SCORECARD (PARALLEL GO RK4 BENCHMARK)</span>
          </div>

          <table className="w-full text-left text-xs">
            <thead className="border-b border-slate-800 text-[11px] text-slate-400">
              <tr>
                <th className="py-2 pr-4">Metric</th>
                <th className="py-2 pr-4 text-cyan-300">Consist A: {data.result_a.train_name}</th>
                <th className="py-2 pr-4 text-amber-300">Consist B: {data.result_b.train_name}</th>
                <th className="py-2 text-right">Delta (A vs B)</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              <tr>
                <td className="py-2.5 text-slate-400">Gross Mass / Physical Length</td>
                <td className="py-2.5 font-semibold">
                  {data.result_a.total_mass_ton.toFixed(0)} t / {data.result_a.train_length_m.toFixed(0)} m
                </td>
                <td className="py-2.5 font-semibold">
                  {data.result_b.total_mass_ton.toFixed(0)} t / {data.result_b.train_length_m.toFixed(0)} m
                </td>
                <td className="py-2.5 text-right text-slate-300">
                  {(data.result_a.total_mass_ton - data.result_b.total_mass_ton >= 0 ? '+' : '')}
                  {(data.result_a.total_mass_ton - data.result_b.total_mass_ton).toFixed(0)} t
                </td>
              </tr>

              <tr>
                <td className="py-2.5 text-slate-400">Eco Trip Time (Avg Speed)</td>
                <td className="py-2.5 font-semibold">
                  {data.result_a.optimization.eco.summary.stalled ? (
                    <span className="text-rose-400">STALLED @ {(data.result_a.optimization.eco.summary.stall_position_m! / 1000).toFixed(1)} km</span>
                  ) : (
                    <>
                      {(data.result_a.optimization.eco.summary.total_time_s / 60).toFixed(1)} min{' '}
                      <span className="text-slate-400">
                        ({data.result_a.optimization.eco.summary.avg_speed_kmh.toFixed(1)} km/h)
                      </span>
                    </>
                  )}
                </td>
                <td className="py-2.5 font-semibold">
                  {data.result_b.optimization.eco.summary.stalled ? (
                    <span className="text-rose-400">STALLED @ {(data.result_b.optimization.eco.summary.stall_position_m! / 1000).toFixed(1)} km</span>
                  ) : (
                    <>
                      {(data.result_b.optimization.eco.summary.total_time_s / 60).toFixed(1)} min{' '}
                      <span className="text-slate-400">
                        ({data.result_b.optimization.eco.summary.avg_speed_kmh.toFixed(1)} km/h)
                      </span>
                    </>
                  )}
                </td>
                <td className="py-2.5 text-right font-semibold text-cyan-300">
                  {!data.result_a.optimization.eco.summary.stalled &&
                  !data.result_b.optimization.eco.summary.stalled
                    ? `${((data.result_a.optimization.eco.summary.total_time_s - data.result_b.optimization.eco.summary.total_time_s) / 60).toFixed(1)} min`
                    : '—'}
                </td>
              </tr>

              <tr>
                <td className="py-2.5 text-slate-400">Fuel / Net Energy (Specific Intensity)</td>
                <td className="py-2.5 font-semibold">
                  {fmtEnergy(data.result_a)}{' '}
                  <span className="text-slate-400">({fmtIntensity(data.result_a)})</span>
                </td>
                <td className="py-2.5 font-semibold">
                  {fmtEnergy(data.result_b)}{' '}
                  <span className="text-slate-400">({fmtIntensity(data.result_b)})</span>
                </td>
                <td className="py-2.5 text-right text-emerald-400">
                  {data.result_a.propulsion === data.result_b.propulsion && data.result_a.propulsion === 'diesel_electric'
                    ? `${(data.result_a.optimization.eco.summary.total_fuel_liters - data.result_b.optimization.eco.summary.total_fuel_liters).toFixed(1)} L`
                    : `${(data.result_a.optimization.eco.summary.co2_emissions_kg - data.result_b.optimization.eco.summary.co2_emissions_kg).toFixed(0)} kg CO₂`}
                </td>
              </tr>

              <tr>
                <td className="py-2.5 text-slate-400">ATO Eco Savings &amp; CO₂ Emissions</td>
                <td className="py-2.5">
                  <span className="font-semibold text-emerald-400">
                    -{(data.result_a.propulsion === 'diesel_electric'
                      ? data.result_a.optimization.fuel_saved_pct
                      : data.result_a.optimization.energy_saved_pct
                    ).toFixed(1)}%
                  </span>{' '}
                  <span className="text-slate-400">
                    ({data.result_a.optimization.eco.summary.co2_emissions_kg.toFixed(0)} kg CO₂)
                  </span>
                </td>
                <td className="py-2.5">
                  <span className="font-semibold text-emerald-400">
                    -{(data.result_b.propulsion === 'diesel_electric'
                      ? data.result_b.optimization.fuel_saved_pct
                      : data.result_b.optimization.energy_saved_pct
                    ).toFixed(1)}%
                  </span>{' '}
                  <span className="text-slate-400">
                    ({data.result_b.optimization.eco.summary.co2_emissions_kg.toFixed(0)} kg CO₂)
                  </span>
                </td>
                <td className="py-2.5 text-right text-slate-300">
                  {(data.result_a.optimization.eco.summary.co2_emissions_kg - data.result_b.optimization.eco.summary.co2_emissions_kg).toFixed(0)} kg CO₂
                </td>
              </tr>

              <tr>
                <td className="py-2.5 text-slate-400">Peak Brake Temp / Dynamic Share</td>
                <td className="py-2.5">
                  <span className={data.result_a.optimization.eco.summary.brake_thermal_warning ? 'font-bold text-red-400' : ''}>
                    {(data.result_a.optimization.eco.summary.max_brake_temp_c ?? 20).toFixed(0)}°C
                  </span>{' '}
                  / {(data.result_a.optimization.eco.summary.dynamic_brake_share_pct ?? 0).toFixed(0)}% dyn
                </td>
                <td className="py-2.5">
                  <span className={data.result_b.optimization.eco.summary.brake_thermal_warning ? 'font-bold text-red-400' : ''}>
                    {(data.result_b.optimization.eco.summary.max_brake_temp_c ?? 20).toFixed(0)}°C
                  </span>{' '}
                  / {(data.result_b.optimization.eco.summary.dynamic_brake_share_pct ?? 0).toFixed(0)}% dyn
                </td>
                <td className="py-2.5 text-right text-slate-300">
                  {((data.result_a.optimization.eco.summary.max_brake_temp_c ?? 20) - (data.result_b.optimization.eco.summary.max_brake_temp_c ?? 20)).toFixed(0)}°C
                </td>
              </tr>

              <tr>
                <td className="py-2.5 text-slate-400">
                  <span className="flex items-center gap-1">
                    <ShieldAlert className="h-3.5 w-3.5 text-amber-400" />
                    Balancing Speed / Ruling Grade ({rulingGrade}‰)
                  </span>
                </td>
                <td className="py-2.5">
                  <b>
                    {data.result_a.balancing_speed.can_climb
                      ? `${data.result_a.balancing_speed.balancing_speed_kmh.toFixed(1)} km/h`
                      : 'STALLED'}
                  </b>{' '}
                  |{' '}
                  <span
                    className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${
                      data.result_a.ruling_grade.passes_start_test
                        ? 'bg-emerald-950 text-emerald-400'
                        : 'bg-red-950 text-red-400'
                    }`}
                  >
                    {data.result_a.ruling_grade.passes_start_test ? 'PASS' : 'OVERLOAD'} (Q_max{' '}
                    {data.result_a.ruling_grade.max_startable_mass_ton.toFixed(0)}t)
                  </span>
                </td>
                <td className="py-2.5">
                  <b>
                    {data.result_b.balancing_speed.can_climb
                      ? `${data.result_b.balancing_speed.balancing_speed_kmh.toFixed(1)} km/h`
                      : 'STALLED'}
                  </b>{' '}
                  |{' '}
                  <span
                    className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${
                      data.result_b.ruling_grade.passes_start_test
                        ? 'bg-emerald-950 text-emerald-400'
                        : 'bg-red-950 text-red-400'
                    }`}
                  >
                    {data.result_b.ruling_grade.passes_start_test ? 'PASS' : 'OVERLOAD'} (Q_max{' '}
                    {data.result_b.ruling_grade.max_startable_mass_ton.toFixed(0)}t)
                  </span>
                </td>
                <td className="py-2.5 text-right text-slate-300">
                  Q_max {(data.result_a.ruling_grade.max_startable_mass_ton - data.result_b.ruling_grade.max_startable_mass_ton).toFixed(0)}t
                </td>
              </tr>
            </tbody>
          </table>
        </section>
      )}
    </div>
  );
};

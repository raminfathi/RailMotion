import React, { useRef, useState } from 'react';
import { Check, Download, Plus, RotateCcw, Trash2, Upload, X } from 'lucide-react';
import { StationStop, TrackRoute, TrackSegment } from '../types/railmotion';

interface Props {
  route: TrackRoute;
  presetRoutes: TrackRoute[];
  onApply: (updated: TrackRoute) => void;
  onClose: () => void;
}

interface EditableSeg {
  lengthKm: number;
  gradePermille: number;
  curveRadiusM: number;
  speedLimitKmh: number;
  isTunnel: boolean;
  tunnelFactor: number;
}

function toEditable(segments: TrackSegment[]): EditableSeg[] {
  return segments.map((s) => ({
    lengthKm: Number(Math.max(0.2, (s.end_m - s.start_m) / 1000).toFixed(2)),
    gradePermille: s.grade_permille,
    curveRadiusM: s.curve_radius_m,
    speedLimitKmh: s.speed_limit_kmh,
    isTunnel: Boolean(s.is_tunnel),
    tunnelFactor: s.tunnel_factor && s.tunnel_factor > 1 ? s.tunnel_factor : 1.8,
  }));
}

function toTrackSegments(rows: EditableSeg[]): TrackSegment[] {
  let cursorM = 0;
  return rows.map((r) => {
    const lenM = Math.max(200, Math.round(r.lengthKm * 1000));
    const seg: TrackSegment = {
      start_m: cursorM,
      end_m: cursorM + lenM,
      grade_permille: r.gradePermille,
      curve_radius_m: Math.max(0, r.curveRadiusM),
      speed_limit_kmh: Math.max(15, Math.min(350, r.speedLimitKmh)),
      is_tunnel: r.isTunnel,
      tunnel_factor: r.isTunnel ? Math.max(1.1, r.tunnelFactor) : undefined,
    };
    cursorM += lenM;
    return seg;
  });
}

export const RouteBuilderPanel: React.FC<Props> = ({ route, presetRoutes, onApply, onClose }) => {
  const [name, setName] = useState(route.name);
  const [rows, setRows] = useState<EditableSeg[]>(() => toEditable(route.segments));
  const [stations, setStations] = useState<StationStop[]>(() =>
    route.stations.map((st) => ({ ...st }))
  );
  const [importError, setImportError] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const totalKm = rows.reduce((acc, r) => acc + Math.max(0.2, r.lengthKm), 0);

  const updateRow = (idx: number, patch: Partial<EditableSeg>) => {
    setRows((prev) => prev.map((r, i) => (i === idx ? { ...r, ...patch } : r)));
  };

  const addSegment = () => {
    const last = rows[rows.length - 1];
    setRows((prev) => [
      ...prev,
      {
        lengthKm: 5,
        gradePermille: 0,
        curveRadiusM: 0,
        speedLimitKmh: last?.speedLimitKmh || 120,
        isTunnel: false,
        tunnelFactor: 1.8,
      },
    ]);
  };

  const removeSegment = (idx: number) => {
    if (rows.length <= 1) return;
    setRows((prev) => prev.filter((_, i) => i !== idx));
  };

  const addStation = () => {
    const posM = Math.round(totalKm * 500);
    setStations((prev) => [
      ...prev,
      { name: `Station ${prev.length + 1}`, position_m: posM, dwell_time_s: 60 },
    ]);
  };

  const updateStation = (idx: number, patch: Partial<StationStop>) => {
    setStations((prev) => prev.map((s, i) => (i === idx ? { ...s, ...patch } : s)));
  };

  const removeStation = (idx: number) => {
    setStations((prev) => prev.filter((_, i) => i !== idx));
  };

  const buildRouteObject = (): TrackRoute => {
    const segs = toTrackSegments(rows);
    const totalM = segs[segs.length - 1]?.end_m || 1000;
    const validStations = stations
      .filter((st) => st.position_m > 100 && st.position_m < totalM - 100)
      .sort((a, b) => a.position_m - b.position_m);

    return {
      id: route.id.startsWith('custom-') ? route.id : `custom-${route.id}`,
      name: name.trim() || 'Custom Corridor',
      segments: segs,
      stations: validStations,
      tsrs: route.tsrs || [],
    };
  };

  const handleExportJSON = () => {
    const obj = buildRouteObject();
    const blob = new Blob([JSON.stringify(obj, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${obj.id}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const handleImportJSON = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      try {
        const parsed = JSON.parse(String(reader.result)) as TrackRoute;
        if (!Array.isArray(parsed.segments) || parsed.segments.length === 0) {
          throw new Error('JSON must contain a non-empty "segments" array.');
        }
        setName(parsed.name || 'Imported Corridor');
        setRows(toEditable(parsed.segments));
        setStations(Array.isArray(parsed.stations) ? parsed.stations : []);
        setImportError(null);
      } catch (err) {
        setImportError(err instanceof Error ? err.message : 'Invalid route JSON file');
      }
    };
    reader.readAsText(file);
    e.target.value = '';
  };

  const handleResetPreset = () => {
    const orig = presetRoutes.find((p) => route.id.includes(p.id)) || presetRoutes[0];
    if (!orig) return;
    setName(orig.name);
    setRows(toEditable(orig.segments));
    setStations(orig.stations.map((s) => ({ ...s })));
    setImportError(null);
  };

  return (
    <section className="space-y-4 rounded-xl border border-cyan-800/70 bg-[#0b1120] p-4 text-xs shadow-lg shadow-cyan-950/30">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-800 pb-3">
        <div>
          <h2 className="text-sm font-bold tracking-wide text-cyan-300">
            CUSTOM ROUTE, PROFILE &amp; STATION BUILDER
          </h2>
          <p className="text-[11px] text-slate-400">
            Edit grades, curves, tunnels, speed limits &amp; intermediate stops — or Import/Export Track JSON.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={fileInputRef}
            type="file"
            accept=".json,application/json"
            onChange={handleImportJSON}
            className="hidden"
          />
          <button
            onClick={() => fileInputRef.current?.click()}
            className="flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-[11px] text-slate-200 hover:bg-slate-800"
          >
            <Upload className="h-3.5 w-3.5 text-cyan-400" /> Import JSON
          </button>
          <button
            onClick={handleExportJSON}
            className="flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-[11px] text-slate-200 hover:bg-slate-800"
          >
            <Download className="h-3.5 w-3.5 text-emerald-400" /> Export JSON
          </button>
          <button
            onClick={handleResetPreset}
            className="flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-[11px] text-slate-300 hover:bg-slate-800"
          >
            <RotateCcw className="h-3.5 w-3.5" /> Reset Preset
          </button>
          <button
            onClick={() => {
              onApply(buildRouteObject());
              onClose();
            }}
            className="flex items-center gap-1 rounded-lg bg-cyan-500 px-3 py-1.5 text-[11px] font-bold text-slate-950 hover:bg-cyan-400"
          >
            <Check className="h-3.5 w-3.5" /> Apply Corridor ({totalKm.toFixed(1)} km)
          </button>
          <button
            onClick={onClose}
            className="rounded-lg bg-slate-800 p-1.5 text-slate-300 hover:bg-slate-700"
            title="Close builder"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {importError && (
        <div className="rounded-lg border border-red-800 bg-red-950/50 px-3 py-2 text-red-200">
          {importError}
        </div>
      )}

      <div className="flex flex-wrap items-center gap-3">
        <label className="text-[11px] font-semibold text-slate-400">CORRIDOR NAME:</label>
        <input
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="w-80 rounded-lg border border-slate-700 bg-[#070b14] px-3 py-1.5 text-xs text-slate-100"
        />
        <span className="text-[11px] text-cyan-400">
          Total Length: <b>{totalKm.toFixed(2)} km</b> ({rows.length} segments, {stations.length} stops)
        </span>
      </div>

      {/* Track Segments Editor Table */}
      <div className="overflow-x-auto rounded-lg border border-slate-800 bg-[#070b14]">
        <table className="w-full text-left text-[11px]">
          <thead className="border-b border-slate-800 bg-slate-900/70 text-slate-400">
            <tr>
              <th className="px-2.5 py-2">#</th>
              <th className="px-2.5 py-2">Chainage (km)</th>
              <th className="px-2.5 py-2">Length (km)</th>
              <th className="px-2.5 py-2">Grade (‰)</th>
              <th className="px-2.5 py-2">Curve R (m)</th>
              <th className="px-2.5 py-2">Speed Limit (km/h)</th>
              <th className="px-2.5 py-2">Tunnel</th>
              <th className="px-2.5 py-2">Tunnel Mult</th>
              <th className="px-2.5 py-2 text-right">Action</th>
            </tr>
          </thead>
          <tbody>
            {(() => {
              let cursorKm = 0;
              return rows.map((r, idx) => {
                const startKm = cursorKm;
                const endKm = startKm + Math.max(0.2, r.lengthKm);
                cursorKm = endKm;
                return (
                  <tr key={idx} className="border-b border-slate-800/60">
                    <td className="px-2.5 py-1.5 text-slate-500">{idx + 1}</td>
                    <td className="px-2.5 py-1.5 font-mono text-slate-300">
                      {startKm.toFixed(1)}–{endKm.toFixed(1)}
                    </td>
                    <td className="px-2.5 py-1.5">
                      <input
                        type="number"
                        step={0.5}
                        min={0.2}
                        max={200}
                        value={r.lengthKm}
                        onChange={(e) => updateRow(idx, { lengthKm: Number(e.target.value) })}
                        className="w-20 rounded border border-slate-700 bg-[#0b1120] px-2 py-1"
                      />
                    </td>
                    <td className="px-2.5 py-1.5">
                      <input
                        type="number"
                        step={1}
                        min={-40}
                        max={40}
                        value={r.gradePermille}
                        onChange={(e) => updateRow(idx, { gradePermille: Number(e.target.value) })}
                        className="w-20 rounded border border-slate-700 bg-[#0b1120] px-2 py-1 text-amber-300"
                      />
                    </td>
                    <td className="px-2.5 py-1.5">
                      <input
                        type="number"
                        step={50}
                        min={0}
                        max={10000}
                        value={r.curveRadiusM}
                        onChange={(e) => updateRow(idx, { curveRadiusM: Number(e.target.value) })}
                        className="w-20 rounded border border-slate-700 bg-[#0b1120] px-2 py-1"
                      />
                    </td>
                    <td className="px-2.5 py-1.5">
                      <input
                        type="number"
                        step={5}
                        min={15}
                        max={350}
                        value={r.speedLimitKmh}
                        onChange={(e) => updateRow(idx, { speedLimitKmh: Number(e.target.value) })}
                        className="w-20 rounded border border-slate-700 bg-[#0b1120] px-2 py-1 text-cyan-300"
                      />
                    </td>
                    <td className="px-2.5 py-1.5">
                      <input
                        type="checkbox"
                        checked={r.isTunnel}
                        onChange={(e) => updateRow(idx, { isTunnel: e.target.checked })}
                      />
                    </td>
                    <td className="px-2.5 py-1.5">
                      <input
                        type="number"
                        step={0.05}
                        min={1.1}
                        max={3.0}
                        disabled={!r.isTunnel}
                        value={r.tunnelFactor}
                        onChange={(e) => updateRow(idx, { tunnelFactor: Number(e.target.value) })}
                        className="w-16 rounded border border-slate-700 bg-[#0b1120] px-2 py-1 disabled:opacity-35"
                      />
                    </td>
                    <td className="px-2.5 py-1.5 text-right">
                      <button
                        disabled={rows.length <= 1}
                        onClick={() => removeSegment(idx)}
                        className="text-slate-400 hover:text-red-400 disabled:opacity-25"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </td>
                  </tr>
                );
              });
            })()}
          </tbody>
        </table>
        <div className="p-2">
          <button
            onClick={addSegment}
            className="flex items-center gap-1 rounded bg-slate-800 px-2.5 py-1 text-[11px] font-semibold text-cyan-300 hover:bg-slate-700"
          >
            <Plus className="h-3.5 w-3.5" /> Add Track Segment
          </button>
        </div>
      </div>

      {/* Intermediate Stations Editor */}
      <div className="rounded-lg border border-slate-800 bg-[#070b14] p-3">
        <div className="mb-2 flex items-center justify-between">
          <span className="font-semibold text-slate-300">INTERMEDIATE STATION STOPS</span>
          <button
            onClick={addStation}
            className="flex items-center gap-1 rounded bg-slate-800 px-2.5 py-1 text-[11px] font-semibold text-emerald-300 hover:bg-slate-700"
          >
            <Plus className="h-3.5 w-3.5" /> Add Station
          </button>
        </div>
        {stations.length === 0 ? (
          <div className="text-[11px] text-slate-500">No intermediate stops (non-stop express run).</div>
        ) : (
          <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
            {stations.map((st, idx) => (
              <div
                key={idx}
                className="flex flex-wrap items-center gap-2 rounded-lg border border-slate-800 bg-[#0b1120] p-2"
              >
                <input
                  type="text"
                  value={st.name}
                  onChange={(e) => updateStation(idx, { name: e.target.value })}
                  className="w-32 rounded border border-slate-700 bg-[#070b14] px-2 py-1 text-[11px]"
                />
                <span className="text-slate-500">@</span>
                <input
                  type="number"
                  step={0.5}
                  min={0.2}
                  max={Number((totalKm - 0.2).toFixed(1))}
                  value={Number((st.position_m / 1000).toFixed(2))}
                  onChange={(e) => updateStation(idx, { position_m: Math.round(Number(e.target.value) * 1000) })}
                  className="w-16 rounded border border-slate-700 bg-[#070b14] px-1.5 py-1 text-[11px] text-cyan-300"
                />
                <span className="text-slate-500">km | Dwell</span>
                <input
                  type="number"
                  step={10}
                  min={10}
                  max={600}
                  value={st.dwell_time_s}
                  onChange={(e) => updateStation(idx, { dwell_time_s: Math.max(5, Number(e.target.value)) })}
                  className="w-14 rounded border border-slate-700 bg-[#070b14] px-1.5 py-1 text-[11px] text-amber-300"
                />
                <span className="text-slate-500">s</span>
                <button
                  onClick={() => removeStation(idx)}
                  className="ml-auto text-slate-400 hover:text-red-400"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    </section>
  );
};

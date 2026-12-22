import React, { useState } from 'react';
import { AlertOctagon, Plus, Trash2 } from 'lucide-react';
import { TemporarySpeedRestriction } from '../types/railmotion';

interface Props {
  tsrs: TemporarySpeedRestriction[];
  totalLengthM: number;
  onChange: (next: TemporarySpeedRestriction[]) => void;
}

export const TSRControlBar: React.FC<Props> = ({ tsrs, totalLengthM, onChange }) => {
  const totalKm = Math.max(1, totalLengthM / 1000);
  const [startKm, setStartKm] = useState(() => Number((totalKm * 0.25).toFixed(1)));
  const [endKm, setEndKm] = useState(() => Number(Math.min(totalKm - 0.5, totalKm * 0.25 + 2.0).toFixed(1)));
  const [speedKmh, setSpeedKmh] = useState(40);
  const [reason, setReason] = useState('Track Maintenance');

  const addTSR = (sKm: number, eKm: number, lim: number, rsn: string) => {
    const sM = Math.max(0, Math.min(totalLengthM - 200, sKm * 1000));
    const eM = Math.max(sM + 200, Math.min(totalLengthM, eKm * 1000));
    const clampedSpeed = Math.max(10, Math.min(200, lim));
    const item: TemporarySpeedRestriction = {
      id: `tsr-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
      start_m: sM,
      end_m: eM,
      speed_limit_kmh: clampedSpeed,
      reason: rsn.trim() || 'TSR',
      active: true,
    };
    onChange([...tsrs, item]);
  };

  const handleQuickInject = () => {
    const s = Math.max(1, Number((totalKm * 0.3).toFixed(1)));
    const e = Math.min(Number((totalKm - 0.5).toFixed(1)), Number((s + Math.min(2.5, totalKm * 0.12)).toFixed(1)));
    addTSR(s, e, 40, 'Emergency Track Work');
  };

  const toggleTSR = (id: string) => {
    onChange(tsrs.map((t) => (t.id === id ? { ...t, active: !t.active } : t)));
  };

  const removeTSR = (id: string) => {
    onChange(tsrs.filter((t) => t.id !== id));
  };

  return (
    <div className="space-y-2 border-t border-slate-800/80 pt-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="flex items-center gap-1 text-[11px] font-semibold text-amber-400">
            <AlertOctagon className="h-3.5 w-3.5" /> TSR (TEMPORARY SPEED RESTRICTIONS):
          </span>

          <div className="flex flex-wrap items-center gap-1.5">
            <input
              type="number"
              step={0.5}
              min={0}
              max={totalKm}
              value={startKm}
              onChange={(e) => setStartKm(Number(e.target.value))}
              className="w-16 rounded border border-slate-700 bg-[#070b14] px-1.5 py-1 text-[11px]"
              title="Start km"
            />
            <span className="text-slate-500">–</span>
            <input
              type="number"
              step={0.5}
              min={0.2}
              max={totalKm}
              value={endKm}
              onChange={(e) => setEndKm(Number(e.target.value))}
              className="w-16 rounded border border-slate-700 bg-[#070b14] px-1.5 py-1 text-[11px]"
              title="End km"
            />
            <span className="text-[11px] text-slate-500">km @</span>
            <input
              type="number"
              step={5}
              min={10}
              max={160}
              value={speedKmh}
              onChange={(e) => setSpeedKmh(Number(e.target.value))}
              className="w-16 rounded border border-slate-700 bg-[#070b14] px-1.5 py-1 text-[11px] text-amber-300"
              title="Speed limit (km/h)"
            />
            <span className="text-[11px] text-slate-500">km/h</span>
            <input
              type="text"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Reason"
              className="w-32 rounded border border-slate-700 bg-[#070b14] px-2 py-1 text-[11px]"
            />
            <button
              onClick={() => addTSR(startKm, endKm, speedKmh, reason)}
              className="flex items-center gap-1 rounded bg-amber-500 px-2.5 py-1 text-[11px] font-semibold text-slate-950 hover:bg-amber-400"
            >
              <Plus className="h-3 w-3" /> Add TSR
            </button>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={handleQuickInject}
            className="rounded border border-amber-700/70 bg-amber-950/40 px-2.5 py-1 text-[11px] font-medium text-amber-300 hover:bg-amber-950/70"
          >
            + Inject 40 km/h Work Zone
          </button>
          {tsrs.length > 0 && (
            <button
              onClick={() => onChange([])}
              className="text-[11px] text-slate-400 hover:text-red-400"
            >
              Clear All
            </button>
          )}
        </div>
      </div>

      {tsrs.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {tsrs.map((t) => (
            <div
              key={t.id}
              className={`flex items-center gap-2 rounded-lg border px-2.5 py-1 text-[11px] ${
                t.active
                  ? 'border-amber-600/70 bg-amber-950/35 text-amber-200'
                  : 'border-slate-700 bg-slate-900/50 text-slate-400 line-through'
              }`}
            >
              <input
                type="checkbox"
                checked={t.active}
                onChange={() => toggleTSR(t.id)}
                title="Toggle active"
              />
              <span className="font-semibold text-amber-300">{t.speed_limit_kmh} km/h</span>
              <span>
                {(t.start_m / 1000).toFixed(1)}–{(t.end_m / 1000).toFixed(1)} km
              </span>
              {t.reason && <span className="text-slate-400">({t.reason})</span>}
              <button
                onClick={() => removeTSR(t.id)}
                className="text-slate-400 hover:text-red-400"
                title="Delete TSR"
              >
                <Trash2 className="h-3 w-3" />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};

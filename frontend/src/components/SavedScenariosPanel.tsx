import React, { useState } from 'react';
import { Bookmark, FolderOpen, Save, Trash2, X } from 'lucide-react';
import { ScenarioRecord } from '../types/railmotion';

interface Props {
  scenarios: ScenarioRecord[];
  defaultName: string;
  saving: boolean;
  onSave: (name: string) => void;
  onLoad: (rec: ScenarioRecord) => void;
  onDelete: (id: string) => void;
  onClose: () => void;
}

export const SavedScenariosPanel: React.FC<Props> = ({
  scenarios,
  defaultName,
  saving,
  onSave,
  onLoad,
  onDelete,
  onClose,
}) => {
  const [name, setName] = useState(defaultName);

  return (
    <section className="space-y-3 rounded-xl border border-emerald-800/70 bg-[#0b1120] p-4 text-xs shadow-lg shadow-emerald-950/20">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-800 pb-2.5">
        <div className="flex items-center gap-2">
          <Bookmark className="h-4 w-4 text-emerald-400" />
          <span className="font-bold tracking-wide text-emerald-300">
            SAVED SCENARIOS (SQLITE PERSISTENT HISTORY)
          </span>
        </div>
        <button
          onClick={onClose}
          className="rounded-lg bg-slate-800 p-1 text-slate-300 hover:bg-slate-700"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      </div>

      {/* Save Current Run Bar */}
      <div className="flex flex-wrap items-center gap-2">
        <input
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Scenario title (e.g. ER24PC Alborz Wet + TSR)"
          className="min-w-[260px] flex-1 rounded-lg border border-slate-700 bg-[#070b14] px-3 py-1.5 text-xs text-slate-100"
        />
        <button
          disabled={saving}
          onClick={() => onSave(name.trim() || defaultName)}
          className="flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-bold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
        >
          <Save className="h-3.5 w-3.5" /> {saving ? 'Saving...' : 'Save Current Run'}
        </button>
      </div>

      {/* Saved History List */}
      {scenarios.length === 0 ? (
        <div className="rounded-lg bg-[#070b14] p-3 text-slate-500">
          No scenarios saved yet. Save the current run to compare historical experiments across restarts.
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-2 md:grid-cols-2 lg:grid-cols-3">
          {scenarios.map((rec) => {
            const isDiesel = rec.train.locomotive.propulsion === 'diesel_electric';
            return (
              <div
                key={rec.id}
                className="flex flex-col justify-between rounded-lg border border-slate-800 bg-[#070b14] p-3"
              >
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <span className="font-semibold text-slate-100">{rec.name}</span>
                    <span className="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-sky-300">
                      {rec.environment.rail_condition || 'dry'}
                    </span>
                  </div>
                  <div className="mt-1 text-[11px] text-slate-400">
                    {rec.train.num_locomotives}× {rec.train.locomotive.name} + {rec.train.num_wagons}W |{' '}
                    {rec.route.name}
                  </div>
                  <div className="mt-2 flex flex-wrap gap-2 text-[11px]">
                    <span className="text-cyan-300">{(rec.summary.total_time_s / 60).toFixed(1)} min</span>
                    <span className="text-emerald-400">
                      {isDiesel
                        ? `${rec.summary.total_fuel_liters.toFixed(1)} L`
                        : `${rec.summary.net_energy_kwh.toFixed(1)} kWh`}
                    </span>
                    <span className="text-amber-300">
                      Peak {(rec.summary.max_brake_temp_c ?? 20).toFixed(0)}°C
                    </span>
                    {(rec.route.tsrs?.filter((t) => t.active).length ?? 0) > 0 && (
                      <span className="text-amber-400">TSR×{rec.route.tsrs?.filter((t) => t.active).length}</span>
                    )}
                  </div>
                </div>

                <div className="mt-2.5 flex items-center justify-between border-t border-slate-800/80 pt-2">
                  <span className="text-[10px] text-slate-500">
                    {new Date(rec.created_at).toLocaleString()}
                  </span>
                  <div className="flex items-center gap-2">
                    <button
                      onClick={() => onLoad(rec)}
                      className="flex items-center gap-1 rounded bg-cyan-950/70 px-2 py-0.5 text-[11px] font-semibold text-cyan-300 hover:bg-cyan-900"
                    >
                      <FolderOpen className="h-3 w-3" /> Load
                    </button>
                    <button
                      onClick={() => onDelete(rec.id)}
                      className="text-slate-500 hover:text-red-400"
                      title="Delete scenario"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
};

# RailMotion v2.0 — Train Performance Calculator (TPC), ETCS SUBSET-026, UIC 406 Capacity & Pontryagin ATO Platform

[![Go 1.22](https://img.shields.io/badge/Go-1.22-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![React + TypeScript](https://img.shields.io/badge/Frontend-React%20%2B%20TS-61DAFB?logo=react&logoColor=black)](https://react.dev/)
[![SQLite Pure-Go](https://img.shields.io/badge/Storage-SQLite%20(Pure--Go)-003B57?logo=sqlite&logoColor=white)](https://pkg.go.dev/modernc.org/sqlite)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](https://www.docker.com/)

**RailMotion v2.0** is an open-source, high-precision railway engineering platform for **distributed longitudinal train dynamics (TPC)**, **ETCS SUBSET-026 braking supervision curves**, **UIC 406 Blocking Time Theory headway & line capacity analysis**, **Pontryagin multi-leg ATO Eco-Driving with Pareto optimization**, and **real-time interactive ETCS DMI cab simulation**.

Built with a zero-CGO numerical **Go (RK4)** physics & signalling engine (`Fiber` + `WebSocket` + `Pure-Go SQLite`) and an **ETCS Level 2/3 DMI–inspired dark dashboard** (`React + TypeScript + Tailwind CSS + custom 60fps SVG visualizations`).

---

## Dashboard Showcase

### 1. TPC, ETCS SUBSET-026 Curves, TSR & Mountain Corridor Dynamics
> *ER24PC IranRunner ascending the Alborz Mountain Line (`+28‰` ruling grade & tunnels) with an injected `40 km/h` maintenance TSR, distributed train length (`284 m`), brake thermal load, and wheel-slip telemetry.*

![RailMotion TPC & ETCS SUBSET-026 Dashboard](docs/screenshots/01-tpc-alborz-tsr.png)

### 2. Live-Synced $T_E(v)$ vs $R_r(v)$, Curtius-Kniffler $\mu(v)$ & Pontryagin Pareto Frontier
> *Instantaneous operating point synchronized with track gradient/tunnels (`V_bal = 39.2 km/h`), cumulative diesel comparison, and interactive multi-leg Pontryagin Pareto Frontier with automatic Knee Point detection.*

![Traction-Resistance, Fuel Consumption & Pontryagin Pareto Frontier](docs/screenshots/02-traction-fuel-pareto.png)

### 3. UIC 406 Blocking Time Theory, Minimum Headway & Stringline Capacity
> *Quantitative comparison of `3-Aspect Fixed Block`, `4-Aspect Fixed Block`, `ETCS Level 2`, and `ETCS Level 3 Moving Block` (`+116%` capacity gain), with interactive Time–Distance (Stringline) trajectories and UIC 406 Blocking Time Stairway highlighting the station dwell bottleneck.*

![UIC 406 Headway, Line Capacity & Stringline Diagram](docs/screenshots/03-uic406-headway-stringline.png)

### 4. Concurrent Side-by-Side Consist Benchmark (`A vs B`)
> *Parallel Go goroutine benchmark comparing `Siemens ER24PC + 10 Coaches` against `Alstom AD43C + 14 Coaches` on the Alborz corridor across trip time, `L / 1000 GTKM`, CO₂, brake thermal load, and ruling-grade startability.*

![Side-by-Side Consist Benchmark A vs B](docs/screenshots/04-consist-benchmark.png)

### 5. Real-Time ETCS Level 2/3 Live Cab Simulator (CSG + Planning Area)
> *4 Hz WebSocket live cab simulation running `ATO ECO-PILOT`, featuring an ERA-inspired Circular Speed Gauge (`CSG`), logarithmic Target Distance Bar (`V_TGT 40`), and 4–8 km logarithmic **ETCS Planning Area** displaying upcoming gradients, TSRs, speed changes, and coasting cues.*

![Live Cab Simulator ETCS Level 2/3 DMI](docs/screenshots/05-live-cab-etcs-dmi.png)

---

## Core Engineering Capabilities (v2.0)

### 1. Distributed Longitudinal Train Dynamics (`internal/physics`)
- **Full Physical Train Length (`[s - L_train, s]`):** Exact piecewise spatial integration of grade ($i_{\text{eff}}$), curve resistance ($700/R$), and tunnel overlap across the actual train length (e.g., `561 m` for `2× GT26CW + 36 freight wagons`), plus **Tail-End Speed Release** (speed limit rises only after the train tail clears the restricted segment or TSR).
- **Curtius-Kniffler Wheel-Rail Adhesion & Weather Conditions:** Speed-dependent adhesion $\mu(v)$ across **Dry (`×1.00`)**, **Wet (`×0.72`)**, and **Snow / Leaves Low Adhesion (`×0.45`)** rail conditions — modeling **Wheel-Slip clamping**, reduced Ruling Grade startable load ($Q_{\max}$), **Stall detection** on steep grades, and weather-stretched braking/ETCS curves.
- **Tunnel Aerodynamics & Headwind:** Configurable per-segment `is_tunnel` aerodynamic multiplier ($1.8\times$ on $q_2$) and headwind/tailwind relative velocity $(v + v_{\text{wind}})^2$.
- **Dynamic Braking vs. Pneumatic Brake Thermal Load:** Instantaneous split between electro-dynamic/rheostatic/regenerative braking and pneumatic friction braking, paired with an unconditionally stable exponential thermal ODE tracking brake disc/shoe temperature (`°C`), dissipated friction heat (`MJ`), and **thermal saturation warnings (`≥ 350°C`)** on long mountain descents (e.g., Alborz `-22‰`).
- **Diesel-Electric BSFC & Electric Regen Energy:** Load-dependent BSFC curve, hotel/HEP auxiliary load, idle fuel flow, `L / 1000 GTKM`, `L/h` & `L/km` rate curves, CO₂ accounting, and separate **Regenerative Braking** recovery (`kWh`).

### 2. Railway Signalling, ETCS SUBSET-026 & UIC 406 Capacity (`internal/control`)
- **ETCS SUBSET-026 Supervision Curves:** Pure kinematic backward integration of `EBD` and `SBD` per inter-station leg followed by exact time-shifted lookahead envelopes producing strict monotonic ceilings: **`Indication (I) ≤ Permitted (P) ≤ Warning (W) ≤ SBI ≤ EBI ≤ EBD`** — with zero reaction-time dilution on non-zero speed drops and full protection against short TSRs.
- **Temporary Speed Restrictions (TSR):** Instant injection/toggling of maintenance speed zones across TPC, ETCS curves, UIC 406 capacity, and **mid-run live WebSocket injection** inside the cab simulator.
- **UIC 406 Blocking Time Theory & Line Capacity:** Compares **3-Aspect Fixed Block**, **4-Aspect Fixed Block**, **ETCS Level 2 (Radio Fixed Block)**, and **ETCS Level 3 (Moving Block / CBTC)** on real RK4 trajectories — computing Minimum Headway ($H_{\min}$), Theoretical & Practical UIC 406 Capacity (`Trains/Hour`), automatic **Bottleneck detection**, and rendering an interactive **Time–Distance (Stringline) + Blocking Time Stairway** diagram.

### 3. Pontryagin Multi-Leg ATO Optimizer & Interactive Pareto Frontier
- **4-Phase Optimal Train Control:** Jointly optimizes per-leg **Cruise Speed Cap**, **Crest Coasting** (before steep downhills), and **Approach Coasting** via exact multi-leg **Dynamic Programming (DP)** so every inter-station leg receives optimal time-slack allocation.
- **Interactive Pareto Frontier (`0%–15%` Time Slack):** Automatically detects the **Knee Point** (`★ Knee`) on the Time-vs-Fuel/Energy trade-off curve; clicking any Pareto point loads its exact strategy.

### 4. Industrial UX, ETCS DMI Cab Simulator & SQLite Persistence
- **ETCS Level 2/3 Live Cab DMI (`/ws/cab`):** Real-time 4 Hz WebSocket simulation with **Circular Speed Gauge (CSG)**, **Logarithmic Target Distance Bar**, **4–8 km ETCS Planning Area** (gradients, tunnels, speed drops, TSRs, coasting cues, stations/EOA), dynamic Movement Authority extension after station dwell, Manual keyboard driving (`W/S/C/Space`) vs **ATO Eco-Pilot**.
- **Custom Route & Station Builder:** Interactive segment/station editor with **JSON Import/Export**.
- **Parallel Side-by-Side Consist Benchmark (`A vs B`):** Concurrent goroutine evaluation comparing two consists on the same corridor (overlaid Speed–Distance curves + full engineering scorecard).
- **Live 60fps $T_E(v)$ vs $R_r(v)$ Diagram:** Syncs dynamically to animation playback or chart hover (or independent manual grade probing).
- **Persistent SQLite Scenario History (`modernc.org/sqlite`):** Zero-CGO Pure-Go SQLite persistence (`GET/POST/DELETE /api/scenarios`) preserving static `CGO_ENABLED=0` Docker builds.

---

## Mathematical Foundation

### 1. Distributed Davis Running Resistance ($\text{kgf/ton}$, $v$ in $\text{km/h}$)
$$R_w = A + \frac{B}{W} + C v + \frac{D \cdot a}{W \cdot n} v^2, \quad i_{\text{eff}}(s) = \frac{1}{L_{\text{train}}}\int_{s-L_{\text{train}}}^{s} i(x)\,dx$$
$$R_r(s, v) = q_0\!\left(i_{\text{eff}}, w_{\text{curve,eff}}\right) + q_1 v + k_{\text{tunnel}}(s)\, q_2 \max(0, v + v_{\text{wind}})^2$$

### 2. Curtius-Kniffler Speed- & Weather-Dependent Adhesion
$$\mu_{\text{CK}}(v) = \frac{7.5}{v + 44} + 0.161, \quad \mu(v) = \mu_{\text{CK}}(v)\,\frac{\Psi_{K,\text{loco}}}{\mu_{\text{CK}}(0)}\,k_{\text{weather}}$$

### 3. Pneumatic Brake Thermal ODE (Exact Exponential Integration)
$$C_{\text{th}}\frac{dT}{dt} = F_{\text{pneu}}\,g\,v - H(v)\,(T - T_{\text{amb}}), \quad H(v) = N_{\text{axles}}(18 + 3.2\,v)$$

### 4. Exact Closed-Form Quadratic Braking Verification vs. RK4
Validated against the analytical integrals for $\frac{dv}{dt} = -\alpha(q_0' + q_1 v + q_2 v^2)$ ($\Delta = 4 q_2 q_0' - q_1^2 > 0$):
$$t_{\text{exact}} = \frac{2}{\alpha\sqrt{\Delta}}\left[\arctan\!\left(\frac{2 q_2 v_0 + q_1}{\sqrt{\Delta}}\right) - \arctan\!\left(\frac{q_1}{\sqrt{\Delta}}\right)\right], \quad S_{\text{exact}} = \frac{1}{2\alpha q_2}\ln\!\left(\frac{q_2 v_0^2 + q_1 v_0 + q_0'}{q_0'}\right) - \frac{q_1}{2 q_2} t_{\text{exact}}$$
Our RK4 solver (`dt = 0.05 s`) matches both $t_{\text{exact}}$ and $S_{\text{exact}}$ within **`< 0.05%`** (`TestExactAnalyticalBrakingIntegralVsRK4`).

---

## Go Engine Benchmarks

Measured on `Intel Core i7-4800MQ @ 2.70 GHz` (`go test -run='^$' -bench=. -benchmem ./internal/physics ./internal/control`):

| Benchmark | Workload | Latency | Memory / Allocs |
| :--- | :--- | :---: | :---: |
| `BenchmarkSolveBalancingSpeed` | Nonlinear root find (Curtius-Kniffler + tunnel + wind) | **5.9 µs/op** | `0 B/op`, `0 allocs/op` |
| `BenchmarkComputeATPCurves_SUBSET026_80km` | Full 80 km ETCS SUBSET-026 (`EBD→I`, 25 m grid) | **8.4 ms/op** | `295 KB/op`, `8 allocs/op` |
| `BenchmarkSimulateTPC_Flat80km` | Full 80 km distributed-length RK4 (`dt = 0.5 s`) | **8.9 ms/op** | `1.13 MB/op`, `7 allocs/op` |
| `BenchmarkComputeHeadwayCapacity_UIC406_80km` | All 4 signalling systems + Stringlines + stairways | **15.2 ms/op** | `1.25 MB/op`, `708 allocs/op` |
| `BenchmarkSimulateTPC_Alborz45km` | 45 km mountain corridor (`+28‰ / -22‰`, wet, tunnels) | **22.7 ms/op** | `3.91 MB/op`, `10 allocs/op` |
| `BenchmarkOptimizeEcoDriving_MultiLegDP_80km` | Multi-leg Pontryagin DP + 11-point Pareto Frontier | **281.7 ms/op** | `37.3 MB/op`, `685 allocs/op` |

---

## Architecture

```text
railmotion/
├── backend/
│   ├── cmd/server/          # Go Fiber REST + WebSocket + SQLite entrypoint
│   └── internal/
│       ├── domain/          # Rolling stock (lengths, dyn brake), routes (tunnels, TSRs), presets
│       ├── physics/         # Distributed length, Curtius-Kniffler adhesion, Davis/tunnel/wind, thermal ODE, RK4 solver & benchmarks
│       ├── control/         # ETCS SUBSET-026 curves, UIC 406 Headway/Capacity, Pontryagin DP ATO + Pareto, CabSession + Planning Area
│       ├── storage/         # Pure-Go SQLite scenario persistence (modernc.org/sqlite)
│       └── api/             # REST handlers, parallel A-vs-B benchmark, CSV export, /ws/cab 4Hz stream
├── frontend/                # React + TypeScript + Tailwind dark ETCS dashboard & SVG charts
│   └── src/components/      # SpeedDistance, Elevation, Live Traction/Resistance, Fuel/Regen/Thermal, Pareto, UIC 406 Stringline, RouteBuilder, Benchmark, SavedScenarios, ETCS DMI LiveCab
├── .github/workflows/ci.yml # Automated Go vet, -race tests, CGO_ENABLED=0 build & Vite TS build
└── docker-compose.yml       # Full-stack deployment with persistent SQLite volume
```

---

## REST & WebSocket API

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/health` | Service health check |
| `GET` | `/api/presets` | Built-in locomotives, wagons, consists & corridors |
| `POST` | `/api/simulate` | Distributed RK4 TPC simulation + ETCS SUBSET-026 curves |
| `POST` | `/api/eco-optimize` | Pontryagin multi-leg ATO optimizer + 0–15% Pareto Frontier & Knee Point |
| `POST` | `/api/analyze` | Balancing speed ($V_{\text{bal}}$), $T_E(v)/\mu(v)/R_r(v)$ curves, and Ruling Grade ($Q_{\max}$) |
| `POST` | `/api/headway` | UIC 406 Headway, Capacity & Stringline comparison across 4 signalling systems |
| `POST` | `/api/benchmark` | Concurrent side-by-side comparison of two train consists (`A vs B`) |
| `POST` | `/api/export/csv` | Export full telemetry report (incl. thermal, dynamic brake & wheel-slip) as CSV |
| `GET/POST/DELETE` | `/api/scenarios` | List, save, and delete persistent SQLite simulation scenarios |
| `WS` | `/ws/cab` | Real-time 4 Hz ETCS DMI stream (supports live `input`, `reset`, mid-run `tsr`, and `planning_range`) |

---

## Quick Start

### Option 1: Docker Compose (Recommended)
```bash
docker compose up --build
```
- **Dashboard:** `http://localhost:3000`
- **Backend API:** `http://localhost:8080/api/health`
- **SQLite Storage:** Persisted in Docker volume `railmotion-data` (`/app/data/railmotion.db`).

### Option 2: Local Development

**Backend (Go 1.22+, zero CGO required):**
```bash
cd backend
go test -v -race -count=1 ./...
go test -run='^$' -bench=. -benchmem ./internal/physics ./internal/control
go run ./cmd/server
```

**Frontend (Node 20+):**
```bash
cd frontend
npm install
npm run dev
```
Open `http://localhost:5173`.

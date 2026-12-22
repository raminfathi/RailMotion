# RailMotion — Train Performance Calculator (TPC), ETCS/ATP & ATO Eco-Driving Platform

[![Go 1.22](https://img.shields.io/badge/Go-1.22-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![React + TypeScript](https://img.shields.io/badge/Frontend-React%20%2B%20TS-61DAFB?logo=react&logoColor=black)](https://react.dev/)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](https://www.docker.com/)

**RailMotion** is an open-source, high-precision railway engineering platform for **longitudinal train dynamics (TPC)**, **ETCS/ATP braking supervision curves**, **ATO Eco-Driving fuel/energy optimization**, and **real-time interactive cab simulation**.

Built with a zero-dependency numerical **Go (RK4)** physics engine (`Fiber` + `WebSocket`) and an **ETCS DMI–inspired dark dashboard** (`React + TypeScript + Tailwind CSS`).

---

## Core Engineering Capabilities

1. **Exact Davis Resistance & RK4 Longitudinal Physics (`internal/physics`)**
   - Full **Runge-Kutta 4th Order (RK4)** integration across all driving regimes: *adhesion-limited acceleration, constant-power hyperbolic acceleration, cruise control, coasting, service braking, emergency braking, and station dwell*.
   - **Balancing Speed ($V_{\text{bal}}$):** Solves the positive real root of the cubic equilibrium equation $q_2 v^3 + q_1 v^2 + q_0 v - K_T = 0$.
   - **Ruling Grade & Max Startable Mass ($Q_{\max}$):** Evaluates both starting adhesion limits from standstill ($W_s = 8\text{–}10\;\text{kgf/ton}$) and continuous tractive effort ($F_K$).
2. **Realistic Diesel-Electric Fuel & Electric Regen Energy Model**
   - **Diesel-Electric (`ER24PC IranRunner`, `Alstom AD43C`, `EMD GT26CW`):** Load-dependent **BSFC ($\text{g/kWh}$)** curve, transmission efficiency ($\eta$), auxiliary/HEP hotel load, idle fuel flow (`L/h`), **$\text{L} / 1000\;\text{GTKM}$**, and $\text{CO}_2$ emissions (`2.68 kg/L`).
   - **Electric (`High-Speed EMU`):** Overhead catenary draw (`kWh`) with **Regenerative Braking Energy Recovery**.
3. **ETCS/ATP Braking Supervision Curves & ATO Eco-Driving (`internal/control`)**
   - Backward spatial integration of **`MRSP`**, **`Permitted`**, **`Warning`**, **`SBI`**, and **`EBI`** supervision ceilings with grade/curve compensation and brake build-up reaction times.
   - **ATO Eco-Driving Optimizer:** Automatically discovers optimal inter-station **Coasting** points to minimize fuel/energy consumption within a configurable trip-time slack, comparing **Flat-Out vs. Eco-Driving** and projecting annual fleet savings.
   - **Live Cab Simulator (`/ws/cab`):** Interactive **Manual Cab vs. ATO Auto-Pilot** with real-time circular ETCS DMI speedometer and automatic ATP intervention + release hysteresis.

---

## Mathematical Foundation

### 1. Davis Specific Running Resistance ($\text{kgf/ton}$, $v$ in $\text{km/h}$)
$$R_w = A + \frac{B}{W} + C v + \frac{D \cdot a}{W \cdot n} v^2$$

| Vehicle Type | $A$ | $B$ | $C$ | $D$ | Area $a$ ($\text{m}^2$) |
| :--- | :---: | :---: | :---: | :---: | :---: |
| Locomotive / EMU | `0.65` | `13.2` | `0.00931` | `0.00453` | `12.3` |
| Freight Wagon | `0.65` | `13.2` | `0.01395` | `0.000944` | `8.6` |
| Passenger Coach | `0.65` | `13.2` | `0.00931` | `0.000642` | `8.6` |

### 2. Longitudinal Equation of Motion ($v$ in $\text{m/s}$, $M_e = 1000\,m(1 + \gamma)$)
$$M_e \frac{dv}{dt} = g\,T_E(v) - g\left(q_0 + q_1 v + q_2 v^2\right), \quad T_E(v) = \min\!\left(T_{\text{con}}, \frac{75\,\eta\,N_e\,N_L}{v}\right)$$

### 3. Ruling Grade Maximum Startable Load
$$Q_{\max} = \frac{\Psi_K \sum \pi_i - P(W_L + W_{i,\max} + W_s)}{W_0 + W_{i,\max} + W_s}$$

---

## Architecture

```text
railmotion/
├── backend/
│   ├── cmd/server/          # Go Fiber REST + WebSocket entrypoint
│   └── internal/
│       ├── domain/          # Rolling stock, track routes, presets (ER24PC, AD43C, GT26CW, EMU)
│       ├── physics/         # Davis resistance, balancing speed, ruling grade, BSFC/Regen, RK4 solver
│       ├── control/         # ETCS/ATP braking curves, ATO Eco optimizer, live CabSession
│       └── api/             # REST handlers, CSV export, /ws/cab WebSocket stream
├── frontend/                # React + TypeScript + Tailwind dark ETCS dashboard & SVG charts
├── .github/workflows/ci.yml # Automated Go tests & TypeScript/Vite CI pipeline
└── docker-compose.yml       # Full-stack production deployment
```

---

## REST & WebSocket API

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/health` | Service health check |
| `GET` | `/api/presets` | Built-in locomotives, wagons, consists & corridors |
| `POST` | `/api/simulate` | Run RK4 TPC simulation + ETCS/ATP supervision curves |
| `POST` | `/api/eco-optimize` | Compare Flat-Out vs. ATO Eco-Driving + annual fleet savings |
| `POST` | `/api/analyze` | Balancing speed ($V_{\text{bal}}$), $T_E(v)/R_r(v)$ curves, and Ruling Grade ($Q_{\max}$) |
| `POST` | `/api/export/csv` | Export full time/distance telemetry report as CSV |
| `WS` | `/ws/cab` | Real-time 4 Hz interactive Cab DMI & ATP supervision stream |

---

## Quick Start

### Option 1: Docker Compose (Recommended)
```bash
docker compose up --build
```
- **Dashboard:** `http://localhost:3000`
- **Backend API:** `http://localhost:8080/api/health`

### Option 2: Local Development

**Backend (Go 1.22+):**
```bash
cd backend
go test -v ./...
go run ./cmd/server
```

**Frontend (Node 20+):**
```bash
cd frontend
npm install
npm run dev
```
Open `http://localhost:5173`.

---

## Author

**Ramin Fathi** — Railway Signalling & Control Engineer | Data, AI & Backend Developer (`Go`, `Python`, `React/TS`)  
GitHub: [@raminfathi](https://github.com/raminfathi)
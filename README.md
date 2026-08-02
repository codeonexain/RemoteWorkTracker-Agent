# Remote Work Agent (Go)

Background process that tracks activity, sends heartbeats and idle metrics to the backend, and registers with a **pairing code only** (no bare `userId` registration).

## Components

| Binary | Role |
|--------|------|
| **Main agent** (`go build .`) | Windows service / console worker. Runs trackers, heartbeat, uploads. |
| **agent-ui** (`go build -o agent-ui ./cmd/agent-ui`) | Desktop settings app (user session): pairing, API base URL, **GET /health** test, polls local **status** endpoint. |

The Windows **service** runs in Session 0 and cannot show a UI. Run **agent-ui** in the logged-in user session (desktop shortcut or Startup folder).

## Configuration

Copy the example and edit locally — **do not commit** runtime config or binaries:

```bash
cp agent_config.example.json agent_config.json
```

See **[`agent_config.example.json`](./agent_config.example.json)** for the shape (`deviceId`, `baseUrl`). Pairing codes are entered via **agent-ui** (or `AGENT_STDIN_PAIRING=1`); after a successful register the agent stores `userId` / `deviceId` and clears the pairing code.

- **`agent_config.json`** — next to the **main agent executable** (the service sets the config directory from the exe path, same as **agent-ui**). Gitignored; never commit secrets or machine-specific IDs.
- **`REMOTE_WORK_AGENT_API_URL`** — overrides API origin (wins over JSON `baseUrl`).
- **`AGENT_STDIN_PAIRING=1`** — optional developer flag: when interactive, prompt once for a pairing code on stdin (default is UI-first standby only).
- **Tokens** — stored in Windows Credential Manager (target `RemoteWorkAgentTokens`), not in the JSON file. Use **agent-ui** → **Logout** to clear config + tokens locally. Heartbeat / activity / idle calls send `Authorization: Bearer <accessToken>` and refresh via `POST /api/v1/agent/refresh-token`; tokens are cleared on failed 401 refresh.

**Default API origin** (when `REMOTE_WORK_AGENT_API_URL` and `baseUrl` are unset) is **`http://localhost:5000`** — the portal backend. Next.js runs on **3000**; see repo root **`PORTS.md`**.

## Do not commit binaries

Build artifacts (`*.exe`, `remotework-agent`, `agent-ui`, etc.) are gitignored. Keep only source, `agent_config.example.json`, and this README in version control.

## Local status API (loopback)

When the agent is running, it serves:

```http
GET http://127.0.0.1:38475/status
```

JSON includes `deviceId`, `userId`, `baseURL`, `paired`, `loopsRunning`, `lastHeartbeat`, and `heartbeatError` if the last heartbeat failed. The **agent-ui** Home tab calls this to show live status.

## Building

Requires Go 1.21+ (see `go.mod`).

### Agent (service)

```bash
cd agent
go build -o remotework-agent .
```

On Windows:

```bash
go build -o remoteworkagent.exe .
```

### Agent UI (Fyne)

Requires **CGO** and a C toolchain (e.g. **MinGW-w64** / TDM-GCC on Windows). If `go build` fails with `cgo` or `gcc` errors, install a compiler and ensure `CGO_ENABLED=1`.

```bash
go build -o agent-ui ./cmd/agent-ui
```

### Install / service

Use the existing `RemoteWorkAgent` service control (`install`, `start`, …) from [kardianos/service](https://github.com/kardianos/service). Place `agent_config.json` (from the example) and optionally **`agent-ui.exe`** in the same install folder so the UI saves config next to the agent.

**Optional:** Start menu or Startup shortcut to **`agent-ui.exe`** only (not the service executable).

## Workflow summary

1. Deploy backend; employee gets a pairing code from the mobile / web app.
2. Start the **RemoteWorkAgent** service (it stays in **standby** until paired).
3. Run **agent-ui** → **Pairing** tab → enter code → **Register**; the service picks up pairing within about **15 seconds** (no restart needed).
4. Use **Home** → **Refresh from agent** to confirm `GET /status` shows **paired** / `loopsRunning` and a recent heartbeat when telemetry is active.
5. **Logout** in **agent-ui** unlinks the device and returns the agent to standby.

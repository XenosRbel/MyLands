# City Gates Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Apply the new Knights wall and gate art with a server-authoritative open/close state and timer.

**Architecture:** Optional Game Pack gate rules configure all durations. City rows persist the state; a player-owned scheduled event completes transitions. The city API exposes the state, and the React city scene renders pack-selected race art and issues one idempotent command.

**Tech Stack:** Go 1.27, PostgreSQL 16, generated OpenAPI 3.1, React 19, TypeScript 7, WebP.

**Spec:** `tasks/T-037.md`

## Global Constraints

- Server state is authoritative.
- Timers and race exceptions come from the pinned Game Pack.
- Every command uses `cityCmd` and an idempotency key.
- Released migrations are append-only.
- Art is original and recorded in provenance.
- The first-opening science prerequisite is not fabricated.

## Review Focus

- Duplicate commands must not create duplicate events.
- A transition cannot be reversed while pending.
- Event completion must be idempotent.
- Packs without gate rules must keep existing behavior.
- The client must not display a race asset that the pack does not select.

---

### Task 1: Persist and execute gate transitions

**Files:**
- Create: `server/migrations/0011_city_gates.sql`
- Modify: `server/internal/pack/types.go`, `server/internal/pack/validate.go`
- Modify: `server/internal/game/settle.go`, `server/internal/game/city.go`
- Test: `server/internal/game/gates_test.go`, `server/migrations/migrations_test.go`, `server/internal/pack/pack_test.go`

**Interfaces:**
- Produces: `Params.Gate *GateRules`, `PCtx.SetGate(*City, bool)`, `CityView.Gate *GateView`.

- [ ] Write tests for initial closed state, open completion, close completion, race duration, duplicate transition, and migration constraints.
- [ ] Run the focused tests and verify RED.
- [ ] Add configuration, persistence, event handling and state transitions.
- [ ] Run focused tests and verify GREEN.

### Task 2: Publish the idempotent command contract

**Files:**
- Modify: `server/internal/api/routes.go`, `server/internal/api/api_test.go`
- Modify: `server/api/gen_openapi.py`, `server/api/openapi.yaml`

**Interfaces:**
- Produces: `POST /api/v1/cities/{cid}/gate` body `{open:boolean}`.

- [ ] Write API tests for missing idempotency key, replay, ownership and strict JSON.
- [ ] Run them and verify RED.
- [ ] Register the `cityCmd`, regenerate OpenAPI and implement only the tested contract.
- [ ] Run API and OpenAPI coverage tests and verify GREEN.

### Task 3: Export and render the original art

**Files:**
- Create: `packs/mylands/assets/terrain/wall_knight.webp`, `gate_knight_closed.webp`, `gate_knight_open.webp`
- Modify: `packs/mylands/pack.json`, `client/src/api/types.ts`, `client/src/screens/City.tsx`, `client/src/game/realm-theme.css`, `client/src/i18n/ui.ts`
- Test: `client/src/__tests__/client.test.ts`

**Interfaces:**
- Consumes: `CityView.gate` and `ui.cityGateArt`.

- [ ] Write client tests for race-specific asset selection and transition labels.
- [ ] Run Vitest and verify RED.
- [ ] Export 512×256 WebP assets, add pack paths, render the wall/gate layer and command control.
- [ ] Run Vitest, typecheck, pack validation and raster checks; verify GREEN.

### Task 4: Verify and document

**Files:**
- Modify: `docs/IMPLEMENTATION_STATUS.md`, `docs/KNOWN_LIMITATIONS.md`, `docs/art/ASSET_PROVENANCE.md`, `tasks/T-037.md`.

- [ ] Run `make lint`, `make test`, `make packs`, client tests/typecheck/build, and `git diff --check`.
- [ ] Record exact results and remaining limitations without changing unrelated card statuses.


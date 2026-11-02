# City and Village Cell Rendering Implementation Plan

> **For agentic workers:** Use the approved design at `docs/superpowers/specs/2026-11-01-city-village-cells-visual-design.md`. Execute the tasks in order. Do not start before design approval. Steps use checkbox syntax.

**Goal:** Show painted, terrain-aware construction cells and support building placement on city and village cells.

**Architecture:** Use the city tile's terrain ID for a shared biome layer, and cell type/resource for a surface layer. Reuse one client board for city and village cells. Keep fit rules, costs, queue reservations and completion on the server.

**Tech Stack:** React 19, TypeScript, existing Game Pack art resolution, original WebP sprites, existing `useGame()` state and `command()` API client.

**Spec:** [2026-11-01-city-village-cells-visual-design.md](../specs/2026-11-01-city-village-cells-visual-design.md)

## Global constraints

- Use the server as the authority for placement and queue state.
- Resolve terrain, resource, race and building IDs from the Game Pack or API.
- Keep art original, WebP/PNG, and record its provenance.
- Preserve the approved shell, right-side queues, top resources and bottom portrait dock.
- Support English, Russian, keyboard input, reduced motion and mobile widths.

## Review focus

- A city or village cell is reserved by another queued job: show it as unavailable and preserve the server reservation.
- A pack has no optional terrain/deposit art: render a defined fallback without a broken image.
- A building requires a deposit: filter and submit only for a matching cell.
- A village contains an empty deposit string: treat it as a plain cell.
- A refresh fails after a successful command: preserve the error and allow retry without duplicating the command.
- The city changes while a picker is open: bind the action to the original city and discard stale selection.
- A deposit-free science is researched: use the server's compatible building IDs instead of a narrower client guess.
- Cell terrain art is missing: use a namespaced cell key fallback and leave world-map square art unchanged.

---

### Task 1: Generate cell terrain and surface art

**Files:**
- Create: 5 biome WebP files under `packs/mylands/assets/terrain/cells/`.
- Create: 6 cell-surface WebP files under `packs/mylands/assets/terrain/cells/`.
- Modify: `packs/mylands/pack.json`.
- Modify: `scripts/gen_mylands_pack.py`.
- Modify: `docs/art/ASSET_PROVENANCE.md`.
- Create: `docs/art/reviews/T-039-cell-art.md` and its labeled contact sheet.

**Interfaces:**
- Consumes: terrain IDs from `packs/mylands/pack.json` and cell kinds/resource IDs from the approved design.
- Produces: pack art keys `cell_terrain_<terrain-id>` for five biome bases and `cell_plain`, `cell_dead`, `cell_deposit_<resource-id>` for six surface layers; shared across the four active races.

- [x] Generate one original transparent WebP per biome and surface with the approved isometric diamond framing.
- [x] Inspect all eleven sprites at native size; verify dimensions and alpha channels.
- [ ] Inspect all eleven sprites composited at client cell size in a browser.
- [x] Record prompt IDs, target paths, dimensions and hashes.
- [x] Add exact art keys to the MyLands pack.
- [x] Run `make packs` and the partial sprite audit.

### Task 2: Expose settlement terrain and village cell types to TypeScript

**Files:**
- Modify: `server/internal/game/city.go`.
- Modify: `client/src/api/types.ts`.
- Modify: `server/internal/game/cell_kinds.go`, `server/internal/game/city.go`, and `server/internal/game/village.go`.
- Test: `server/internal/game/cell_kinds_test.go`, `server/internal/game/village_build_test.go`, and `client/src/game/cell-plan.test.ts`.

**Interfaces:**
- Consumes: the settlement coordinates and tile terrain, existing `CityView.Villages`, `VillageView` and `VillageCellView` JSON fields.
- Produces: typed city terrain, server-computed cell compatibility, typed village cells and cell-level build options, and a single client shape that can be rendered as a city or village board.

- [x] Add a server view field for the terrain ID at the city's map location without acquiring a new row lock.
- [x] Return exact compatible building IDs for city cells, including `depositFreeTech` behavior.
- [x] Return per-cell village options, with current cell level, `NextStep` price/time and village-specific blocked reasons for gate, city level and science requirements.
- [x] Add TypeScript interfaces for villages, village cells and build options, including `deposit`, `building`, `level`, `durability`, `reserved` and `reservedLevel`.
- [x] Keep the village quote independent of the same building's level in the city.
- [x] Preserve packs with no cell layout or village rules through conditional view generation.
- [x] Run focused client type checks and pack tests; database view tests are blocked by unavailable PostgreSQL.

### Task 3: Render terrain-aware city cells

**Files:**
- Modify: `client/src/screens/CityPlan.tsx`.
- Modify: `client/src/screens/city-plan.css`.
- Modify: `client/src/game/pack.ts` only if the existing art lookup cannot resolve the new pack keys.
- Test: `client/src/game/cell-plan.test.ts` and `client/src/__tests__/client.test.ts`.

**Interfaces:**
- Consumes: typed `CityView.plan`, the new city terrain field and pack art keys.
- Produces: a city board with biome and cell-surface layers below occupied or reserved building art.

- [x] Render the biome base and state overlay for every cell.
- [x] Preserve deposit, building, reservation, dead-cell and terraforming labels and click behavior.
- [x] Use the existing city build modal and send the selected city cell index.
- [x] Add a fallback for optional art paths.
- [x] Bind picked cells and modal actions to `{ cityId, villageIndex?, cellIndex }`; clear stale selections when city or board changes.
- [ ] Verify the board with mouse and keyboard at desktop and mobile sizes.

### Task 4: Add village cell construction to the city screen

**Files:**
- Create or modify: `client/src/screens/CityVillages.tsx` or a shared cell-board module.
- Modify: `client/src/screens/City.tsx`.
- Modify: `client/src/i18n/ui.ts`.
- Modify: `client/src/screens/city-plan.css` or a focused village stylesheet.
- Test: `client/src/__tests__/client.test.ts` and `client/e2e/play.mjs`.

**Interfaces:**
- Consumes: typed village cells, pack `params.villages.buildings`, existing `/villages/build` command and shared cell-board art.
- Produces: a village selector, cell boards and a building picker that submits `{ village, cell, building }`.

- [x] Add a city/village selector without changing top-level navigation.
- [x] Render each village and its cells using the city biome and cell surfaces.
- [x] Render occupied village buildings with their village-level upgrade option; do not open the city `BuildingModal`.
- [x] Filter options from the server view; display cell-specific level, price, requirements and blocked reason.
- [x] Submit the exact village index and cell index to the existing endpoint.
- [x] After command success, prevent duplicate submission. If refresh fails, expose a refresh-only retry.
- [x] Show empty, disabled, error and success states with EN/RU strings; loading state is inherited from the existing city refresh.

### Task 5: Verify the integrated visual flow and update project records

**Files:**
- Modify: `docs/spec/UI_UX_SPEC.md`.
- Modify: `docs/IMPLEMENTATION_STATUS.md`.
- Modify: `docs/KNOWN_LIMITATIONS.md`.
- Modify: `tasks/T-039.md` and `tasks/README.md`.

**Interfaces:**
- Consumes: the art, server response and client interaction from Tasks 1–4.
- Produces: a browser-reviewed city and village cell flow with current limitations recorded.

- [x] Run focused client tests, `make packs`, partial art audit and `git diff --check`.
- [ ] Run PostgreSQL view tests and `make harness-check` with a test database (PostgreSQL binaries are unavailable here).
- [ ] Run `make e2e` and capture desktop and 390-pixel screenshots with Playwright installed and a running server.
- [ ] Check image paths, empty/blocked cells, occupied buildings, queued reservations, city switching and failed refresh behavior.
- [ ] Confirm world-map square terrain textures are unchanged.
- [ ] Update status and known limitations with actual results.
- [ ] Run `git diff --check`.

## Execution order

Complete Tasks 1 and 2 before the shared cell-board work. Complete Task 3 before Task 4. Task 5 closes the work only after browser review.

# Design: Painted construction cells for cities and villages

Date: 2026-11-01  
Status: Proposed; awaiting owner review  
Task: [T-039](../../../tasks/T-039.md)

## Intent

Make city and village construction cells visible, readable and interactive in the client. A player must see the terrain under a cell, identify its land or resource type, place a compatible building on it, and see the building occupy that same cell after the server refresh.

## Current behavior

- The server city view returns `plan` cells with `plain`, `deposit` or `dead` state, a resource ID, a placed building and any reserved building.
- The server now returns villages and supports `POST /api/v1/cities/{cid}/villages/build` with a village index, cell index and building ID.
- The city client has a cell picker and sends the chosen city cell with a build command. It draws free cells as CSS diamonds and uses building art for occupied cells.
- The TypeScript city view has no village model or terrain ID. The client does not render or build in villages.
- When the city plan is present, it replaces the illustrated city scene. The plan has no terrain artwork for its cells.

## Goals

- Use the five MyLands biome types as the base artwork for cells: mountains, desert, forest, steppe and underground.
- Add six cell-surface sprites: plain, dead, and resource surfaces for stone, grain, iron and gold.
- Reuse the same land sprites across races. Render the selected race's building sprite on top.
- Use one cell-board component for city plots and village plots.
- Let the player open a compatible building choice from an empty cell, send its exact indices to the existing server command, and refresh server state after success.
- Show occupied, reserved, dead, and terraform states. Keep deposit identity visible while the cell is free or reserved.
- Keep desktop and mobile layouts usable, keyboard-operable, localized in English and Russian, and consistent with the approved game HUD.

## Non-goals

- Change server placement rules, building costs, queues, city expansion, or village ownership.
- Add terrain or resource IDs to game logic as hard-coded frontend lists.
- Generate separate terrain art for every race.
- Change the world-map terrain renderer.
- Replace city or village data with client-predicted state.

## Recommended implementation

Use layered, pack-driven cell rendering. The city tile's terrain ID selects one of five biome base sprites through the namespaced `theme.art` key `cell_terrain_<terrain-id>`. This key must stay separate from the world-map `theme.art[terrain-id]` square texture. A `theme.art` key selects the cell surface (`cell_plain`, `cell_dead`, or `cell_deposit_<resource-id>`). Building and construction art render above those layers. Missing optional surface art falls back to a neutral cell surface.

The city view needs to expose the terrain ID at its map coordinate, plus the server's exact compatible building IDs for each city cell. The client needs typed village and village-cell data. Village cells need server-computed build options with their cell-level `NextStep` and village-specific blocked reason; city building summaries cannot price village levels accurately. The server computes compatibility, including `depositFreeTech`, and remains authoritative for fit, cost, prerequisites, reservation and completion.

A shared board renders cell layers only. City and village wrappers own option selection and command submission. Keep the selected target as `{cityId, villageIndex?, cellIndex}` and invalidate it when the active city or board changes. After a successful build command, prevent a second submission; if refresh fails, offer a refresh-only retry.

## Art specification

- Create eleven original transparent WebP sprites: five isometric biome surfaces and six cell-surface overlays.
- Use a consistent 2:1 isometric diamond, hand-painted terrain detail, no text, no icons baked into the biome surfaces, and clean alpha outside the tile.
- Keep deposits recognizable at the cell's rendered size. Plain and dead surfaces must remain distinct from all five biome bases.
- Record prompt IDs, output paths, dimensions and SHA-256 values in `docs/art/ASSET_PROVENANCE.md`.
- Reference all eleven files through the MyLands Game Pack. Do not add SVG art.
- Update `scripts/gen_mylands_pack.py` so regenerating the pack preserves all new art keys.

## Acceptance criteria

1. Every city cell uses the server-provided biome as its base and its current cell state as a surface layer.
2. The city board clearly distinguishes free, occupied, under construction, dead and terraforming cells.
3. Each village from the city response appears in the client with its cells and building state.
4. Selecting an eligible empty city or village cell offers only buildings allowed by the pack and compatible with that cell.
5. Successful construction sends the correct cell indices and displays the server-refreshed reservation or building.
6. City and village building options, costs, levels and blocked reasons match the server's current cell state and rules, including `depositFreeTech`.
7. Changing the selected city or board while a picker is open cannot submit to a different target.
8. A successful command cannot be duplicated if the subsequent refresh fails; refresh can be retried alone.
9. The UI handles loading, empty, disabled, error and success states without breaking queue or resource state.
10. English and Russian labels exist. Keyboard focus and 390-pixel mobile layout remain usable.
11. Pack validation and browser screenshots show all layers without broken paths, unreadable cell sizes or overflow. World-map square terrain art remains unchanged.

## Open review point

The owner selected both requested visual layers: biome terrain plus per-cell surfaces. The hybrid above is the implementation proposal. Approval of this design is required before code changes or sprite generation.

# T-041 city board and HUD art review

Date: 2026-11-02  
Status: Generated and wired; owner browser review pending.

## City and village cell backgrounds

The five biome backgrounds are shared across races. Each file is a 256×224 flat-top hex ground texture with transparent pixels outside the hex:

- `cell_terrain_desert.webp`
- `cell_terrain_forest.webp`
- `cell_terrain_mountains.webp`
- `cell_terrain_steppe.webp`
- `cell_terrain_underground.webp`

The dead-cell hex texture is `cell_dead.webp`. Resource markers are transparent overlays: `cell_deposit_gold.webp`, `cell_deposit_grain.webp`, `cell_deposit_iron.webp`, and `cell_deposit_stone.webp`. Plain cells use only the biome background. This avoids covering each cell with a second generic tile.

The current My Lands pack defines five terrain IDs. It has no `hills` terrain ID, so the city and map rules were not changed to add a new terrain. Source-to-output paths and hashes are in `docs/modernization/art-missing.csv` and `docs/art/ASSET_PROVENANCE.md`.

![T-041 terrain and cell overlays](T-041-cell-tiles.png)

## HUD unit portraits

Generated 28 transparent 128×128 level-one portraits for the four playable races and the seven missing classes. The filenames follow the Game Pack unit IDs, for example `packs/mylands/assets/units/knight/melee_1.webp`. The eight-class HUD set also uses the already generated `scavenger_1.webp` for each race.

The generated unit names follow `unitDefs`. For visual consistency, each race's existing generated `scavenger_1.webp` was used as a style reference only. The corresponding My Lands reference sprite path and roster line remain in the audit CSV. No My Lands sprite was used as a generation input.

![T-041 level-one unit portraits, rows: knights, elves, demons, undead](T-041-unit-sprites.png)

## Walls and gates

`cityGateArt` now selects race-specific wall and gate paths for knights, elves, demons, and undead. Elven, demon, and undead wall exports are derived from the existing race-specific `Fortification_t1.webp`; the original building sprites remain unchanged. The Knights wall and gate retain their previous pilot assets.

Six gate variants were edited from the existing Knights open/closed gates. The input set preserved the gate state and silhouette; the generated variants replace its race materials and motifs. These assets are used by the existing City scene renderer.

T-042 places the same race-specific wall sprite on each exposed outer side of the axial cell union and substitutes exactly one side with the current open/closed gate sprite. The resource sprites in the cell contact sheet are separate transparent overlays; the city board now renders them directly and removes the two-letter fallback label.

![T-041 wall gate assets: each row is a race; closed then open](T-041-city-gates.png)

## Review and provenance

- All outputs are original project art or derivatives of the project's own art.
- No source-game screenshot or downloaded third-party art was used as generation input.
- The existing race-specific fortification sprites render on occupied building cells through `PackIndex.art`.
- Browser acceptance is still for the owner to perform. These prototypes are not marked accepted.
- Asset paths, My Lands reference links, status, generation IDs, and SHA-256 values are recorded in `docs/modernization/art-missing.csv`.

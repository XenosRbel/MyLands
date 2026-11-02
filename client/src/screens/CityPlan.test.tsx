import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

const { game } = vi.hoisted(() => ({ game: {} as Record<string, unknown> }));

vi.mock("../game/context", () => ({ useGame: () => game }));
vi.mock("../game/hud-prefs", () => ({ useCityViewPrefs: () => ({ grid: true, numbers: false, levels: false }) }));
vi.mock("../api/client", () => ({ command: vi.fn() }));
vi.mock("../ui/kit", () => ({
  Action: () => null, CostList: () => null, duration: () => "", Icon: () => null,
  Modal: () => null, Reqs: () => null,
}));

import { CityPlan } from "./CityPlan";

describe("CityPlan resource art", () => {
  it("renders the deposit sprite over terrain without a text placeholder", () => {
    game.city = {
      city: { id: 7, name: "Test", buildings: {} },
      terrain: "forest",
      plan: [{ index: 0, kind: "deposit", deposit: "stone", eligibleBuildings: [] }],
      buildings: [],
      villages: [],
    };
    game.cityId = 7;
    game.idx = {
      pack: { params: { cityLayout: {} }, ui: {} },
      art: (key: string) => ({
        cell_terrain_forest: "/terrain/cells_hex/cell_terrain_forest.webp",
        cell_deposit_stone: "/terrain/cells_hex/cell_deposit_stone.webp",
      })[key] ?? "",
      name: (key: string) => ({ stone: "Stone" })[key as "stone"] ?? key,
      building: () => undefined,
    };
    game.t = (key: string) => key;

    const markup = renderToStaticMarkup(<CityPlan onOpen={() => undefined} />);

    expect(markup).toContain("/terrain/cells_hex/cell_deposit_stone.webp");
    expect(markup).not.toContain("plan-cell-mark");
    expect(markup).not.toContain(">St<");
  });

  it("draws per-race wall sprites on the outer sides and replaces one side with the gate", () => {
    const current = game.city as { gate?: { state: string } };
    current.gate = { state: "closed" };
    game.overview = { player: { race: "knights" } };
    const idx = game.idx as { pack: { ui: { cityGateArt: Record<string, unknown> } }; assetUrl: (path: string) => string };
    idx.pack.ui.cityGateArt = {
      knights: { wall: "terrain/wall_knight.webp", closed: "terrain/gate_knight_closed.webp", open: "terrain/gate_knight_open.webp" },
    };
    idx.assetUrl = (path) => `/packs/mylands/assets/${path}`;

    const markup = renderToStaticMarkup(<CityPlan onOpen={() => undefined} />);

    expect(markup.match(/class="city-plan-perimeter/g)).toHaveLength(5);
    expect(markup.match(/class="city-plan-perimeter gate closed/g)).toHaveLength(1);
    expect(markup).toContain("/packs/mylands/assets/terrain/gate_knight_closed.webp");
    expect(markup).toContain("/packs/mylands/assets/terrain/wall_knight.webp");
  });
});

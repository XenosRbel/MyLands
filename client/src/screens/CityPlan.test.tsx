import { renderToStaticMarkup } from "react-dom/server";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { describe, expect, it, vi } from "vitest";

const { game, prefs } = vi.hoisted(() => ({ game: {} as Record<string, unknown>, prefs: { grid: true, numbers: false, levels: false } }));

vi.mock("../game/context", () => ({ useGame: () => game }));
vi.mock("../game/hud-prefs", () => ({ useCityViewPrefs: () => prefs }));
vi.mock("../api/client", () => ({ command: vi.fn() }));
vi.mock("../ui/kit", () => ({
  Action: () => null, CostList: () => null, duration: () => "", Icon: () => null,
  Modal: ({ title, children }: { title: string; children: ReactNode }) => <section role="dialog" aria-label={title}>{children}</section>, Reqs: () => null,
}));

import { CityPlan } from "./CityPlan";
import { cityPerimeter } from "../game/city-perimeter";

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
    expect(markup).toContain('data-terrain="forest"');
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
    expect(markup).toContain("skewY(");
    expect(markup).not.toContain("rotate(");
  });

  it("walls only the city hall level footprint and keeps the gate on the fixed front side", () => {
    game.city = {
      city: { id: 8, name: "Capital", buildings: {} },
      terrain: "forest",
      plan: Array.from({ length: 51 }, (_, index) => ({ index, kind: "plain" })),
      buildings: [{ id: "city_hall", level: 4 }],
      villages: [],
      gate: { state: "closed" },
    };
    game.overview = { player: { race: "knights" } };
    game.idx = {
      pack: {
        params: { cityLayout: { levelBuilding: "city_hall", maxByLevel: [22, 27, 33, 38, 43] } },
        ui: { cityGateArt: { knights: { wall: "wall.webp", closed: "gate.webp" } } },
      },
      art: () => "",
      name: (key: string) => key,
      building: () => undefined,
      assetUrl: (path: string) => `/packs/mylands/assets/${path}`,
    };
    game.cityId = 8;
    game.t = (key: string) => key;

    const markup = renderToStaticMarkup(<CityPlan onOpen={() => undefined} />);
    const expectedEdges = cityPerimeter(38).length;

    expect(markup.match(/class="city-plan-perimeter/g)).toHaveLength(expectedEdges);
    expect(markup.match(/class="city-plan-perimeter gate closed/g)).toHaveLength(1);
    expect(markup).toContain('class="city-plan-perimeter gate closed"');
    expect(markup).toContain('data-edge-side="1"');
  });

  it("opens the village cell and its own level when its building sprite is clicked", async () => {
    Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
    game.cityId = 9;
    game.city = {
      city: { id: 9, name: "Village test", buildings: {} },
      terrain: "forest", plan: [{ index: 0, kind: "plain" }],
      buildings: [{ id: "houses", level: 9 }],
      villages: [{ index: 3, cells: [{ index: 5, building: "houses", level: 2,
        options: [{ id: "houses", next: { level: 3, cost: {}, seconds: 10, unmet: [] } }],
      }] }],
    };
    game.overview = undefined;
    game.t = (key: string) => key;
    game.idx = {
      pack: { params: { cityLayout: {} }, ui: {} },
      art: (id: string, level: number) => id === "houses" ? `/houses-${level}.webp` : "",
      name: (id: string) => id, desc: () => "",
    };
    const onOpen = vi.fn();
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    try {
      await act(async () => root.render(<CityPlan onOpen={onOpen} />));
      await act(async () => host.querySelector<HTMLButtonElement>(".city-plan-village-site")!.click());
      expect(host.querySelector('.plan-cell[data-cell="5"]')).not.toBeNull();
      expect(host.querySelector<HTMLImageElement>(".plan-cell-building")!.getAttribute("src")).toBe("/houses-2.webp");
      await act(async () => host.querySelector<HTMLButtonElement>(".plan-cell-building-hit")!.click());
      expect(host.querySelector('[role="dialog"]')?.getAttribute("aria-label")).toBe("villageBoard 4 · 6");
      expect(onOpen).not.toHaveBeenCalled();
    } finally {
      await act(async () => root.unmount());
      host.remove();
    }
  });

  it("shows city building levels and cell numbers when their HUD filters are enabled", () => {
    const city = game.city as { plan: unknown[] };
    city.plan = [{ index: 0, kind: "plain", building: "houses" }, { index: 1, kind: "plain" }];
    Object.assign(prefs, { grid: false, numbers: true, levels: true });
    try {
      const markup = renderToStaticMarkup(<CityPlan onOpen={() => undefined} />);
      expect(markup).toContain('class="city-plan no-grid"');
      expect(markup).toMatch(/class="plan-cell-lvl"[^>]*>9<\/span>/);
      expect(markup).toMatch(/class="plan-cell-no"[^>]*>2<\/span>/);
    } finally {
      Object.assign(prefs, { grid: true, numbers: false, levels: false });
    }
  });
});

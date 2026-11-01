// @vitest-environment node
const runner = process.env.VITEST ? "vitest" : "node:test";
const { test } = await import(runner);
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { spawnSync } from "node:child_process";

test("includes_mylands_asset_root", () => {
  const root = mkdtempSync(join(tmpdir(), "raster-policy-"));
  try {
    for (const dir of ["client/src", "client/public", "packs/ashen-crowns/assets", "packs/mylands/assets/painted"])
      mkdirSync(join(root, dir), { recursive: true });
    writeFileSync(join(root, "packs/mylands/assets/painted/forbidden.svg"), "<svg/>");
    const result = spawnSync(process.execPath, [new URL("./check-raster-policy.mjs", import.meta.url).pathname, "--root", root], { encoding: "utf8" });
    assert.equal(result.status, 1);
    assert.match(result.stderr, /packs\/mylands\/assets\/painted\/forbidden.svg/);
  } finally { rmSync(root, { recursive: true, force: true }); }
});

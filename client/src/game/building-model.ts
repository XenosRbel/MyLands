export interface BuildingEffectDef { type: string; resource?: string; perLevel?: number; growth?: number; workers?: number }
export interface EffectRow { kind: "produce" | "housing" | "storage"; resource?: string; value: number }

/** The value of one effect at one level, with the same growth rule as the server. */
export function effectValue(e: BuildingEffectDef, level: number): number {
  return Math.round((e.perLevel ?? 0) * level * Math.pow(e.growth || 1, level - 1));
}

/** The numeric effects the upgrade window compares between two levels. */
export function effectRows(effects: BuildingEffectDef[], level: number): EffectRow[] {
  const rows: EffectRow[] = [];
  for (const e of effects) {
    if (e.type === "produce" || e.type === "housing" || e.type === "storage") {
      rows.push({ kind: e.type, resource: e.resource, value: level > 0 ? effectValue(e, level) : 0 });
    }
  }
  return rows;
}

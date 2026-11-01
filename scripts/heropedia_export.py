#!/usr/bin/env python3
"""Normalize raw heropedia hero configs into docs/reference/mylands/heropedia.

Input:  RAW_DIR with heroconfig_h2.json and cfg_1..cfg_4.json (bridge/v2 responses)
        and crawl_*.json (tooltips read from the heropedia UI).
Output: simplified gz JSON per server tab, names.csv, classes.csv, branch-skills.csv,
        skill-effects.csv, spells.csv, tooltips.csv.
Run:    python3 -I scripts/heropedia_export.py RAW_DIR
"""
import csv
import glob
import gzip
import json
import os
import re
import sys

RAW = sys.argv[1]
OUT = os.path.join(os.path.dirname(__file__), "..", "docs", "reference", "mylands", "heropedia")
# cfg_4 equals h2 byte for byte, so one file serves two tabs.
TABS = [("h2", "heroconfig_h2.json", "Шахтерский+Героический"),
        ("cfg_1", "cfg_1.json", "Боевой"),
        ("cfg_2", "cfg_2.json", "Война фракций"),
        ("cfg_3", "cfg_3.json", "Тактический")]
KEEP = ("heroClasses", "heroTemplates", "branches", "passives", "heroSpells", "legendaryHeroesEnabled")


REG = {}  # "@id" -> simplified object, used to resolve "@ref" back references


def simp(o):
    """Unwrap the typed bridge encoding into plain dict/list values."""
    if isinstance(o, list):
        return [simp(x) for x in o]
    if not isinstance(o, dict):
        return o
    if set(o) == {"M"}:
        return {str(k): simp(v) for k, v in o["M"]}
    if set(o) == {"A"}:
        return [simp(x) for x in o["A"]]
    if len(o) == 1:
        (k, v), = o.items()
        if "." in k and isinstance(v, (dict, str)):
            if isinstance(v, str):
                return v
            if "@ref" in v:
                return REG.get(v["@ref"], {"@ref": v["@ref"]})
            d = {a: simp(b) for a, b in v.items() if a != "@id"}
            d["_t"] = k.rsplit(".", 1)[-1]
            if "@id" in v:
                REG[v["@id"]] = d
            return d
    return {a: simp(b) for a, b in o.items() if a != "@id"}


PART = {"FINGER": ["ring"], "NECK": ["necklace"], "WAIST": ["belt"], "CHEST": ["wear"], "HEAD": ["helmet"],
        "LEGS": ["footwear", "legs"], "WRIST": ["wrist"], "THIGH": ["thigh"], "BACK": ["back"], "ITEM": ["item"],
        "LEFT_HAND": ["weapon"], "RIGHT_HAND": ["weapon_offhand", "shield"]}


def artifact_sprite(pic, part):
    """Guess sprites/artifacts/<level>/<set>/<part>.png from pic like KING3_WRIST_GLOW; "" when absent."""
    m = re.match(r"([A-Z_]+?)(\d)_", pic)
    if not m:
        return ""
    for p in PART.get(part, []):
        rel = f"artifacts/{m.group(2)}/{m.group(1).lower()}/{p}.png"
        if os.path.exists(os.path.join(OUT, "sprites", rel)):
            return "sprites/" + rel
    return ""


def artifacts(w, manifest):
    """ARTIFACTS view: artifacts, sets, artifact spells and artifact passives."""
    cfg = json.load(open(os.path.join(RAW, "heroconfig.json")))["game.service.FHeroConfig"]
    REG.clear()
    loc = {**dict(cfg["localeStrings"]["M"]), **dict(cfg["clientTexts"]["M"])}
    s = {k: simp(cfg[k]) for k in ("artifacts", "sets", "artifactSpells", "passives")}
    with gzip.open(os.path.join(OUT, "raw", "heroconfig-artifacts.json.gz"), "wt", encoding="utf-8") as f:
        json.dump(s, f, ensure_ascii=False, separators=(",", ":"))
    w("artifacts.csv", ["id", "ru", "level", "part", "type", "two_handed", "classes", "passive", "spell", "converted_to",
                        "pearl", "resources", "set", "set_level", "pic", "sprite"],
      [[n, loc.get("ARTIFACT_" + n, ""), a["level"], a["part"], a["type"], a["twoHanded"], " ".join(a["heroClasses"] or []),
        a["passive"], a["spell"], a["convertedTo"], a["cost"]["pearl"] if a["cost"] else "",
        json.dumps({k: v for k, v in (a["cost"] or {}).get("resource", {}).items() if k != "_t" and v}),
        a["setName"], a["setLevel"], a["pic"], artifact_sprite(a["pic"], a["part"])] for n, a in s["artifacts"].items()])
    w("artifact-sets.csv", ["set", "level", "for_sale", "passive", "artifacts"],
      [[n, d["level"], d["forSale"], d["passive"], " ".join(d["artifacts"])] for n, d in s["sets"].items()])
    w("artifact-spells.csv", ["spell", "level", "mana", "cooldown_s", "radius", "target", "actions"],
      [[n, lv, d["manaCost"], d["cooldown"], d["radius"], "|".join(d["target"]),
        json.dumps({k: d[k] for k in ("immediate", "owner", "estate") if k in d}, ensure_ascii=False)]
       for n, v in s["artifactSpells"].items() for lv, d in v.items()])
    w("artifact-effects.csv", ["passive", "level", "reward_type", "params"],
      [[n, lv, r["rewardType"], json.dumps(r["rewardParams"], ensure_ascii=False)]
       for n, v in s["passives"].items() for lv, act in v.items() for r in act["dtoActions"]])


def main():
    os.makedirs(OUT, exist_ok=True)
    os.makedirs(os.path.join(OUT, "raw"), exist_ok=True)
    manifest = json.load(open(os.path.join(OUT, "assets-manifest.json")))
    by_xy = {}
    for grp in ("SkillAssets",):
        for a in manifest[grp]["atlas"]:
            for name, r in manifest[grp]["atlas"][a]["assets"].items():
                x, y, w, h = r.split(":")
                by_xy[(os.path.basename(a).split(".")[0], int(x), int(y))] = name

    names, classes, bskills, effects, spells, tipsrows = {}, [], [], [], [], []
    for slug, fn, tabname in TABS:
        cfg = json.load(open(os.path.join(RAW, fn)))["game.service.FHeroConfig"]
        names.update({k: v for k, v in dict(cfg["localeStrings"]["M"]).items()
                      if re.match(r"(HERO_CLASS_|BRANCH_.*_NAME$|SPELL_.*_NAME$|SKILL_)", k)})
        names.update({k: v for k, v in dict(cfg["clientTexts"]["M"]).items()
                      if re.match(r"(HERO_CLASS_|BRANCH_.*_NAME$|SPELL_.*_NAME$|SKILL_)", k)})
        s = {k: simp(cfg[k]) for k in KEEP}
        with gzip.open(os.path.join(OUT, "raw", f"heroconfig-{slug}.json.gz"), "wt", encoding="utf-8") as f:
            json.dump(s, f, ensure_ascii=False, separators=(",", ":"))
        for cname, c in s["heroClasses"].items():
            classes.append([tabname, cname, c["baseBranch"], " ".join(c["branches"])])
        for bname, lst in s["branches"].items():
            for i, sk in enumerate(lst):
                deps = ";".join(f"L{lv}:" + "+".join(f"{n}>={m}" for n, m in d.items()) for lv, d in sk["dependencies"].items())
                minl = ";".join(f"L{lv}>=hero{m}" for lv, m in sk["minLevels"].items())
                bskills.append([tabname, bname, i + 1, sk["name"], deps, minl])
        for pname, lv in s["passives"].items():
            for lvl, act in lv.items():
                for r in act["dtoActions"]:
                    effects.append([tabname, pname, lvl, r["rewardType"], json.dumps(r["rewardParams"], ensure_ascii=False)])
        for sname, lv in s["heroSpells"].items():
            for lvl, d in lv.items():
                spells.append([tabname, sname, lvl, d["manaCost"], d["cooldown"], d["radius"],
                               "|".join(t if isinstance(t, str) else str(t) for t in d["target"]),
                               json.dumps({k: d[k] for k in ("immediate", "owner", "estate") if k in d}, ensure_ascii=False)])

    def w(fn, head, rows):
        with open(os.path.join(OUT, fn), "w", newline="", encoding="utf-8") as f:
            cw = csv.writer(f)
            cw.writerow(head)
            cw.writerows(rows)

    w("names.csv", ["key", "ru"], sorted(names.items()))
    w("classes.csv", ["tab", "class", "base_branch", "initial_branches"], classes)
    w("branch-skills.csv", ["tab", "branch", "pos", "skill", "dependencies", "min_levels"], bskills)
    w("skill-effects.csv", ["tab", "skill", "level", "reward_type", "params"], effects)
    w("spells.csv", ["tab", "spell", "level", "mana", "cooldown_s", "radius", "target", "actions"], spells)

    artifacts(w, manifest)
    for fn in sorted(glob.glob(os.path.join(RAW, "crawl_*.json"))):
        r = json.load(open(fn))

        def sprite(st):
            m = re.match(r"assets/(\w+?)\.[0-9a-f]+\.png,(-?\d+),(-?\d+)", st)
            return by_xy.get((m.group(1), -int(m.group(2)), -int(m.group(3))), "?") if m else "?"

        def add(group, branch, level, row):
            for i, x in enumerate(row):
                tipsrows.append([r["tabName"], r["legend"], r["cls"], group, branch, level, i + 1, sprite(x["st"]), x["tip"]])
        for lv, row in r["base"].items():
            add("base", "", lv, row)
        for bn, b in r["branches"].items():
            for lv, row in b["levels"].items():
                add("branch", bn, lv, row)
            add("advanced", bn, "1", b["adv"])
    w("tooltips.csv", ["tab", "legendary", "class", "group", "branch", "level", "pos", "sprite", "tooltip"], tipsrows)
    print({"names": len(names), "classes": len(classes), "skills": len(bskills), "effects": len(effects),
           "spells": len(spells), "tooltips": len(tipsrows)})


main()

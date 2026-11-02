#!/usr/bin/env python3
"""Validate the approved sprite inventory without changing gameplay data."""
import argparse
import csv
import hashlib
import json
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
MANIFEST = ROOT / "docs/modernization/art-missing.csv"
REF = "docs/reference/mylands/heropedia/sprites-game"
FACES = "docs/reference/mylands/heropedia/sprites/faces"
TARGET = "packs/mylands/assets"
ROSTER = "docs/reference/mylands/units-roster.csv"
# Explicit product-approved pack ID -> output folder, reference folder, roster race.
RACES = {
    "knights": ("knight", "human", "Рыцари"),
    "elves": ("elf", "elf", "Эльфы"),
    "wizards": ("wizard", "wizard", "Волшебники"),
    "elementals": ("elemental", "elemental", "Элементали"),
    "demons": ("demon", "demon", "Демоны"),
    "dark_elves": ("drow", "drow", "Тёмные Эльфы"),
    "undead": ("undead", "undead", "Нежить"),
    "chimeras": ("chimera", "chimera", "Химеры"),
}
CLASSES = "scavenger melee cavalry flyer range healer miner mage".split()
BUILDINGS = "City_hall Houses Warehouse Market Shop Windmill Samwill Mine_gold Mine_iron Mine_stone Alchemist Recovery Prison Tavern Artefact_store Temple Terraformer Resurrector Colony Exped Fortification Watch_tower Antiwatch_tower Spy_guild Antispy_guild Merch_guild Scavenger_build Melee_build Cavalry_build Flyer_build Range_build Healer_build Miner_build Mage_build Tower Magic_Tower Diplomat Clan_warehouse Clan_reservation Gate".split()
HEROES = "ILLUSIONIST SABOTEUR BOMBERMAN GURU PALADIN WARRIOR BATTLE_MAGE DEFENDER BUILDER HIPPY TRADER MINER NECROMANT CLERIC".split()
RUINBORN = {
    "scavenger": ["Ash Forager", "Gloom Hauler", "Hollow Collector"],
    "melee": ["Clayhide", "Frostbound Brute", "Ironroot Colossus"],
    "cavalry": ["Thornback Runner", "Rift Antler", "Dreadhorn Breaker"],
    "flyer": ["Ashwing", "Gloam Screecher", "Stormmaw"],
    "range": ["Spineslinger", "Glassneedle", "Ruin Stinger"],
    "healer": ["Mire Tender", "Lumen Leech", "Brood Mender"],
    "miner": ["Tunnel Scavenger", "Ore Taker", "Hollow Prospector"],
    "mage": ["Rune Gnawer", "Veil Oracle", "Rift Seer"],
}
STATES = ("t1", "t2", "t3", "build", "ruin")
STATUSES = {"MISSING", "DEFERRED", "REUSED", "GENERATED_PROTOTYPE", "REVIEWED", "ACCEPTED", "INTEGRATED", "BLOCKED"}
ACTIVE_RACES = {"knights", "elves", "demons", "undead"}
FIELDS = "scope visual_reuse_of race_id class_id level reference_path reference_locator entity_display_name prompt_id sha256 review_note inherited_visual_reference".split()


def load_rows(path=MANIFEST):
    with Path(path).open(newline="", encoding="utf-8") as stream:
        return list(csv.DictReader(stream))


def contained(path, root):
    return path.resolve().is_relative_to(root.resolve())


def building_reference(folder, key, state):
    base = f"{REF}/{folder}"
    if key == "Gate":
        return f"{base}/wall/wall_23_closed.png"
    if key == "City_hall":
        # Existing reference levels are semantic hints, not new gameplay tiers.
        return f"{base}/buildings/cityhall_{dict(t1=1, t2=2, t3=3, build=0, ruin=5)[state]}.png"
    name = {"Samwill": "sawmill", "Artefact_store": "artefacts"}.get(key, key.lower())
    if key.endswith("_build"):
        name = "military/" + key[:-6].lower()
    elif key in "Market Prison Tavern Artefact_store Temple Resurrector Colony Exped Watch_tower Antiwatch_tower Spy_guild Antispy_guild Merch_guild Diplomat".split():
        name = "other/" + name
    return f"{base}/buildings/{name}.png"


def expected_rows():
    """Independent semantic Cartesian product; IDs and output paths remain canonical."""
    expected = {}
    def add(asset_id, family, race, cls, level, target, reference, locator, name=None):
        scope = "ACTIVE" if race in ACTIVE_RACES or race in {"shared", "ruinborn"} else "DEFERRED"
        if family == "building" and race in ACTIVE_RACES and level in {"t2", "t3"}:
            scope = "REUSED"
        reuse_id = f"ART-B-{cls}-{RACES[race][0]}-t1" if scope == "REUSED" else ""
        row = dict(id=asset_id, family=family, key=cls, scope=scope, race_id=race, class_id=cls, level=level,
                   target_path=target, reference_path=reference, reference_locator=locator)
        row["visual_reuse_of"] = reuse_id
        if name is not None:
            row["entity_display_name"] = name
        row["inherited_visual_reference"] = "level-3 same-race/class card" if family == "unit" and level == "4" else ""
        row.update(size_px="256x256" if family == "building" else "128x128" if family == "unit" else "256x320", alpha="да", format="WebP")
        expected[asset_id] = row
    for race, (out, ref, _) in RACES.items():
        for key in BUILDINGS:
            for state in STATES:
                add(f"ART-B-{key}-{out}-{state}", "building", race, key, state,
                    f"{TARGET}/buildings/{out}/{key}_{'t1' if state in {'t2', 't3'} and race in ACTIVE_RACES else state}.webp", building_reference(ref, key, state),
                    f"building:{key};race={race};state={state}")
        add(f"ART-H-ADVISOR-{out}", "hero", race, "advisor", "portrait",
            f"{TARGET}/heroes/advisor_{out}.webp", f"{REF}/{ref}/advisor.png", f"advisor:race={race}", "Советник")
    roster = load_rows(ROOT / ROSTER)
    aliases = {v[2]: (k, v[0], v[1]) for k, v in RACES.items()}
    aliases["Монстры"] = ("ruinborn", "monster", "monsters")
    for line, item in enumerate(roster, 2):
        race, out, ref = aliases[item["race"]]
        cls, level = item["category"], item["level"]
        if cls not in CLASSES or int(level) not in range(1, 4 if race == "ruinborn" else 5):
            raise ValueError(f"Unexpected roster tuple at line {line}")
        reference = f"{REF}/{ref}/cards/{cls}_{min(int(level), 3)}.png"
        name = RUINBORN[cls][int(level)-1] if race == "ruinborn" else item["name_ru"]
        add(f"ART-U-{cls}-{out}-{level}", "unit", race, cls, level,
            f"{TARGET}/units/{out}/{cls}_{level}.webp", reference,
            f"{ROSTER}:L{line};race={item['race']};class={cls};level={level}", name)
    army = [x for x in expected.values() if x["family"] == "unit"]
    required = {(r, c, str(n)) for r in RACES for c in CLASSES for n in range(1, 5)}
    required |= {("ruinborn", c, str(n)) for c in CLASSES for n in range(1, 4)}
    if {(x["race_id"], x["class_id"], x["level"]) for x in army} != required or len(army) != 280:
        raise ValueError("Roster semantic tuple coverage drift")
    for cls in HEROES:
        for gender in ("MALE", "FEMALE"):
            add(f"ART-H-{cls}-{gender}", "hero", "shared", cls, gender,
                f"{TARGET}/heroes/{cls.lower()}_{gender.lower()}.webp", ("" if cls == "HIPPY" else f"{FACES}/{cls}_{gender}.png"),
                f"HeroClasses:{cls};gender={gender}", cls.replace("_", " ").title())
    return expected


def validate_image(row, path):
    errors = []
    try:
        result = subprocess.run(["magick", "identify", "-regard-warnings", "-format", "%m|%w|%h|%[channels]\n", str(path)], capture_output=True, text=True, check=True)
        lines = result.stdout.strip().splitlines()
        if len(lines) != 1:
            raise ValueError("one image required")
        fmt, width, height, channels = lines[0].split("|", 3)
        if fmt.upper() != row["format"].upper():
            errors.append("decoded format mismatch")
        if f"{width}x{height}" != row["size_px"]:
            errors.append("decoded dimensions mismatch")
        if row["alpha"] == "да" and not channels.split()[0].lower().endswith("a"):
            errors.append("decoded alpha channel missing")
    except (OSError, subprocess.CalledProcessError, ValueError) as exc:
        errors.append(f"image decode failed: {exc}")
    if row.get("status") in {"ACCEPTED", "INTEGRATED"}:
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        if digest != row.get("sha256"):
            errors.append("sha256 mismatch: accepted review is stale")
        for field in ("prompt_id", "review_note"):
            if not row.get(field, "").strip():
                errors.append(f"accepted asset missing {field}")
    return errors


def validate(rows, mode="manifest-only", root=ROOT):
    errors = []
    selected = [x for x in rows if x.get("family") in {"building", "unit", "hero"}]
    expected = expected_rows()
    ids = [x["id"] for x in selected]
    if set(ids) != set(expected) or len(ids) != len(set(ids)):
        errors.append("exact tuple coverage mismatch (missing, extra or duplicate IDs)")
    targets = set()
    rows_by_id = {row["id"]: row for row in selected}
    provenance = (root / "docs/art/ASSET_PROVENANCE.md")
    provenance_text = provenance.read_text() if provenance.exists() else ""
    # Existing unitDefs are evidence only; no stats or roster entries are created.
    pack = json.loads((ROOT / "packs/mylands/pack.json").read_text())
    unit_defs = {(x["category"], str(x["level"])): x for x in pack["unitDefs"]}
    for row in selected:
        label = row["id"]
        if label not in expected:
            continue
        exp = expected[label]
        for field, value in exp.items():
            if row.get(field) != value:
                errors.append(f"{label}: {field} mismatch")
        if not row.get("entity_display_name", "").strip():
            errors.append(f"{label}: entity_display_name missing")
        if row.get("status") not in STATUSES:
            errors.append(f"{label}: invalid status")
        if row["scope"] == "ACTIVE" and row.get("status") == "DEFERRED":
            errors.append(f"{label}: active row cannot be deferred")
        if row["scope"] == "REUSED" and row.get("status") != "REUSED":
            errors.append(f"{label}: reused visual must have REUSED status")
        if row["scope"] == "REUSED":
            source = rows_by_id.get(row.get("visual_reuse_of", ""))
            if source is None or source.get("scope") != "ACTIVE" or source.get("level") != "t1":
                errors.append(f"{label}: visual reuse source must be active tier one")
        target = root / row["target_path"]
        reference = root / row.get("reference_path", "")
        reference_root = root / (FACES if row.get("race_id") == "shared" and row["family"] == "hero" else REF)
        unresolved = exp["class_id"] == "HIPPY"
        if unresolved and (row.get("status") != "BLOCKED" or "unresolved reference" not in row.get("review_note", "")):
            errors.append(f"{label}: unresolved reference must remain BLOCKED")
        if not contained(target, root / TARGET) or (not unresolved and not contained(reference, reference_root)):
            errors.append(f"{label}: path containment violation")
            continue
        if not unresolved and not reference.is_file():
            errors.append(f"{label}: reference_path missing file")
        resolved = target.resolve()
        if resolved in targets and row["scope"] != "REUSED":
            errors.append(f"{label}: duplicate target path")
        if row["scope"] != "REUSED":
            targets.add(resolved)
        if row["family"] == "unit" and row.get("race_id") in RACES:
            definition = unit_defs.get((row.get("class_id"), row.get("level")))
            name = definition.get("names", {}).get(row["race_id"], {}).get("ru") if definition else None
            if name and name != row.get("entity_display_name"):
                errors.append(f"{label}: unitDefs name evidence mismatch")
        if row["family"] == "unit" and row.get("level") == "4" and "inherited visual reference" not in row.get("review_note", ""):
            errors.append(f"{label}: inherited visual reference must be explicit")
        if mode == "manifest-only":
            continue
        if not target.is_file():
            required = mode == "strict" and row["scope"] == "ACTIVE"
            if required or row.get("status") in {"GENERATED_PROTOTYPE", "REVIEWED", "ACCEPTED", "INTEGRATED"}:
                errors.append(f"{label}: missing output")
            continue
        errors.extend(f"{label}: {e}" for e in validate_image(row, target))
        if row.get("status") in {"MISSING", "BLOCKED", "DEFERRED"}:
            errors.append(f"{label}: output exists without generated status")
        if mode == "strict" and row["scope"] == "ACTIVE" and row.get("status") not in {"ACCEPTED", "INTEGRATED"}:
            errors.append(f"{label}: not accepted")
        if mode == "strict" and row["scope"] == "REUSED":
            source = rows_by_id.get(row["visual_reuse_of"])
            if source is not None and source.get("status") not in {"ACCEPTED", "INTEGRATED"}:
                errors.append(f"{label}: reused source is not accepted")
        if row.get("status") in {"ACCEPTED", "INTEGRATED"} or (mode == "strict" and row["scope"] == "ACTIVE"):
            if row["target_path"] not in provenance_text:
                errors.append(f"{label}: provenance missing target_path")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    modes = parser.add_mutually_exclusive_group(required=True)
    for mode in ("manifest-only", "partial", "strict"):
        modes.add_argument("--" + mode, dest="mode", action="store_const", const=mode)
    args = parser.parse_args()
    rows = load_rows()
    errors = validate(rows, args.mode)
    for error in errors:
        print(error, file=sys.stderr)
    selected = [x for x in rows if x["family"] in {"building", "unit", "hero"}]
    active = [x for x in selected if x.get("scope") == "ACTIVE"]
    reused = [x for x in selected if x.get("scope") == "REUSED"]
    deferred = [x for x in selected if x.get("scope") == "DEFERRED"]
    active_missing = sum(not (ROOT / x["target_path"]).is_file() for x in active)
    deferred_missing = sum(not (ROOT / x["target_path"]).is_file() for x in deferred)
    blocked = sum(x.get("status") == "BLOCKED" for x in active)
    print(f"MyLands sprite audit ({args.mode}): {len(selected)} inventory tuples; {len(active)} active ({active_missing} missing); {len(reused)} reused; {len(deferred)} deferred ({deferred_missing} missing); {blocked} active blocked references; {len(errors)} errors.")
    return bool(errors)


if __name__ == "__main__":
    sys.exit(main())

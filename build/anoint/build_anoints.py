"""Build the anoint table (passive notable -> three Liquid Emotions) from the
passive tree that Path of Building for PoE2 ships.

Every notable an amulet can be anointed with carries a "recipe" in the tree
export GGG publishes and Path of Building bundles: the three emotions, in
order, that the Instill bench takes. The table also keeps the notable's skill
id (the number the trade site's "Allocates #" enchant option uses, so an
anointed amulet can be matched whatever language the game runs in) and its
stat lines.

    python build/anoint/build_anoints.py                 fetch the latest tree and write the table
    python build/anoint/build_anoints.py --tree 0_5      a given tree version
    python build/anoint/build_anoints.py --file tree.json  build from a saved copy

After a game patch: wait until Path of Building has published the new tree
(a new src/TreeData/<version>/ folder), run the script with that version,
read the summary it prints (notables added, removed, recipe changes) and run
`go test ./internal/anoint/`. Output goes to internal/anoint/data/anoints.json
and is embedded in the app; nothing else needs to change unless GGG renames an
emotion (EMOTIONS below maps the recipe word to the item that is traded).

Schema of anoints.json:
    schema_version  int, bumped on an incompatible change
    source          where the recipes came from, tree_version, built (date)
    emotions        [{key, item, tier}]: recipe word -> traded item name, in
                    ascending value order
    notables        [{id, name, stats[], recipe[3]}]: id is the passive skill
                    id; recipe keeps the bench order and repeats
                    (["Contempt", "Suffering", "Suffering"] takes two
                    Concentrated Liquid Suffering).

The tree data belongs to Grinding Gear Games; see NOTICE.
"""
import argparse
import datetime
import json
import pathlib
import sys
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[2]
OUT = ROOT / 'internal' / 'anoint' / 'data' / 'anoints.json'
POB = 'https://raw.githubusercontent.com/PathOfBuildingCommunity/PathOfBuilding-PoE2/dev/src'
UA = 'MrW-Overlay-AnointData/0.1 (+https://github.com/kadircelebi/mrw-overlay-poe2)'
SCHEMA_VERSION = 1

# Recipe word -> the Liquid Emotion traded on the Currency Exchange, cheapest
# first. The "Ancient" variants are for Time-Lost jewels and are not used by
# the Instill bench.
EMOTIONS = [
    ('Ire', 'Diluted Liquid Ire', 'diluted'),
    ('Guilt', 'Diluted Liquid Guilt', 'diluted'),
    ('Greed', 'Diluted Liquid Greed', 'diluted'),
    ('Paranoia', 'Liquid Paranoia', 'liquid'),
    ('Envy', 'Liquid Envy', 'liquid'),
    ('Disgust', 'Liquid Disgust', 'liquid'),
    ('Despair', 'Liquid Despair', 'liquid'),
    ('Fear', 'Concentrated Liquid Fear', 'concentrated'),
    ('Suffering', 'Concentrated Liquid Suffering', 'concentrated'),
    ('Isolation', 'Concentrated Liquid Isolation', 'concentrated'),
    ('Contempt', 'Potent Liquid Contempt', 'potent'),
    ('Ferocity', 'Potent Liquid Ferocity', 'potent'),
    ('Melancholy', 'Potent Liquid Melancholy', 'potent'),
]


def fetch(url):
    req = urllib.request.Request(url, headers={'User-Agent': UA})
    with urllib.request.urlopen(req, timeout=60) as r:
        return r.read()


def latest_tree():
    text = fetch(POB + '/GameVersions.lua').decode('utf-8')
    for line in text.splitlines():
        line = line.strip()
        if line.startswith('treeVersionList'):
            return line.split('{', 1)[1].split('}', 1)[0].replace('"', '').replace(' ', '').split(',')[-1]
    sys.exit('no treeVersionList in GameVersions.lua')


def build(tree, version, source):
    known = {k for k, _, _ in EMOTIONS}
    notables = []
    for node in tree['nodes'].values():
        if not isinstance(node, dict) or not node.get('recipe'):
            continue
        recipe = node['recipe']
        unknown = [w for w in recipe if w not in known]
        if unknown:
            sys.exit(f'{node.get("name")}: unknown emotion(s) {unknown}; add them to EMOTIONS')
        if len(recipe) != 3:
            sys.exit(f'{node.get("name")}: recipe of {len(recipe)} emotions')
        notables.append({
            'id': int(node['skill']),
            'name': node['name'].strip(),
            'stats': [s.strip() for s in node.get('stats', []) if s.strip()],
            'recipe': recipe,
        })
    notables.sort(key=lambda n: (n['name'].lower(), n['id']))
    return {
        'schema_version': SCHEMA_VERSION,
        'source': {
            'url': source,
            'tree_version': version,
            'built': datetime.date.today().isoformat(),
            'license': 'game data (c) Grinding Gear Games, via Path of Building Community (PoE2)',
        },
        'emotions': [{'key': k, 'item': item, 'tier': tier} for k, item, tier in EMOTIONS],
        'notables': notables,
    }


def report(old, new):
    before = {n['id']: n for n in (old or {}).get('notables', [])}
    after = {n['id']: n for n in new['notables']}
    added = [after[i]['name'] for i in after.keys() - before.keys()]
    removed = [before[i]['name'] for i in before.keys() - after.keys()]
    changed = [after[i]['name'] for i in after.keys() & before.keys() if after[i]['recipe'] != before[i]['recipe']]
    print(f'{len(after)} notables (tree {new["source"]["tree_version"]})')
    for label, names in (('added', added), ('removed', removed), ('recipe changed', changed)):
        if names:
            print(f'  {label} ({len(names)}): ' + ', '.join(sorted(names)[:40]) + (' ...' if len(names) > 40 else ''))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--tree', help='tree version, e.g. 0_5 (default: the latest Path of Building lists)')
    ap.add_argument('--file', help='build from a saved tree.json instead of fetching')
    args = ap.parse_args()
    version = args.tree or (None if args.file else latest_tree())
    if args.file:
        raw, source = pathlib.Path(args.file).read_bytes(), args.file
        version = version or 'unknown'
    else:
        source = f'{POB}/TreeData/{version}/tree.json'
        raw = fetch(source)
    table = build(json.loads(raw), version, source)
    old = json.loads(OUT.read_text('utf-8')) if OUT.exists() else None
    report(old, table)
    OUT.parent.mkdir(parents=True, exist_ok=True)
    OUT.write_text(json.dumps(table, ensure_ascii=False, indent=1) + '\n', 'utf-8')
    print(f'wrote {OUT.relative_to(ROOT)}')


if __name__ == '__main__':
    main()

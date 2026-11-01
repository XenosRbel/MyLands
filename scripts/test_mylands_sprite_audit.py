import copy
import hashlib
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

try:
    from scripts import check_mylands_sprite_audit as audit
except ImportError:
    audit = None


class SpriteAuditTests(unittest.TestCase):
    def setUp(self):
        self.assertIsNotNone(audit, "sprite audit checker must exist")
        self.rows = audit.load_rows()

    def check_bad(self, rows, text):
        self.assertTrue(any(text in e for e in audit.validate(rows)), text)

    def test_exact_expected_tuples_cover_all_races_classes_levels_and_states(self):
        self.assertEqual(audit.validate(self.rows), [])
        self.assertEqual(len(audit.expected_rows()), 1916)
        bad = copy.deepcopy(self.rows)
        bad[0]['level'] = 'invalid'
        self.check_bad(bad, 'level')
        bad = self.rows[1:] + [self.rows[1]]
        self.check_bad(bad, 'coverage')

    def test_requires_exact_reference_path_and_roster_locator(self):
        row = next(x for x in self.rows if x['family'] == 'unit')
        for field in ('reference_path', 'reference_locator', 'entity_display_name', 'race_id', 'inherited_visual_reference'):
            bad = copy.deepcopy(self.rows)
            next(x for x in bad if x['id'] == row['id'])[field] = 'wrong'
            self.check_bad(bad, field)

    def test_rejects_path_escape_after_resolution(self):
        for field in ('target_path', 'reference_path'):
            bad = copy.deepcopy(self.rows)
            bad[0][field] = '../escape.png'
            self.check_bad(bad, 'containment')
        with tempfile.TemporaryDirectory() as temp:
            base = Path(temp)
            (base / 'safe').mkdir()
            (base / 'outside').mkdir()
            (base / 'safe/link').symlink_to(base / 'outside', target_is_directory=True)
            self.assertFalse(audit.contained(base / 'safe/link/a.png', base / 'safe'))
            self.assertFalse(audit.contained(base / 'safe/../outside/a.png', base / 'safe'))

    def test_rejects_duplicate_target_paths(self):
        bad = copy.deepcopy(self.rows)
        bad[1]['target_path'] = bad[0]['target_path']
        self.check_bad(bad, 'duplicate target')

    def test_requires_14_shared_hero_gender_pairs_and_8_advisors(self):
        heroes = [x for x in self.rows if x['family'] == 'hero']
        self.assertEqual(sum(x['race_id'] == 'shared' for x in heroes), 28)
        self.assertEqual(sum(x['class_id'] == 'advisor' for x in heroes), 8)
        self.check_bad([x for x in self.rows if x != heroes[0]], 'coverage')

    def test_monster_rows_use_original_ruinborn_names(self):
        monsters = [x for x in self.rows if x.get('race_id') == 'ruinborn']
        self.assertEqual(len(monsters), 24)
        bad = copy.deepcopy(self.rows)
        next(x for x in bad if x.get('race_id') == 'ruinborn')['entity_display_name'] = 'Old monster'
        self.check_bad(bad, 'entity_display_name')

    @unittest.skipUnless(shutil.which('magick'), 'ImageMagick required')
    def test_rejects_stale_hash_for_accepted_asset(self):
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp) / 'asset.webp'
            subprocess.run(['magick', '-size', '128x128', 'xc:none', str(path)], check=True)
            row = {'format': 'WebP', 'size_px': '128x128', 'alpha': 'да', 'status': 'ACCEPTED', 'sha256': '0'*64, 'prompt_id': 'p1', 'review_note': 'accepted'}
            self.assertTrue(any('sha256' in e for e in audit.validate_image(row, path)))
            row['sha256'] = hashlib.sha256(path.read_bytes()).hexdigest()
            self.assertEqual(audit.validate_image(row, path), [])

    @unittest.skipUnless(shutil.which('magick'), 'ImageMagick required')
    def test_decodes_format_dimensions_and_alpha(self):
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp) / 'disguised.webp'
            subprocess.run(['magick', '-size', '12x10', 'xc:red', 'PNG24:' + str(path)], check=True)
            row = {'format': 'WebP', 'size_px': '128x128', 'alpha': 'да', 'status': 'GENERATED_PROTOTYPE'}
            errors = audit.validate_image(row, path)
            for field in ('format', 'dimensions', 'alpha'):
                self.assertTrue(any(field in e for e in errors), errors)
            subprocess.run(['magick', '-size', '128x128', 'xc:gray', '-colorspace', 'Gray', 'PNG:' + str(path)], check=True)
            self.assertTrue(any('alpha' in e for e in audit.validate_image(row, path)))
            path.write_bytes(b'not an image')
            self.assertTrue(any('decode' in e for e in audit.validate_image(row, path)))

    def test_modes_preserve_missing_outputs_and_reject_blockers(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            for reference_root in (audit.REF, audit.FACES):
                link = root / reference_root
                link.parent.mkdir(parents=True, exist_ok=True)
                link.symlink_to(audit.ROOT / reference_root, target_is_directory=True)
            self.assertEqual(audit.validate(self.rows, 'partial', root), [])
            strict = audit.validate(self.rows, 'strict', root)
            self.assertEqual(sum('missing output' in e for e in strict), 1916)
        bad = copy.deepcopy(self.rows)
        next(x for x in bad if x.get('class_id') == 'HIPPY')['status'] = 'ACCEPTED'
        self.check_bad(bad, 'unresolved reference must remain BLOCKED')


if __name__ == '__main__':
    unittest.main()

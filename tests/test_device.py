import hashlib
import shutil
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import device_ops as ops


class Lifecycle(unittest.TestCase):
    """Use a temporary device filesystem. Never execute adb or signal a host process."""
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.base = Path(temp.name).resolve()
        self.root = self.base / 'xya-ai'
        self.hook = self.base / 'boot.sh'
        self.binary = self.base / 'build'
        self.binary.write_bytes(b'#!/bin/sh\nexit 0\n')
        changes = patch.multiple(ops, ROOT=str(self.root), HOOK=str(self.hook),
                                 OWNER='true', BINARY=self.binary)
        changes.start()
        self.addCleanup(changes.stop)
        self.dev = ops.Device(self.shell, self.upload)
        self.dev.doctor = lambda size=0: self.root.exists()
        self.dev.stop = lambda: None
        self.dev.start = lambda: None

    def shell(self, cmd):
        if cmd.startswith('pidof '):
            return 'YES'
        cmd = cmd.replace('sha256sum original-boot.sh', 'shasum -a 256 original-boot.sh') if not shutil.which('sha256sum') else cmd
        return subprocess.run(['sh', '-c', cmd], cwd=self.base, text=True,
                              capture_output=True).stdout.strip()

    def upload(self, name, data):
        path = self.root / name
        path.write_bytes(data)
        path.chmod(0o700)

    def install(self):
        self.dev.install()
        self.upload('key', b'test-only')
        self.upload('memory.json', b'{}')

    def test_install_and_refuse_overwrite(self):
        self.install()
        with self.assertRaises(RuntimeError):
            self.dev.install()
        self.assertTrue((self.root / 'key').is_file())

    def test_failed_install(self):
        self.binary.write_bytes(b'#!/bin/sh\nexit 1\n')
        with self.assertRaises(RuntimeError):
            self.dev.install()
        self.assertFalse(self.root.exists())
        self.assertEqual(len(list(self.base.glob('xya-ai.backup-*'))), 1)

    def test_upgrade_rollback(self):
        self.install()
        old = self.binary.read_bytes()
        self.binary.write_bytes(old+b'# next\n')
        self.dev.switch(True)
        self.assertEqual((self.root/'assistant').read_bytes(), self.binary.read_bytes())
        self.dev.switch(False)
        self.assertEqual((self.root/'assistant').read_bytes(), old)
        self.assertEqual((self.root/'memory.json').read_bytes(), b'{}')

    def test_bad_start_restores_binary(self):
        self.install()
        old = self.binary.read_bytes()
        self.binary.write_bytes(old+b'# bad\n')
        with patch.object(self.dev, 'start', side_effect=[RuntimeError(), None]) as start:
            with self.assertRaisesRegex(RuntimeError, '已恢复'):
                self.dev.switch(True)
            self.assertEqual(start.call_count, 2)
        self.assertEqual((self.root/'assistant').read_bytes(), old)

    def test_uninstall_preserves_data(self):
        self.install()
        self.dev.uninstall()
        self.assertEqual(next(self.base.glob('xya-ai.backup-*/key')).read_bytes(), b'test-only')

    def test_hook_safety(self):
        self.install()
        original = self.root / 'original-boot.sh'
        original.write_text('#!/bin/sh\n')
        self.hook.write_text('#!/bin/sh\n# xya-ai start\n')
        contents = self.hook.read_text()
        (self.root / 'installed-boot.sha').write_text(''.join(
            hashlib.sha256(x.read_bytes()).hexdigest() + '  ' + (x.name if x == original else str(x)) + '\n'
            for x in (original, self.hook)))
        self.hook.write_text(contents + '# external change\n')
        with self.assertRaises(RuntimeError):
            self.dev.uninstall()
        self.assertIn('external', self.hook.read_text())
        self.hook.write_text(contents)
        self.dev.uninstall()
        self.assertEqual(self.hook.read_text(), '#!/bin/sh\n')

    def test_diagnostic(self):
        for report in ('FAIL wlan0\nFREE 30000\nFRESH', 'FREE 10\nFRESH'):
            dev = ops.Device(lambda _: report+'\nLV_OK', self.upload)
            with self.assertRaises(RuntimeError):
                dev.doctor(6000000)

    def test_generated_shell_syntax(self):
        def syntax(cmd):
            subprocess.run(['sh', '-n', '-c', cmd], check=True)
            return 'FREE 30000\nFRESH\nLV_OK'
        dev = ops.Device(syntax, self.upload)
        dev.doctor()
        dev.start()
        dev.stop()

class CLI(unittest.TestCase):
    def test_device_selection(self):
        import os
        with tempfile.TemporaryDirectory() as tmp:
            adb = Path(tmp) / 'adb'
            adb.write_text("""#!/bin/sh
if [ "$1" = devices ]; then
    printf 'List of devices attached\\nfirst device\\nsecond device\\n'
elif [ "$2" = second ] && [ "$3" = shell ]; then
    case "$4" in
      *uname*) echo aarch64 ;;
      *FREE*) printf 'FREE 25000\\nFRESH\\nLV_OK\\n' ;;
      *) exit 1 ;;
    esac
else
    exit 1
fi
""")
            adb.chmod(0o700)
            env = dict(os.environ, ADB=str(adb), ANDROID_SERIAL='')
            result = subprocess.run(['./xiaoya-ai', 'doctor'], env=env, text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('ANDROID_SERIAL', result.stderr)
            env['ANDROID_SERIAL'] = 'second'
            result = subprocess.run(['./xiaoya-ai', 'doctor'], env=env, text=True, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn('DEVICE_CHECK_OK', result.stdout)

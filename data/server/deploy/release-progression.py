"""Apply an already uploaded, validated release; never copy account/role data."""
import datetime
import hashlib
import json
import pathlib
import shutil
import subprocess
import sys
import tarfile
import time
import urllib.request

stage = pathlib.Path(sys.argv[1]).resolve()
assert stage.parent == pathlib.Path('/data') and stage.name.startswith('progression-release-')
target = pathlib.Path('/data/server')
unit = pathlib.Path('/etc/systemd/system/shiguang.service')
parts = ['game', 'gateway', 'pkg', 'proto', 'go.mod', 'go.sum', 'README.md']
catalog = stage / 'server/pkg/gameconfig/data'
manifest = json.loads((catalog / 'manifest.json').read_text())
for row in manifest['tables']:
    path = (catalog / row['file']).resolve()
    assert path.parent == catalog and hashlib.sha256(path.read_bytes()).hexdigest() == row['sha256']
stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%d-%H%M%S')
backup = pathlib.Path('/data/backups') / ('progression-' + stamp)
backup.mkdir(mode=0o700)
shutil.copy2(unit, backup / 'shiguang.service')
with tarfile.open(backup / 'server.tar.gz', 'w:gz') as archive:
    for part in parts + ['bin']:
        if (target / part).exists():
            archive.add(target / part, arcname=part)
rollback = f'''#!/bin/sh
set -eu
systemctl stop shiguang.service
tar -xzf {backup}/server.tar.gz -C /data/server
cp {backup}/shiguang.service /etc/systemd/system/shiguang.service
systemctl daemon-reload
systemctl start shiguang.service
curl --fail http://127.0.0.1:18880/health
'''
(backup / 'rollback.sh').write_text(rollback)
(backup / 'rollback.sh').chmod(0o700)
subprocess.run(['systemctl', 'stop', 'shiguang.service'], check=True)
try:
    for part in parts:
        source = stage / 'server' / part
        if source.is_dir():
            shutil.copytree(source, target / part, dirs_exist_ok=True)
        else:
            shutil.copy2(source, target / part)
    shutil.copy2(stage / 'shiguang-progression-linux', target / 'bin/shiguang.next')
    (target / 'bin/shiguang.next').chmod(0o755)
    (target / 'bin/shiguang.next').replace(target / 'bin/shiguang')
    lines = unit.read_text().splitlines()
    assert sum(line.startswith('ExecStart=') for line in lines) == 1
    lines = [line + ' -progression' if line.startswith('ExecStart=') and ' -progression' not in line else line for line in lines]
    unit.write_text('\n'.join(lines) + '\n')
    subprocess.run(['systemctl', 'daemon-reload'], check=True)
    subprocess.run(['systemctl', 'start', 'shiguang.service'], check=True)
    for attempt in range(20):
        try:
            with urllib.request.urlopen('http://127.0.0.1:18880/health', timeout=2) as response:
                assert json.load(response)['status'] == 'ok'
            break
        except Exception:
            if attempt == 19:
                raise
            time.sleep(1)
except Exception:
    subprocess.run([str(backup / 'rollback.sh')], check=True)
    raise
print(json.dumps({'status': 'deployed', 'tables': len(manifest['tables']), 'backup': str(backup)}))

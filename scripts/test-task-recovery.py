#!/usr/bin/env python3
"""Run destructive failure scenarios only in a disposable, port-free Compose project."""
import json
import os
from pathlib import Path
import runpy
import secrets
import shutil
import subprocess
import tempfile
import time

from env import service_environment

ROOT = Path(__file__).resolve().parents[1]
INFRA = ('mysql', 'redis', 'rabbitmq')
APPS = ('worker', 'scheduler')


def isolated_stack(directory):
    init = runpy.run_path(str(ROOT / 'scripts/init-env.py'))
    shutil.copy(ROOT / '.env.example', directory)
    init['initialize'](directory)
    keys = init['entries']((directory / '.env').read_text())
    env = {k: v for k, v in os.environ.items() if k not in keys and not k.startswith('COMPOSE_')}
    env.update(WORKER_REPLICAS='2', SCHEDULER_REPLICAS='2', TZ='UTC',
               REDIS_PASSWORD=secrets.token_urlsafe(24))
    project = 'goseed-recovery-' + secrets.token_hex(6)
    print('Test project', project)
    base = ['docker', 'compose', '--env-file', str(directory / '.env'), '-p', project, '-f']
    raw = subprocess.check_output([*base, str(ROOT / 'deploy/compose/compose.yaml'),
                                   'config', '--format', 'json'], env=env)
    source = json.loads(raw)['services']
    services = {name: source[name] for name in (*INFRA, *APPS)}
    volumes = {}
    for service in services.values():
        service.pop('ports', None)
        service.pop('networks', None)
        if 'container_name' in service:
            raise RuntimeError('Cannot isolate a fixed container name')
        if service.get('environment', {}).get('LOG_MODE') == 'file':
            # Disposable fixtures must not mount the checkout's real logs.
            service['environment']['LOG_MODE'] = 'console'
            service['volumes'] = [v for v in service.get('volumes', [])
                                  if v['target'] not in ('/app/logs/worker', '/app/logs/scheduler')]
        for mount in service.get('volumes', []):
            if mount['type'] != 'volume':
                raise RuntimeError('Recovery tests require project-scoped named volumes')
            volumes[mount['source']] = {}
    # Migrate once with the owning domain's command. No RPC process or
    # token material is required by the isolated task deployment.
    rpc = source['system-rpc']
    services['migrate'] = {
        'build': rpc['build'],
        'environment': service_environment(rpc['environment'], 'system-command'),
        'entrypoint': ['/app/systemctl'],
        'command': ['-f', 'services/system/rpc/etc/system.yaml', 'migrate'],
    }
    # Reuse the stack's Alpine image to seed and inspect the shared volume.
    # This one-off service has no network, credentials or host bind mounts.
    services['objects'] = {'image': services['redis']['image'], 'network_mode': 'none',
                           'user': '65532:65532', 'entrypoint': ['sh', '-ec'],
                           'volumes': [{'type': 'volume', 'source': 'files-data', 'target': '/objects',
                                        'volume': {'nocopy': True}}]}
    # Compose will interpolate the normalized configuration a second time.
    for command in (services['mysql']['healthcheck']['test'], services['redis']['healthcheck']['test'],
                    services['redis']['command']):
        command[-1] = command[-1].replace('$$', '$').replace('$', '$$')
    path = directory / 'compose.json'
    path.write_text(json.dumps({'services': services, 'volumes': volumes}))

    def compose(*args, sql=None):
        return subprocess.run([*base, str(path), *args], input=sql, env=env, text=True,
                              stdout=subprocess.PIPE, check=True).stdout.strip()

    return compose


def exercise(compose):
    def sql(statement, *, admin=False):
        client = 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -NB -u"$MYSQL_USER" "$MYSQL_DATABASE"'
        if admin:
            client = 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -NB -uroot "$MYSQL_DATABASE"'
        return compose('exec', '-T', 'mysql', 'sh', '-c', client, sql=statement)

    def expect(query, expected, timeout=45):
        deadline = time.monotonic() + timeout
        while True:
            actual = sql(query)
            if actual == expected:
                return
            if time.monotonic() >= deadline:
                raise RuntimeError(f'{query} expected {expected!r}, got {actual!r}')
            time.sleep(0.6)

    def plan(name):
        sql(f"""INSERT INTO schedules (name,kind,cron,misfire,enabled,next_run_at)
                VALUES ('{name}','system.upload_cleanup.v1',CONCAT('0 ',HOUR(UTC_TIMESTAMP()
                + INTERVAL 2 HOUR),' * * *'),'once',1,UTC_TIMESTAMP()-INTERVAL 2 MINUTE)""")

    def state(name):
        return f"""SELECT COUNT(*),MIN(t.status),SUM(t.attempts),COUNT(o.task_id)
                   FROM tasks t LEFT JOIN task_outbox o ON o.task_id=t.id
                   WHERE t.schedule_name='{name}'"""

    def replicas():
        compose('up', '-d', '--wait', '--wait-timeout', '120', *APPS)
        for name in APPS:
            if len(compose('ps', '-q', name).splitlines()) != 2:
                raise RuntimeError(f'Expected two healthy {name} containers')

    compose('build', 'migrate', *APPS)
    compose('up', '-d', '--wait', '--wait-timeout', '150', *INFRA)
    compose('run', '--rm', '--no-deps', '-T', 'migrate')
    sql('UPDATE schedules SET enabled=0 WHERE builtin=1')
    replicas()
    replicas()
    plan('concurrent')
    expect(state('concurrent'), '1\tsucceeded\t1\t0')
    print('PASS repeated up, two schedulers and two workers, one execution per slot')

    compose('stop', 'rabbitmq')
    plan('broker')
    expect(state('broker'), '1\tpending\t0\t1')
    compose('up', '-d', '--wait', '--no-deps', 'rabbitmq')
    expect(state('broker'), '1\tsucceeded\t1\t0', 90)
    print('PASS RabbitMQ outage, durable pending task, automatic delivery after reconnect')

    compose('stop', 'redis')
    plan('lock')
    time.sleep(8)  # Longer than one scheduler scan interval.
    expect("SELECT COUNT(*) FROM tasks WHERE schedule_name='lock'", '0', 0)
    compose('up', '-d', '--wait', '--no-deps', 'redis')
    expect(state('lock'), '1\tsucceeded\t1\t0')
    print('PASS Redis outage, no unlocked registration, one catch-up')

    def objects(script):
        return compose('run', '--rm', '--no-deps', '-T', 'objects',
                       'cd /objects; test -w . || { id >&2; ls -ldn . >&2; exit 1; }; ' + script)

    objects("""mkdir 20260101
               for n in $(seq 1 100); do printf x > "20260101/$(printf '%032x' "$n")"; done
               test "$(find 20260101 -type f | wc -l)" -eq 100""")

    # Delay file updates only in the test schema so the kill lands mid-batch.
    # Never edit task leases or advance the database clock to fake recovery.
    sql("""INSERT INTO files (owner_id,name,object_key,size,content_type,status,source,created_at,updated_at)
           WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<100)
           SELECT 0,CONCAT(n,'.txt'),CONCAT('20260101/',LPAD(LOWER(HEX(n)),32,'0')),1,'text/plain',
                  'pending','upload',UTC_TIMESTAMP()-INTERVAL 26 HOUR,UTC_TIMESTAMP() FROM seq""")
    sql('CREATE TRIGGER slow_cleanup BEFORE UPDATE ON files FOR EACH ROW DO SLEEP(0.08)', admin=True)
    plan('crash')
    expect("SELECT COUNT(*)>0 FROM files WHERE status='deleted'", '1')
    interrupted = time.monotonic()
    compose('kill', '-s', 'SIGKILL', 'worker')
    expect(state('crash'), '1\trunning\t1\t1', 0)
    sql('DROP TRIGGER slow_cleanup', admin=True)
    processed = int(sql("SELECT COUNT(*) FROM files WHERE status='deleted'"))
    if not 0 < processed < 100:
        raise RuntimeError('Failed to interrupt the cleanup batch')
    print(f'Worker interrupted after {processed}/100, waiting for real lease expiry')
    compose('up', '-d', '--wait', '--no-deps', '--force-recreate', 'worker')
    expect(state('crash'), '1\trunning\t1\t1', 0)
    expect(state('crash'), '1\tsucceeded\t2\t0', 180)
    elapsed = time.monotonic() - interrupted
    if elapsed < 90:
        raise RuntimeError(f'Unexpected takeover after only {elapsed:.1f}s')
    objects("""test -d 20260101 && test -z "$(find 20260101 -type f)" """)
    expect("SELECT COUNT(*) FROM files WHERE status='deleted' AND delete_owner='' "
           "AND delete_until IS NULL AND deferred_by=0", '100')
    replicas()
    expect('SELECT COUNT(*) FROM task_outbox', '0')
    expect("SELECT COUNT(*),SUM(attempts),SUM(status='succeeded') FROM tasks", '4\t5\t4')
    print(f'PASS crash, attempt 2 after {elapsed:.1f}s, 100/100 objects removed, 4 unique tasks, empty outbox')


def main():
    with tempfile.TemporaryDirectory(prefix='goseed-recovery-') as tmp:
        compose = isolated_stack(Path(tmp))
        try:
            exercise(compose)
        finally:
            compose('down', '--volumes', '--rmi', 'local', '--remove-orphans')


if __name__ == '__main__':
    main()

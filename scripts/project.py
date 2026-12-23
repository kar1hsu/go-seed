"""Resolve one local deployment per checkout, independent of the invoking shell."""
import errno
import hashlib
import ipaddress
import os
from pathlib import Path
import re
import shlex
import socket

ROOT = Path(__file__).resolve().parents[1]
ENV_FILE = '.env.mini'
MINI = ENV_FILE == '.env.mini'
DEFAULT_NAME = 'goseed'
DEFAULT_MODULE = 'github.com/kar1hsu/go-seed'
# Default namespaces, legacy cookie prefix and reserved database/broker accounts.
RESERVED_NAMES = {'app', 'mini', 'root', 'guest'}
# Keep the last slot for a future service. The two editions never share a block.
PORTS = ('GATEWAY_PORT', 'WEB_PORT', 'ADMIN_API_PORT', 'APP_API_PORT',
         'MYSQL_PORT', 'REDIS_PORT', 'SYSTEM_RPC_PORT', 'MEMBER_RPC_PORT',
         'SYSTEM_WORKER_PORT', 'SYSTEM_SCHEDULER_PORT', 'GRAFANA_PORT',
         'LOKI_PORT', 'TEMPO_PORT', 'OTLP_GRPC_PORT', 'RABBITMQ_PORT')


def entries(text):
    result = {}
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith('#'):
            continue
        key, sep, value = line.partition('=')
        if not sep or not re.fullmatch(r'[A-Z][A-Z0-9_]*', key):
            raise SystemExit(f'Invalid {ENV_FILE} entry (expected KEY=value)')
        try:
            values = shlex.split(value, comments=True)
        except ValueError:
            raise SystemExit(f'Invalid quoting for {key} in {ENV_FILE}.')
        if len(values) > 1:
            raise SystemExit(f'Quote spaces in {ENV_FILE} value: {key}')
        if key in ('PROJECT_NAME', 'INGRESS_PREFIX') and key in result:
            raise SystemExit(f'Duplicate {key} in {ENV_FILE}.')
        result[key] = values[0] if values else ''
    return result


def module_name(root):
    path = root / 'go.mod'
    if not path.is_file():
        return DEFAULT_NAME
    match = re.search(r'^\s*module\s+"?([^"\s]+)', path.read_text(), re.M)
    if not match or match[1] == DEFAULT_MODULE:
        return DEFAULT_NAME
    module = re.sub(r'/v[0-9]+$', '', match[1])
    slug = re.sub('[^a-z0-9]+', '-', module.split('/')[-1].lower()).strip('-')
    if not slug or not slug[0].isalpha():
        slug = ('p-' + slug).rstrip('-')
    if len(slug) > 20 or slug == DEFAULT_NAME or slug in RESERVED_NAMES or slug.endswith('-mini'):
        slug = slug[:11].rstrip('-') + '-' + hashlib.sha256(module.encode()).hexdigest()[:8]
    return slug


def compose_name(base):
    # 20 + "-mini" + "_member" fits MySQL's 32-character account name.
    if (not re.fullmatch(r'[a-z][a-z0-9]*(?:-[a-z0-9]+)*', base) or len(base) > 20
            or base.endswith('-mini') or base in RESERVED_NAMES):
        raise SystemExit('Invalid PROJECT_NAME. Use 1-20 lowercase letters, digits and single hyphens, '
                         'starting with a letter. app, mini, root, guest and the -mini suffix are reserved.')
    return base + ('-mini' if MINI else '')


def project_name(root, existing, requested=''):
    # Old installations (including renamed modules) already have named volumes.
    # Never adopt a new identity just because go.mod or the shell changed.
    saved = existing.get('PROJECT_NAME')
    if not saved and (existing.get('ADMIN_TOKEN_PRIVATE_KEY') or existing.get('MEMBER_TOKEN_PRIVATE_KEY')):
        saved = DEFAULT_NAME
    if requested and saved and saved != requested:
        raise SystemExit(f'{ENV_FILE} belongs to {saved}. Use a separate checkout for another PROJECT_NAME.')
    name = saved or requested or module_name(root)
    compose_name(name)
    return name


def validate_prefix(prefix):
    try:
        network = ipaddress.IPv4Network(prefix + '.0/28')
        if any(network.subnet_of(ipaddress.IPv4Network(block))
               for block in ('10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16')):
            return
    except ValueError:
        pass
    raise SystemExit('Invalid INGRESS_PREFIX. Use three private IPv4 octets, for example 10.231.17.')


def available(number):
    # A first install can skip a block already occupied by another checkout.
    with socket.socket() as sock:
        try:
            sock.bind(('127.0.0.1', number))
        except OSError as err:
            if err.errno == errno.EADDRINUSE:
                return False
            raise
    return True


def allocate(project):
    # 375 blocks per edition in 20000..31999. Persist the selected ports in
    # dotenv; a restart must never silently change a published address.
    first = int.from_bytes(hashlib.sha256(project.encode()).digest()[:4], 'big')
    for offset in range(375):
        slot = ((first + offset) % 375) * 2 + int(MINI)
        start = 20000 + slot * 16
        ports = {key: str(start + i) for i, key in enumerate(PORTS) if not (MINI and key == 'RABBITMQ_PORT')}
        if all(available(int(port)) for port in ports.values()):
            return {**ports, 'INGRESS_PREFIX': f'10.{240 + slot // 250}.{slot % 250}'}
    raise SystemExit('No free local port block. Check running projects.')


def local_defaults(root, template, existing):
    base = project_name(root, existing, os.getenv('PROJECT_NAME', ''))
    project = compose_name(base)
    defaults = dict(template, PROJECT_NAME=base)
    # Only rebase untouched example values during initial setup. Never replace
    # a previously generated port, database name, origin, or credential.
    initial = not any(existing.get(k) for k in ('ADMIN_TOKEN_PRIVATE_KEY', 'MEMBER_TOKEN_PRIVATE_KEY'))
    if base != DEFAULT_NAME:
        sql = project.replace('-', '_')
        defaults.update(APP_NAMESPACE=project, MYSQL_USER=sql, MYSQL_DATABASE=sql + '_system',
                        MEMBER_MYSQL_USER=sql + '_member', MEMBER_MYSQL_DATABASE=sql + '_member',
                        QUEUE_NAME=sql + '_dev_system', GRAFANA_COOKIE_NAME=project + '_grafana_session')
        if not MINI:
            defaults['RABBITMQ_USER'] = sql
        if initial or any(not existing.get(key) for key in (*PORTS, 'INGRESS_PREFIX') if key in template):
            defaults.update(allocate(project))
    inherited = {key for key in existing if initial and existing[key] == template.get(key)}
    values = {**defaults, **{k: v for k, v in existing.items() if k not in inherited and v}}
    validate_prefix(values['INGRESS_PREFIX'])
    if MINI:
        defaults['QUEUE_PORT'] = values['REDIS_PORT']
    for domain, keys in [('ADMIN', ('WEB_PORT', 'GATEWAY_PORT', 'ADMIN_API_PORT')),
                         ('MEMBER', ('GATEWAY_PORT', 'APP_API_PORT'))]:
        defaults[domain + '_ALLOWED_ORIGINS'] = ','.join(
            f'http://{host}:{values[key]}' for key in keys for host in ('127.0.0.1', 'localhost'))
    return defaults, inherited

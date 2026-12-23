#!/usr/bin/env python3
"""Provision only the GoSeed development member database on our Compose MySQL."""
import re
import subprocess
from pathlib import Path
from compose import checked, docker_env
from env import environment
root = Path(__file__).resolve().parents[1]
env = environment()
database, user, password = (env[key] for key in ('MEMBER_MYSQL_DATABASE','MEMBER_MYSQL_USER','MEMBER_MYSQL_PASSWORD'))
if not re.fullmatch(r'[a-z][a-z0-9_]{0,56}_member', database) or not re.fullmatch(r'[a-z][a-z0-9_]{0,24}_member', user):
    raise SystemExit('Use lower-case <project>_member identifiers for the member database and user')
if database == env['MYSQL_DATABASE'].lower() or user == env['MYSQL_USER'].lower() or len(password) < 20:
    raise SystemExit('Member requires its own database, user and password; run make init')
def quote(value):
    return "'" + value.replace('\\', '\\\\').replace("'", "''") + "'"
sql = f"CREATE DATABASE IF NOT EXISTS `{database}` CHARACTER SET utf8mb4;\nCREATE USER IF NOT EXISTS {quote(user)}@'%' IDENTIFIED BY {quote(password)};\nGRANT ALL PRIVILEGES ON `{database}`.* TO {quote(user)}@'%';\n"
command = [*checked(env, maintenance=True), 'exec','-T','-e','MYSQL_PWD','mysql','mysql','-uroot']
result = subprocess.run(command, input=sql, text=True, cwd=root, env=docker_env(env, MYSQL_PWD=env['MYSQL_ROOT_PASSWORD']), stdout=subprocess.PIPE, stderr=subprocess.PIPE)
if result.returncode:
    raise SystemExit('Member database provisioning failed; check the GoSeed MySQL instance and credentials')
print('Member development database and dedicated account are ready; existing passwords preserved.')

#!/usr/bin/env python3
from pathlib import Path
import subprocess
import sys
from compose import checked, docker_env
from env import environment, service_environment
root = Path(__file__).resolve().parents[1]
args = sys.argv[1:]
env = environment()
if args and args[0] == '--compose':
    args = args[1:]
    command = [*checked(env, maintenance=True), 'run','--rm','--no-deps','-e','REDIS_PASSWORD=','-e','MEMBER_TOKEN_PUBLIC_KEY=','-e','MEMBER_TOKEN_PRIVATE_KEY=','-e','MEMBER_REFRESH_KEY=','--entrypoint','/app/memberctl','member-rpc']
    env = docker_env(env)
else:
    command = ['go','run','./services/member/cmd/member']
    env = service_environment(env, 'member-command')
subprocess.run(command + ['-f','services/member/rpc/etc/member.yaml'] + args, cwd=root, env=env, check=True)

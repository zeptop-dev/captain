#!/usr/bin/env python3
"""Opt-in native integration: real Captain + bosun, isolated monitor-only data.
CAPTAIN_BIN and BOSUN_BIN must point at binaries built from the same task.
No installed service, external panel, firewall or production configuration is used.
"""
import contextlib
import http.cookiejar
import http.server
import http.client
import threading
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request


def wait_for(fn, seconds=30):
    deadline = time.monotonic() + seconds
    last = None
    while time.monotonic() < deadline:
        try:
            last = fn()
            if last:
                return last
        except (OSError, ValueError):
            pass
        time.sleep(0.2)
    raise AssertionError('condition timed out')


def main():
    captain = os.environ['CAPTAIN_BIN']
    bosun = os.environ['BOSUN_BIN']
    processes = []
    with tempfile.TemporaryDirectory(prefix='channels-', dir='/tmp') as tmp:
        root = Path(tmp)
        (root / 'panel').mkdir()
        with contextlib.closing(socket.socket()) as sock:
            sock.bind(('127.0.0.1', 0))
            port = sock.getsockname()[1]
        origin = 'http://127.0.0.1:' + str(port)
        cfg = root / 'captain.yaml'
        cfg.write_text(f'listen: "127.0.0.1:{port}"\nbase_url: "{origin}"\ndata_dir: "{root}/panel"\ndatabase:\n  driver: sqlite\n  dsn: "{root}/panel.db"\ntls:\n  auto: false\n')
        password = os.environ.get('AGENT_CHANNELS_TEST_PASSWORD') or secrets.token_urlsafe(24)
        create = subprocess.run([captain, 'admin', 'create', '-c', str(cfg), '-email', 'admin@example.com', '-password', password], capture_output=True)
        if create.returncode:
            raise AssertionError('isolated admin creation failed: ' + create.stderr.decode()[-500:])
        logs = []
        agents = []
        fallback_proxy = None
        shutting_down = threading.Event()
        try:
            log = (root / 'captain.log').open('wb'); logs.append(log)
            processes.append(subprocess.Popen([captain, 'serve', '-c', str(cfg)], stdout=log, stderr=log))
            opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()), urllib.request.ProxyHandler({}))

            def call(method, path, body=None):
                # Native mode generation changes intentionally exit for the init
                # supervisor to restart. Emulate that supervisor in this fixture.
                for agent in agents:
                    if agent['process'].poll() is not None:
                        if agent['restarts'] >= 2:
                            raise AssertionError('agent exited repeatedly')
                        agent['restarts'] += 1
                        agent['process'] = subprocess.Popen([bosun, 'run', '-c', str(agent['config'])], stdout=agent['log'], stderr=agent['log'])
                        processes.append(agent['process'])
                raw = None if body is None else json.dumps(body).encode()
                req = urllib.request.Request(origin + path, raw, method=method, headers={'Content-Type': 'application/json', 'Origin': origin})
                with opener.open(req, timeout=5) as response:
                    payload = response.read()
                    return json.loads(payload) if payload else None

            wait_for(lambda: call('GET', '/api/health'))
            call('POST', '/api/admin/login', {'Email': 'admin@example.com', 'Password': password})
            nodes = []
            for mode in ('auto', 'http', 'pull', 'websocket'):
                node = call('POST', '/api/admin/nodes', {'Name': 'Channel ' + mode, 'Mode': 'monitor'})
                node_id = node['id']; nodes.append(node_id)
                call('PUT', f'/api/admin/nodes/{node_id}/agent-transport', {'mode': mode})
                data = root / mode; data.mkdir()
                conf = data / 'config.yaml'
                conf.write_text(f'node_mode: monitor\ndata_dir: "{data}"\nmetrics_listen: ""\npanel:\n  driver: captain\n  captain:\n    url: "{origin}"\n    allow_insecure: true\n    pair_code: "{node["pair_code"]}"\n    token_file: "{data}/token"\n')
                conf.chmod(0o600)
                log = (data / 'agent.log').open('wb'); logs.append(log)
                processes.append(subprocess.Popen([bosun, 'run', '-c', str(conf)], stdout=log, stderr=log))
                agents.append({'process': processes[-1], 'config': conf, 'log': log, 'restarts': 0})
                active = 'websocket' if mode == 'auto' else mode
                wait_for(lambda: call('GET', f'/api/admin/nodes/{node_id}/agent-transport')['active'] == active)
                view = wait_for(lambda: (value if (value := call('GET', f'/api/admin/nodes/{node_id}/configuration'))['status'] == 'applied' else None))
                if not view['current'].get('confirmed_at'):
                    raise AssertionError('missing actual apply receipt')
                def report_confirmed():
                    status = subprocess.run([bosun, 'installer-status', str(conf)], capture_output=True)
                    return status.returncode == 0 and b'first_report_confirmed=true' in status.stdout
                wait_for(report_confirmed, 15)
                print(mode + ': actual=' + active + ', applied receipt and first report confirmed')
            # Policy changes do not change desired configuration identity or restart cores.
            first = nodes[0]
            before = call('GET', f'/api/admin/nodes/{first}/configuration')['state_revision']
            for mode in ('pull', 'http', 'websocket', 'auto'):
                call('PUT', f'/api/admin/nodes/{first}/agent-transport', {'mode': mode})
                active = 'websocket' if mode == 'auto' else mode
                wait_for(lambda: call('GET', f'/api/admin/nodes/{first}/agent-transport')['active'] == active, 50)
                after = call('GET', f'/api/admin/nodes/{first}/configuration')['state_revision']
                if after != before:
                    raise AssertionError('channel selection changed configuration identity')
                print('live switch ' + mode + ': confirmed without configuration revision change')
            # Block only WebSocket upgrades while forwarding real authenticated
            # HTTP to this isolated Captain. Verify recovery without SSH/restart.
            failures = {'upgrades': 0, 'policy': 0}
            class BlockWebSocket(http.server.BaseHTTPRequestHandler):
                def forward(self):
                    if self.path == '/api/agent/channel':
                        failures['upgrades'] += 1
                        self.send_response(503); self.end_headers(); return
                    if self.path == '/api/agent/channel-policy':
                        failures['policy'] += 1
                    body = self.rfile.read(int(self.headers.get('Content-Length', 0))) if self.command == 'POST' else None
                    headers = {k: v for k, v in self.headers.items() if k.lower() not in ('host', 'connection', 'upgrade', 'content-length')}
                    req = urllib.request.Request(origin + self.path, body, method=self.command, headers=headers)
                    try:
                        response = urllib.request.build_opener(urllib.request.ProxyHandler({})).open(req, timeout=30)
                    except urllib.error.HTTPError as error:
                        response = error
                    except (OSError, http.client.HTTPException):
                        if shutting_down.is_set():
                            return
                        raise
                    with response:
                        data = response.read(); self.send_response(response.status)
                        for k, v in response.headers.items():
                            if k.lower() not in ('transfer-encoding', 'connection', 'content-length'):
                                self.send_header(k, v)
                        self.send_header('Content-Length', str(len(data))); self.end_headers()
                        try:
                            self.wfile.write(data)
                        except (BrokenPipeError, ConnectionResetError):
                            pass
                do_GET = forward
                do_POST = forward
                def log_message(self, *args):
                    pass
            fallback_proxy = http.server.ThreadingHTTPServer(('127.0.0.1', 0), BlockWebSocket)
            fallback_proxy.daemon_threads = True
            threading.Thread(target=fallback_proxy.serve_forever, daemon=True).start()
            proxy_origin = 'http://127.0.0.1:' + str(fallback_proxy.server_port)
            node = call('POST', '/api/admin/nodes', {'Name': 'Forced channel recovery', 'Mode': 'monitor'})
            node_id = node['id']; nodes.append(node_id)
            call('PUT', f'/api/admin/nodes/{node_id}/agent-transport', {'mode': 'websocket'})
            data = root / 'recovery'; data.mkdir(); conf = data / 'config.yaml'
            conf.write_text(f'node_mode: monitor\ndata_dir: "{data}"\nmetrics_listen: ""\npanel:\n  driver: captain\n  captain:\n    url: "{proxy_origin}"\n    allow_insecure: true\n    pair_code: "{node["pair_code"]}"\n    token_file: "{data}/token"\n')
            conf.chmod(0o600)
            log = (data / 'agent.log').open('wb'); logs.append(log)
            process = subprocess.Popen([bosun, 'run', '-c', str(conf)], stdout=log, stderr=log); processes.append(process)
            agents.append({'process': process, 'config': conf, 'log': log, 'restarts': 0})
            wait_for(lambda: (call('GET', f'/api/admin/nodes/{node_id}/agent-transport') and failures['upgrades'] > 0 and failures['policy'] > 0))
            if call('GET', f'/api/admin/nodes/{node_id}/configuration')['status'] == 'applied':
                raise AssertionError('blocked forced channel silently delivered business state')
            call('PUT', f'/api/admin/nodes/{node_id}/agent-transport', {'mode': 'auto'})
            wait_for(lambda: call('GET', f'/api/admin/nodes/{node_id}/configuration')['status'] == 'applied', 45)
            print('blocked WebSocket: administrator Auto selection recovered through policy-only HTTP')
            hold = os.environ.get('AGENT_CHANNELS_BROWSER_HOLD')
            if hold:
                print('browser:' + origin, flush=True)
                while Path(hold).exists():
                    time.sleep(0.5)
        except BaseException:
            for node_id in nodes if 'nodes' in locals() else []:
                print('configuration evidence:', call('GET', f'/api/admin/nodes/{node_id}/configuration'))
                value = call('GET', f'/api/admin/nodes/{node_id}')['node']
                print('mode evidence:', {k: value.get(k) for k in ('mode', 'reported_mode', 'mode_revision', 'reported_mode_revision', 'mode_error')})
            # Print only a sanitized tail, avoiding pairing codes and bearer tokens.
            for logpath in root.rglob('*.log'):
                lines = [line for line in logpath.read_text(errors='replace').splitlines() if not any(x in line.lower() for x in ('token', 'pair_code', 'password', 'pairing code'))]
                print(logpath.name + ':\n' + '\n'.join(lines[-12:]))
            raise
        finally:
            shutting_down.set()
            for process in reversed(processes):
                process.terminate()
            for process in reversed(processes):
                try:
                    process.wait(timeout=12)
                except subprocess.TimeoutExpired:
                    process.kill(); process.wait()
            if fallback_proxy is not None:
                fallback_proxy.shutdown(); fallback_proxy.server_close()
            for log in logs:
                log.close()

if __name__ == '__main__':
    main()

#!/usr/bin/env python3
"""Share the running loopback app through a temporary, access-code-protected HTTPS tunnel."""
import argparse
import base64
import fcntl
import hashlib
import hmac
import http.client
from http.cookies import SimpleCookie
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import queue
import re
import secrets
import signal
import shutil
import subprocess
import threading
import time
from urllib.parse import parse_qs, urlsplit

ROOT = Path(__file__).resolve().parent
COOKIE = '__Host-cryptocare-presentation'
LIFETIME = 8 * 60 * 60
MAX_BODY = 200 * 1024
HOP = {'connection', 'keep-alive', 'proxy-authenticate', 'proxy-authorization',
       'te', 'trailer', 'transfer-encoding', 'upgrade', 'content-length', 'set-cookie'}


class Gateway(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, address, app_port, access_code):
        super().__init__(address, Handler)
        self.app_port = app_port
        self.access_code = access_code
        self.signing_key = secrets.token_bytes(32)
        self.public_origin = None

    def session(self):
        expiry = str(int(time.time()) + LIFETIME)
        signature = hmac.new(self.signing_key, expiry.encode(), hashlib.sha256).hexdigest()
        return expiry + '.' + signature

    def valid_session(self, value):
        try:
            expiry, signature = value.split('.', 1)
            if not int(time.time()) < int(expiry) <= int(time.time()) + LIFETIME:
                return False
            expected = hmac.new(self.signing_key, expiry.encode(), hashlib.sha256).hexdigest()
            return hmac.compare_digest(signature, expected)
        except (ValueError, TypeError):
            return False


class Handler(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *_args):
        pass  # Never log codes, cookies, API bodies or confidential record paths.

    def reply(self, status, body, content_type='text/html; charset=utf-8', headers=()):
        if isinstance(body, str):
            body = body.encode()
        self.send_response(status)
        if status >= 400:
            self.close_connection = True
            self.send_header('Connection', 'close')
        self.send_header('Content-Type', content_type)
        self.send_header('Content-Length', str(len(body)))
        self.send_header('Cache-Control', 'no-store')
        self.send_header('Referrer-Policy', 'same-origin')
        self.send_header('X-Content-Type-Options', 'nosniff')
        self.send_header('X-Frame-Options', 'DENY')
        self.send_header('Strict-Transport-Security', 'max-age=3600')
        self.send_header('Content-Security-Policy', "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
        for key, value in headers:
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(body)

    def gate(self, error=False):
        message = 'Incorrect access code. Try again.' if error else 'Enter the presentation access code to continue.'
        self.reply(401 if error else 200, '''<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Open CryptoCare</title>
<style>*{box-sizing:border-box}body{margin:0;background:#f5f4ef;color:#20231f;font:17px/1.5 system-ui,sans-serif;min-height:100vh;display:grid;place-items:center;padding:24px}main{background:white;border:1px solid #d7dcd6;border-radius:12px;padding:36px;max-width:480px;width:100%}h1{font-size:30px;margin:0 0 16px}p{color:#556052}label{display:block;font-weight:600;margin:24px 0 8px}input,button{font:inherit;width:100%;padding:13px;border-radius:6px}input{border:1px solid #788575}button{margin-top:20px;border:0;background:#244b39;color:white;font-weight:600;cursor:pointer}</style>
<main><h1>Open CryptoCare</h1><p>''' + message + '''</p>
<form method="post" action="/__presentation_access"><label for="code">Presentation access code</label>
<input id="code" name="code" type="password" autocomplete="off" required autofocus maxlength="128">
<button type="submit">Continue</button></form></main></html>''')

    def do_GET(self):
        self.route()

    def do_POST(self):
        self.route()

    def route(self):
        origin = self.server.public_origin
        if origin is None:
            self.reply(503, 'Presentation tunnel is starting.')
            return
        if self.headers.get('Host', '').lower() != urlsplit(origin).netloc:
            self.reply(403, 'Unrecognized presentation hostname.')
            return
        if self.headers.get('X-Forwarded-Proto', '').split(',')[0].strip() == 'http' and self.command == 'GET':
            self.reply(308, '', headers=[('Location', origin + '/')])
            return
        sent_origin = self.headers.get('Origin')
        if (sent_origin and sent_origin != origin) or (self.command == 'POST' and sent_origin != origin):
            self.reply(403, 'Cross-origin request denied.')
            return
        if not self.path.startswith('/') or self.path.startswith('//') or urlsplit(self.path).netloc:
            self.reply(400, 'Invalid request path.')
            return
        if self.headers.get('Transfer-Encoding'):
            self.reply(400, 'Chunked request bodies are not supported.')
            self.close_connection = True
            return
        try:
            length = int(self.headers.get('Content-Length', '0'))
            if length < 0 or length > MAX_BODY:
                raise ValueError()
        except ValueError:
            self.reply(413, 'Request too large.')
            self.close_connection = True
            return
        body = self.rfile.read(length) if length else None
        if self.command == 'POST' and self.path == '/__presentation_access':
            if length > 1024 or not self.headers.get('Content-Type', '').startswith('application/x-www-form-urlencoded'):
                self.reply(400, 'Invalid access-code request.')
                return
            try:
                code = parse_qs((body or b'').decode(), max_num_fields=4).get('code', [''])[0]
            except (ValueError, UnicodeDecodeError):
                self.reply(400, 'Invalid access code.')
                return
            if not hmac.compare_digest(code.encode(), self.server.access_code.encode()):
                self.gate(error=True)
                return
            cookie = f'{COOKIE}={self.server.session()}; Path=/; Secure; HttpOnly; SameSite=Lax; Max-Age={LIFETIME}'
            self.reply(303, '', headers=[('Location', '/'), ('Set-Cookie', cookie)])
            return
        try:
            cookies = SimpleCookie(self.headers.get('Cookie', ''))
            value = cookies[COOKIE].value if COOKIE in cookies else ''
        except Exception:
            value = ''
        if not self.server.valid_session(value):
            if self.path.startswith('/api/'):
                self.reply(401, '{"error":"presentation access code required"}', 'application/json')
            else:
                self.gate()
            return
        # Preserve only the authenticated app request. Keep gate cookies and proxy
        # headers out of the upstream. The app retains its loopback/Origin checks.
        headers = {key: self.headers[key] for key in ['Accept', 'Accept-Language', 'Content-Type', 'Authorization'] if key in self.headers}
        headers['Host'] = f'127.0.0.1:{self.server.app_port}'
        if sent_origin:
            headers['Origin'] = 'http://' + headers['Host']
        connection = http.client.HTTPConnection('127.0.0.1', self.server.app_port, timeout=35)
        try:
            connection.request(self.command, self.path, body=body, headers=headers)
            upstream = connection.getresponse()
            data = upstream.read(8 * 1024 * 1024 + 1)
            if len(data) > 8 * 1024 * 1024:
                raise ValueError('Oversized upstream response')
            self.send_response(upstream.status)
            for key, value in upstream.getheaders():
                if key.lower() not in HOP:
                    self.send_header(key, value)
            self.send_header('Content-Length', str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        except (OSError, ValueError, http.client.HTTPException):
            self.reply(502, 'CryptoCare is unavailable. Keep the app running on the host laptop.')
        finally:
            connection.close()



def extract_tunnel_url(message, provider):
    """Accept provider registration events, never request paths or error URLs."""
    if provider == 'cloudflare':
        if '|' not in message:
            return None
        match = re.search(r'https://(?!api\.)([a-z0-9-]+\.trycloudflare\.com)\b', message)
        return match.group() if match else None
    try:
        event = json.loads(message)
    except (ValueError, TypeError):
        return None
    if provider == 'tunnl' and event.get('event') == 'tunnel':
        url = event.get('url', '')
        if re.fullmatch(r'https://[a-z0-9-]+\.tunnl\.gg', url):
            return url
    if provider == 'localhost-run' and event.get('type') == 'run.localhost.tunnel.registered':
        host = event.get('data', {}).get('address', '')
        if re.fullmatch(r'[a-z0-9.-]+\.lhr\.life', host):
            return 'https://' + host
    return None


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    control = parser.add_mutually_exclusive_group()
    control.add_argument('--status', action='store_true', help='Show the active link and access code')
    control.add_argument('--stop', action='store_true', help='Stop only this checkout presentation tunnel')
    parser.add_argument('--provider', choices=['tunnl', 'localhost-run', 'cloudflare'], default='tunnl')
    parser.add_argument('--app-port', type=int, default=8080)
    parser.add_argument('--port', type=int, default=8081, help='Loopback-only presentation gateway port')
    parser.add_argument('--cloudflared', type=Path, help='Path to the official cloudflared executable')
    args = parser.parse_args()
    if args.status or args.stop:
        state = ROOT / 'data/presentation-share.json'
        try:
            saved = json.loads(state.read_text())
            pid = int(saved['gateway_pid'])
            process = Path(f'/proc/{pid}')
            command = (process / 'cmdline').read_bytes().decode().split('\0')
            cwd = (process / 'cwd').resolve()
            valid = process.stat().st_uid == os.getuid() and any((cwd / item).resolve() == ROOT / 'share.py' for item in command[1:] if item)
            if not valid:
                raise ValueError('not this sharing process')
        except (OSError, ValueError, KeyError, TypeError):
            parser.error('No active presentation tunnel was found for this checkout.')
        if args.stop:
            os.kill(pid, signal.SIGINT)
            print('Stopping presentation sharing. The local app stays running.')
        else:
            print(f"Open on the other laptop: {saved['url']}\nPresentation access code: {saved['access_code']}")
        return
    if not 1 <= args.port <= 65535 or not 1 <= args.app_port <= 65535 or args.port == args.app_port:
        parser.error('Use distinct valid app and gateway ports.')
    binary = args.cloudflared or shutil.which('cloudflared') or ROOT / 'bin/cloudflared'
    if args.provider == 'cloudflare' and not Path(binary).is_file():
        parser.error('Install the official cloudflared executable, or pass --cloudflared /path/to/cloudflared.')
    data = ROOT / 'data'
    data.mkdir(exist_ok=True)
    with (data / 'presentation-tunnel.lock').open('w') as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            parser.error('A presentation tunnel is already running from this checkout.')
        check = http.client.HTTPConnection('127.0.0.1', args.app_port, timeout=3)
        try:
            check.request('GET', '/api/session')
            response = check.getresponse()
            if response.status != 401 or b'missing bearer token' not in response.read():
                parser.error('The app port does not appear to be CryptoCare.')
        except OSError:
            parser.error('Start python3 run.py --presentation in another terminal first.')
        finally:
            check.close()
        access_code = secrets.token_urlsafe(12)
        try:
            gateway = Gateway(('127.0.0.1', args.port), args.app_port, access_code)
        except OSError:
            parser.error(f'Gateway port {args.port} is already in use. Stop the other sharing process first, or choose --port.')
        thread = threading.Thread(target=gateway.serve_forever, daemon=True)
        thread.start()
        tunnel = None
        state = data / 'presentation-share.json'
        log = data / 'presentation-tunnel.log'
        try:
            if args.provider == 'cloudflare':
                command = [str(binary), 'tunnel', '--no-autoupdate', '--protocol', 'http2', '--url', f'http://127.0.0.1:{args.port}']
            else:
                if not shutil.which('ssh') or not shutil.which('ssh-keyscan'):
                    parser.error('OpenSSH (ssh and ssh-keyscan) is required for localhost.run.')
                # Pin the published ED25519 host fingerprint. No personal SSH
                # keys, agent or user configuration are sent to the provider.
                ssh_host = 'proxy.tunnl.gg' if args.provider == 'tunnl' else 'localhost.run'
                expected_fingerprint = 'SHA256:5uQ6VobmUpY4wyMmm5jnAwFtt3aX06WYDDM4ER+2WUw' if args.provider == 'tunnl' else 'SHA256:pG6qrBxubYfWa1Zadu/V0NUgjEDiBds/7e2xzte/QNM'
                scan = subprocess.run(['ssh-keyscan', '-T', '8', '-t', 'ed25519', ssh_host], capture_output=True, text=True, timeout=12)
                pinned = []
                for entry in scan.stdout.splitlines():
                    fields = entry.split()
                    if len(fields) == 3 and fields[1] == 'ssh-ed25519':
                        fingerprint = 'SHA256:' + base64.b64encode(hashlib.sha256(base64.b64decode(fields[2])).digest()).decode().rstrip('=')
                        if fingerprint == expected_fingerprint:
                            pinned.append(entry)
                if not pinned:
                    parser.error(f'Cannot verify the {ssh_host} SSH host key. Sharing remains closed.')
                known = data / 'presentation-known-hosts'
                known.write_text('\n'.join(pinned) + '\n')
                known.chmod(0o600)
                command = ['ssh', '-F', '/dev/null', '-T', '-o', f'UserKnownHostsFile={known}', '-o', 'StrictHostKeyChecking=yes', '-o', 'HostKeyAlgorithms=ssh-ed25519', '-o', 'IdentityFile=none', '-o', 'IdentityAgent=none', '-o', 'PreferredAuthentications=none', '-o', 'BatchMode=yes', '-o', 'ConnectTimeout=10', '-o', 'ExitOnForwardFailure=yes', '-o', 'ServerAliveInterval=20', '-o', 'ServerAliveCountMax=3', '-R', f'80:127.0.0.1:{args.port}', 'nokey@' + ssh_host]
                command += ['output=json'] if args.provider == 'tunnl' else ['--', '--output', 'json']
            tunnel = subprocess.Popen(command, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, bufsize=1)
            messages = queue.Queue()
            def read_output():
                with log.open('w') as output:
                    log.chmod(0o600)
                    for message in tunnel.stdout:
                        output.write(message)
                        output.flush()
                        assigned_url = extract_tunnel_url(message, args.provider)
                        if assigned_url:
                            messages.put(assigned_url)
                    messages.put(None)
            threading.Thread(target=read_output, daemon=True).start()
            print('Creating a protected HTTPS presentation link...', flush=True)
            try:
                url = messages.get(timeout=90)
            except queue.Empty:
                parser.error(f'Tunnel startup timed out. See {log}')
            if not url:
                parser.error(f'Tunnel failed to start. See {log}')
            gateway.public_origin = url
            saved = {'url': url, 'access_code': access_code, 'gateway_pid': os.getpid(), 'tunnel_pid': tunnel.pid, 'app_port': args.app_port}
            with state.open('w') as output:
                state.chmod(0o600)
                json.dump(saved, output, indent=2)
            print(f'\nOpen on the other laptop: {url}\nPresentation access code: {access_code}\nThen sign in with a CryptoCare account.\nKeep this terminal and the app running. Ctrl+C stops public access.\nDetails saved privately in {state}', flush=True)
            while tunnel.poll() is None:
                try:
                    next_url = messages.get(timeout=1)
                except queue.Empty:
                    continue
                if next_url and next_url != gateway.public_origin:
                    gateway.public_origin = next_url
                    saved['url'] = next_url
                    with state.open('w') as output:
                        json.dump(saved, output, indent=2)
                    print(f'Presentation URL changed: {next_url} (same access code)', flush=True)
            status = tunnel.returncode
            if status:
                raise SystemExit(f'Tunnel stopped ({status}). See {log}')
        except KeyboardInterrupt:
            pass
        finally:
            gateway.shutdown()
            gateway.server_close()
            if tunnel and tunnel.poll() is None:
                tunnel.terminate()
                try:
                    tunnel.wait(timeout=8)
                except subprocess.TimeoutExpired:
                    tunnel.kill()
                    tunnel.wait()
            state.unlink(missing_ok=True)
            print('Presentation sharing stopped. The local app and saved cases are unchanged.', flush=True)


if __name__ == '__main__':
    main()

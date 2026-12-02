import hashlib
import hmac
import http.client
import importlib.util
from pathlib import Path
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlencode

spec = importlib.util.spec_from_file_location('share', Path(__file__).resolve().parents[1] / 'share.py')
share = importlib.util.module_from_spec(spec)
spec.loader.exec_module(share)


class Upstream(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def do_GET(self):
        self.server.seen.append({'method': self.command, 'headers': dict(self.headers), 'path': self.path})
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Security-Policy', "default-src 'self'")
        self.end_headers()
        self.wfile.write(b'{"ok":true}')

    def do_POST(self):
        self.rfile.read(int(self.headers.get('Content-Length', 0)))
        self.do_GET()


class PresentationGatewayTests(unittest.TestCase):
    def setUp(self):
        self.upstream = ThreadingHTTPServer(('127.0.0.1', 0), Upstream)
        self.upstream.seen = []
        threading.Thread(target=self.upstream.serve_forever, daemon=True).start()
        self.server = share.Gateway(('127.0.0.1', 0), self.upstream.server_port, 'test-code-with-entropy')
        self.server.public_origin = 'https://demo.trycloudflare.com'
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def tearDown(self):
        for server in [self.server, self.upstream]:
            server.shutdown()
            server.server_close()

    def request(self, method='GET', path='/', body=None, headers=None):
        connection = http.client.HTTPConnection('127.0.0.1', self.server.server_port)
        request_headers = {'Host': 'demo.trycloudflare.com'}
        request_headers.update(headers or {})
        connection.request(method, path, body=body, headers=request_headers)
        result = connection.getresponse()
        status, response_headers, data = result.status, dict(result.getheaders()), result.read()
        connection.close()
        return status, response_headers, data

    def cookie(self):
        return { 'Cookie': share.COOKIE + '=' + self.server.session() }

    def test_gate_blocks_assets_api_and_invalid_cookies(self):
        status, headers, body = self.request()
        self.assertEqual(status, 200)
        self.assertIn(b'Presentation access code', body)
        self.assertIn("form-action 'self'", headers['Content-Security-Policy'])
        self.assertEqual(headers['Referrer-Policy'], 'same-origin')
        self.assertEqual(self.request(path='/api/state')[0], 401)
        self.assertEqual(self.request(path='/api/state', headers={'Cookie': share.COOKIE+'=forged'})[0], 401)
        self.assertFalse(self.upstream.seen)

    def test_gate_uses_secure_cookie_without_conflicting_with_bearer(self):
        status, headers, _ = self.request('POST', '/__presentation_access', urlencode({'code': self.server.access_code}), {'Origin': self.server.public_origin, 'Content-Type': 'application/x-www-form-urlencoded'})
        self.assertEqual(status, 303)
        cookie = headers['Set-Cookie']
        for flag in ['Secure', 'HttpOnly', 'SameSite=Lax', 'Path=/']:
            self.assertIn(flag, cookie)
        status, headers, body = self.request(path='/api/state?case_id=example', headers={'Cookie': cookie.split(';')[0], 'Authorization': 'Bearer app-token', 'X-Forwarded-Host': 'evil.example'})
        self.assertEqual(status, 200)
        self.assertEqual(body, b'{"ok":true}')
        self.assertEqual(headers['Content-Security-Policy'], "default-src 'self'")
        forwarded = self.upstream.seen[0]['headers']
        self.assertEqual(forwarded['Authorization'], 'Bearer app-token')
        self.assertNotIn('Cookie', forwarded)
        self.assertNotIn('X-Forwarded-Host', forwarded)
        self.assertEqual(forwarded['Host'], f'127.0.0.1:{self.upstream.server_port}')

    def test_expired_and_tampered_cookie_is_rejected(self):
        expiry = str(int(time.time()) - 1)
        signature = hmac.new(self.server.signing_key, expiry.encode(), hashlib.sha256).hexdigest()
        self.assertFalse(self.server.valid_session(expiry+'.'+signature))
        self.assertFalse(self.server.valid_session(self.server.session()+'a'))

    def test_exact_host_and_origin_required(self):
        for host in ['evil.example', 'demo.trycloudflare.com.evil.example', 'localhost', 'demo.trycloudflare.com:444']:
            self.assertEqual(self.request(headers={**self.cookie(), 'Host': host})[0], 403)
        for origin in ['https://evil.example', 'null', 'http://demo.trycloudflare.com']:
            self.assertEqual(self.request('POST', '/api/consent', '{}', {**self.cookie(), 'Origin': origin})[0], 403)
        self.assertEqual(self.request('POST', '/api/consent', '{}', self.cookie())[0], 403)
        self.assertFalse(self.upstream.seen)
        self.assertEqual(self.request('POST', '/api/consent', '{}', {**self.cookie(), 'Origin': self.server.public_origin, 'Authorization': 'Bearer token'})[0], 200)
        self.assertEqual(self.upstream.seen[0]['headers']['Origin'], f'http://127.0.0.1:{self.upstream.server_port}')

    def test_access_code_is_required_even_for_gate_post(self):
        self.assertEqual(self.request('POST', '/__presentation_access', 'code=wrong', {'Content-Type': 'application/x-www-form-urlencoded', 'Origin': self.server.public_origin})[0], 401)
        self.assertEqual(self.request('POST', '/__presentation_access', 'code='+self.server.access_code, {'Content-Type': 'application/x-www-form-urlencoded', 'Origin': 'https://evil.example'})[0], 403)
        self.assertFalse(self.upstream.seen)

    def test_plain_http_entry_upgrades_before_showing_access_form(self):
        status, headers, body = self.request(headers={'X-Forwarded-Proto': 'http'})
        self.assertEqual(status, 308)
        self.assertEqual(headers['Location'], self.server.public_origin + '/')
        self.assertEqual(body, b'')
        self.assertFalse(self.upstream.seen)

    def test_only_provider_registration_can_change_the_hostname(self):
        self.assertEqual(share.extract_tunnel_url('{"event":"tunnel","url":"https://demo.tunnl.gg"}', 'tunnl'), 'https://demo.tunnl.gg')
        self.assertIsNone(share.extract_tunnel_url('{"event":"request","path":"https://evil.tunnl.gg"}', 'tunnl'))
        self.assertIsNone(share.extract_tunnel_url('{"event":"tunnel","url":"https://demo.tunnl.gg.evil.example"}', 'tunnl'))
        self.assertIsNone(share.extract_tunnel_url('failed to request https://api.trycloudflare.com/tunnel', 'cloudflare'))
        self.assertEqual(share.extract_tunnel_url('| https://demo.trycloudflare.com |', 'cloudflare'), 'https://demo.trycloudflare.com')

    def test_startup_fails_closed_and_large_requests_rejected(self):
        self.server.public_origin = None
        self.assertEqual(self.request()[0], 503)
        self.server.public_origin = 'https://demo.trycloudflare.com'
        self.assertEqual(self.request('POST', '/api/case', headers={**self.cookie(), 'Origin': self.server.public_origin, 'Content-Length': str(share.MAX_BODY+1)})[0], 413)
        self.assertFalse(self.upstream.seen)


if __name__ == '__main__':
    unittest.main()

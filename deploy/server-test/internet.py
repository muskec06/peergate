"""The part of the internet that a new server needs, for scripts/server-test.sh:

- the name servers 1.1.1.1 and 1.0.0.1, which also answer for the zone itself; a person
  changes a record by writing {"name": "address"} to /work/dns.json
- 1.1.1.2, the name server of a careless provider: it keeps an answer for 90 seconds,
  although the record says 60
- the API of Cloudflare, as far as Traefik uses it: it sets TXT records in that zone
- Let's Encrypt: its directory under the real address, passed on to Pebble, the test
  server of Let's Encrypt itself
- GitHub: the releases of NetBird, from /work/github, with its redirect to another host

Usage: internet.py ZONE TOKEN,TOKEN... NAME=ADDRESS...   Certificates come from /work.
"""
import http.client
import http.server
import json
import os
import re
import socketserver
import ssl
import struct
import sys
import threading
import time

zone, tokens = sys.argv[1], sys.argv[2].split(",")
hosts = dict(a.split("=") for a in sys.argv[3:])
hosts["ns." + zone] = "1.1.1.1"
texts = {}  # id: (name, content)
A, NS, SOA, TXT = 1, 2, 6, 16
ASSETS = "release-assets.githubusercontent.com"


def name(text):
    return b"".join(bytes([len(p)]) + p.encode() for p in text.split(".") if p) + b"\0"


def record(owner, kind, data):
    return name(owner) + struct.pack("!HHIH", kind, 1, 60 if kind == A else 1, len(data)) + data


def address(host):
    try:
        with open("/work/dns.json") as f:
            return json.load(f).get(host, hosts[host])
    except (OSError, ValueError):
        return hosts[host]


kept = {}  # question: (time, answer) of 1.1.1.2


def careless(query):
    at, out = kept.get(query[2:], (0, b""))
    if time.monotonic() - at > 90:
        out = answer(query)
        kept[query[2:]] = time.monotonic(), out
    return query[:2] + out[2:]


def answer(query):
    ident, flags = struct.unpack("!HH", query[:4])
    parts, i = [], 12
    while query[i]:
        parts.append(query[i + 1:i + 1 + query[i]].decode().lower())
        i += query[i] + 1
    kind = struct.unpack("!H", query[i + 1:i + 3])[0]
    host, question = ".".join(parts), query[12:i + 5]
    soa = record(zone, SOA, name("ns." + zone) + name("admin." + zone) + struct.pack("!5I", 1, 60, 60, 60, 1))
    out = []
    if kind == A and host in hosts:
        out = [record(host, A, bytes(map(int, address(host).split("."))))]
    elif kind == TXT:
        out = [record(host, TXT, bytes([len(c)]) + c.encode()) for n, c in list(texts.values()) if n == host]
    elif kind == NS and host == zone:
        out = [record(zone, NS, name("ns." + zone))]
    elif kind == SOA and host == zone:
        out = [soa]
    known = host in hosts or host == zone or any(n == host for n, _ in list(texts.values()))
    authority = [] if out else [soa]
    head = struct.pack("!6H", ident, 0x8480 | flags & 0x100, 1, len(out), len(authority), 0)
    head = head[:3] + bytes([head[3] | (0 if known else 3)]) + head[4:]
    return head + question + b"".join(out + authority)


class UDP(socketserver.BaseRequestHandler):
    def handle(self):
        data, sock = self.request
        reply = careless if self.server.server_address[0] == "1.1.1.2" else answer
        sock.sendto(reply(data), self.client_address)


class TCP(socketserver.StreamRequestHandler):
    def handle(self):
        size = self.rfile.read(2)
        if len(size) == 2:
            out = answer(self.rfile.read(struct.unpack("!H", size)[0]))
            self.wfile.write(struct.pack("!H", len(out)) + out)


class HTTPS(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def reply(self, status, body, headers=()):
        self.send_response(status)
        for k, v in headers:
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def cloudflare(self, body):
        def say(status, result, errors=()):
            data = {"success": not errors, "errors": list(errors), "messages": [], "result": result}
            self.reply(status, json.dumps(data).encode(), [("Content-Type", "application/json")])

        if self.headers["Authorization"] not in ["Bearer " + t for t in tokens]:
            return say(403, None, [{"code": 9109, "message": "Invalid access token"}])
        path = self.path.partition("?")[0]
        if self.command == "GET" and path == "/client/v4/zones":
            return say(200, [{"id": "z1", "name": zone, "status": "active"}])
        if self.command == "POST" and path == "/client/v4/zones/z1/dns_records":
            r = json.loads(body)
            r["id"] = f"r{len(texts) + 1}-{threading.get_ident()}"
            texts[r["id"]] = (r["name"].rstrip(".").lower(), r["content"].strip('"'))
            return say(200, r)
        if self.command == "DELETE" and (m := re.fullmatch("/client/v4/zones/z1/dns_records/(.+)", path)):
            texts.pop(m[1], None)
            return say(200, {"id": m[1]})
        say(404, None, [{"code": 7003, "message": "no route"}])

    def letsencrypt(self, body):
        trust = ssl.create_default_context(cafile="/work/pebble-ca.pem")
        trust.check_hostname = False
        trust.verify_flags &= ~ssl.VERIFY_X509_STRICT
        there = http.client.HTTPSConnection("pebble", 14000, context=trust, timeout=30)
        path = "/dir" if self.path == "/directory" else self.path
        there.request(self.command, path, body, {k: v for k, v in self.headers.items()})
        r = there.getresponse()
        skip = {"content-length", "connection", "transfer-encoding", "date", "server"}
        self.reply(r.status, r.read(), [(k, v) for k, v in r.getheaders() if k.lower() not in skip])

    def github(self, _):
        asked = re.fullmatch(r"/netbirdio/netbird/releases/download/v[0-9.]+/([\w.-]+)", self.path)
        self.reply(302 if asked else 404, b"", [("Location", f"https://{ASSETS}/{asked[1]}")] if asked else [])

    def asset(self, _):
        try:
            with open("/work/github/" + os.path.basename(self.path), "rb") as f:
                self.reply(200, f.read())
        except OSError:
            self.reply(404, b"")

    def handle_any(self):
        body = self.rfile.read(int(self.headers["Content-Length"] or 0))
        known = {"api.cloudflare.com": self.cloudflare, "github.com": self.github, ASSETS: self.asset}
        known.get(self.headers["Host"], self.letsencrypt)(body)

    do_GET = do_POST = do_HEAD = do_DELETE = handle_any


class Threads(socketserver.ThreadingMixIn, socketserver.TCPServer):
    allow_reuse_address = daemon_threads = True


class Datagrams(socketserver.ThreadingMixIn, socketserver.UDPServer):
    daemon_threads = True


for own in "1.1.1.1", "1.0.0.1", "1.1.1.2":  # one socket each, so that answers come from the right one
    for server in Datagrams((own, 53), UDP), Threads((own, 53), TCP):
        threading.Thread(target=server.serve_forever, daemon=True).start()
web = Threads(("1.1.1.1", 443), HTTPS)
context = ssl.create_default_context(ssl.Purpose.CLIENT_AUTH)
context.load_cert_chain("/work/internet/fullchain.pem", "/work/internet/privkey.pem")
# The handshake belongs to the thread of a connection, or an idle one stops all.
web.socket = context.wrap_socket(web.socket, server_side=True, do_handshake_on_connect=False)
web.serve_forever()

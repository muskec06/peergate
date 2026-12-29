"""A mail server as a provider runs it, for scripts/standby-test.sh: it wants STARTTLS
and a login, and writes each message to /mail as text. Usage: mail.py USER PASSWORD
"""
import base64
import email
import email.policy
import itertools
import os
import socketserver
import ssl
import sys

login = base64.b64encode("\0{}\0{}".format(*sys.argv[1:3]).encode()).decode()
context = ssl.create_default_context(ssl.Purpose.CLIENT_AUTH)
context.load_cert_chain("/work/internet/fullchain.pem", "/work/internet/privkey.pem")
number = itertools.count(1)


class SMTP(socketserver.BaseRequestHandler):
    def say(self, text):
        self.request.sendall(text.encode() + b"\r\n")

    def handle(self):
        lines, safe, known = self.request.makefile("rb"), False, False
        self.say("220 smtp.pilot.test")
        while line := lines.readline().decode().strip():
            verb = line.split()[0].upper()
            if verb == "EHLO":
                self.say("250-smtp.pilot.test")
                self.say("250 AUTH PLAIN" if safe else "250 STARTTLS")
            elif verb == "STARTTLS":
                self.say("220 go")
                self.request = context.wrap_socket(self.request, server_side=True)
                lines, safe = self.request.makefile("rb"), True
            elif verb == "AUTH":
                known = safe and line.split()[-1] == login
                self.say("235 welcome" if known else "535 5.7.8 wrong user or password")
            elif verb == "QUIT":
                return self.say("221 bye")
            elif not known:
                self.say("530 5.7.0 log in first")
            elif verb == "DATA":
                self.say("354 go")
                body = b"".join(iter(lines.readline, b".\r\n"))
                m = email.message_from_bytes(body, policy=email.policy.default)
                name = f"/mail/{next(number):03}.txt"
                with open(name + ".part", "w") as f:
                    f.write(f"To: {m['To']}\nSubject: {m['Subject']}\n\n{m.get_content()}")
                os.rename(name + ".part", name)
                self.say("250 taken")
            else:
                self.say("250 ok")


class Threads(socketserver.ThreadingMixIn, socketserver.TCPServer):
    allow_reuse_address = daemon_threads = True


Threads(("", 587), SMTP).serve_forever()

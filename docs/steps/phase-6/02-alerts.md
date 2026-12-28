# 02 — Alerts

**Goal:** Someone learns about a problem without looking at the console.

**To do**
- E-mail (SMTP with TLS) and webhook (JSON over HTTPS, signed with HMAC), configured in a file; secrets in files of their own, never in the database or the log.
- One message when a problem opens and one when it closes; several at once become one message; a repeated reminder for severe ones once a day. Language is a setting.
- Sending is retried after a failure and never blocks the checks; a failing channel is itself a problem in the console.
- `peergate alert test` sends a test message.
- peergate cannot report its own end: an optional heartbeat URL is called at every round, for an outside service that notices silence.
- An alert says what a human should do; it never starts a failover (D-006).

**Done when:** a test with a local SMTP server and webhook receiver sees one message each for opening and closing, also over a restart of peergate.

**Out of scope:** SMS and chat services, on-call plans, real recipients (pilot).

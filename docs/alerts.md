# Alerts

`peergate serve --alerts /etc/peergate/alerts.yaml` tells about the problems that the
console lists, by e-mail, webhook or both. An alert never changes anything; a failover
is always started by a person ([failover.md](deploy/failover.md)).

```yaml
name: Example Energy        # optional, shown in the subject
language: tr                # or en
email:
  server: smtp.example.com:587
  user: alerts@example.com
  password_file: /etc/peergate/smtp-password
  from: peergate <alerts@example.com>
  to: [ops@example.com]
webhook:
  url_file: /etc/peergate/webhook-url
  secret_file: /etc/peergate/webhook-secret     # optional
heartbeat_file: /etc/peergate/heartbeat-url     # optional
```
Passwords and addresses that are secrets are in files of their own, each with mode 600.
Try the settings, then restart `peergate serve`:
```
peergate alert test /etc/peergate/alerts.yaml
```

## What is sent
- One message when problems begin and one when they are over. Problems that begin
  within a minute come together. Something is a problem once it has lasted 2 minutes.
  Add up to 6 minutes for a site whose power or line fails, see [console.md](console.md).
- A critical problem that is still open is told again once a day.
- If a message cannot be sent, peergate tries again after 1, 2, 4 … minutes, at most an
  hour, and the console lists the channel as a problem.
- A warning that becomes critical is told again at once. If only some addresses of an
  e-mail are refused, the others get it, and the console names the refused ones.
- After a restart nothing is told twice. If peergate is killed in the moment between
  sending and noting it, one message may come again.

## E-mail
Port 465 uses TLS from the start; on every other port the server has to offer STARTTLS.
Without TLS, or with a certificate that is not valid, nothing is sent.

## Webhook
A POST with JSON: `text` (ready to show, many chat services take it as it is), `time`,
`name`, `test`, and the lists `opened`, `closed`, `reminded` with `id`, `code`,
`object`, `name`, `severity`, `since`, `closed`. Redirects are not followed.

With a secret, the header `Peergate-Signature: t=<unix time>,v1=<hex>` has the
HMAC-SHA256 of `<unix time>.<body>`. Compare it, and refuse old times.

## If peergate itself is gone
This is also so when the active server is lost. Then nobody sends an alert. Use a service that expects a call at least every few minutes
and complains if it stays away; peergate calls the address in `heartbeat_file` at every
round, as long as problems can be noted and at least one channel works. That service should not run on the same server.

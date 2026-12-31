#!/usr/bin/env python3
"""Looks for new versions and known vulnerabilities of everything a deployment
runs. Changes nothing. Ends with 1 if a person has to look at something, with 2
if something could not be checked. Run by .github/workflows/weekly.yml; needs
Docker and the network, and about 5 GB of disk for the list of vulnerabilities.
What was looked at already is in scripts/weekly-known.txt.
"""
import concurrent.futures
import datetime
import json
import os
import pathlib
import re
import subprocess
import sys
import time
import urllib.parse
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
SCANNER = "anchore/grype:v0.124.0@sha256:4a04a5aa499cf7b31034a7a64adc098d642ab35b76535db878503dfacf8e9a77"
# From this chance of an attack within 30 days on (EPSS) a severe hole counts wherever it is.
LIKELY = 0.1

PLAIN = r"(\d+)\.(\d+)\.(\d+)"
# What is a newer version for us: only the same main version of PostgreSQL (D-046)
# and the same branch of Traefik (D-054).
TAGS = {
    "netbirdio/netbird-server": PLAIN,
    "netbirdio/relay": PLAIN,
    "netbirdio/dashboard": "v" + PLAIN,
    "postgres": r"17\.(\d+)-alpine",
    "traefik": r"v3\.7\.(\d+)",
    "ghcr.io/opentofu/opentofu": PLAIN,
}


def newer(current, tags, pattern):
    """The newest of the tags that is newer than the current one, or None."""
    def key(tag):
        m = re.fullmatch(pattern, tag)
        return tuple(int(n) for n in m.groups()) if m else None

    now = key(current)
    if now is None:
        raise ValueError(f"{current} does not look like {pattern}")
    found = [t for t in tags if key(t)]
    if not found:
        raise ValueError(f"no tag looks like {pattern}")
    best = max(found, key=key)
    return best if key(best) > now else None


def parse_known(text):
    known = {}
    for number, line in enumerate(text.splitlines(), 1):
        if not line.strip() or line.startswith("#"):
            continue
        parts = line.split(maxsplit=3)
        if len(parts) < 4:
            raise ValueError(f"weekly-known.txt, line {number}: name, finding, date and reason are needed")
        known[parts[0], parts[1]] = datetime.date.fromisoformat(parts[2])
    return known


def split_known(findings, known, today):
    """Findings are (name, id, text). Returns those to look at and those that can wait."""
    look, wait = [], []
    for f in findings:
        until = known.get(f[:2])
        (wait if until and today <= until else look).append(f)
    return look, wait


def judge(report):
    """The holes in one image that a person has to look at, as {id: text}, and
    the number of the other severe ones. Those are in packages that came with the
    base of the image, and only a new image removes them."""
    look, rest = {}, set()
    for m in report["matches"]:
        v, a = m["vulnerability"], m["artifact"]
        if v["severity"] not in ("High", "Critical"):
            continue
        attacked = bool(v.get("knownExploited"))
        chance = max((e["epss"] for e in v.get("epss") or []), default=0)
        # Go modules are the program itself, which answers the internet.
        if v["severity"] == "Critical" or attacked or chance >= LIKELY or a["type"] == "go-module":
            fix = ", ".join(v.get("fix", {}).get("versions") or []) or "none yet"
            text = f"{v['severity']}, {a['name']} {a['version']}, corrected in: {fix}"
            look[v["id"]] = text + (", ATTACKS ARE KNOWN" if attacked else "")
        else:
            rest.add(v["id"])
    return look, len(rest - look.keys())


def fetch(url, headers=None):
    for attempt in range(4):
        try:
            with urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": "weekly-check/1"} | (headers or {})), timeout=30) as r:
                return r.headers, r.read()
        except OSError:
            if attempt == 3:
                raise
            time.sleep(2**attempt)


class Registry:
    """The official API of registries, which Docker Hub and GitHub have in common."""

    def __init__(self, image):
        if image.startswith("ghcr.io/"):
            self.base, self.name = "https://ghcr.io", image.removeprefix("ghcr.io/")
            auth = f"https://ghcr.io/token?scope=repository:{self.name}:pull"
        else:
            self.base, self.name = "https://registry-1.docker.io", image if "/" in image else "library/" + image
            auth = f"https://auth.docker.io/token?service=registry.docker.io&scope=repository:{self.name}:pull"
        self.headers = {"Authorization": "Bearer " + json.loads(fetch(auth)[1])["token"]}

    def tags(self):
        url, tags = f"{self.base}/v2/{self.name}/tags/list?n=1000", []
        while url:
            headers, body = fetch(url, self.headers)
            tags += json.loads(body)["tags"]
            following = re.match(r'<([^>]+)>; *rel="next"', headers.get("Link") or "")
            url = following and urllib.parse.urljoin(url, following[1])
        return tags

    def digest(self, tag):
        accept = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json"
        return fetch(f"{self.base}/v2/{self.name}/manifests/{tag}", self.headers | {"Accept": accept})[0]["Docker-Content-Digest"]


def short(image):
    return image.rsplit("/", 1)[-1]


def check_image(image, tag, digest):
    registry = Registry(image)
    found = []
    if best := newer(tag, registry.tags(), TAGS[image]):
        found.append((short(image), best, f"new version, here is {tag}"))
    # The same tag with new content has corrected packages of its base.
    if digest and (now := registry.digest(tag)) != digest:
        found.append((short(image), now, f"{tag} was built anew; take the digest into images.txt"))
    return found


def check_provider(current):
    _, body = fetch("https://registry.opentofu.org/v1/providers/netbirdio/netbird/versions")
    best = newer(current, [v["version"] for v in json.loads(body)["versions"]], PLAIN)
    return [("terraform-provider-netbird", best, f"new version, here is {current}")] if best else []


def scanner(*args):
    cache = pathlib.Path(os.environ.get("GRYPE_CACHE") or ROOT / "data/cache/grype")
    cache.mkdir(parents=True, exist_ok=True)
    cmd = ["docker", "run", "--rm", "--network", "host", "-v", f"{cache}:/db", "-e", "GRYPE_DB_CACHE_DIR=/db"]
    cmd += ["-e", "GRYPE_CHECK_FOR_APP_UPDATE=false", "-e", "GRYPE_DB_AUTO_UPDATE=false", "-e", "HTTPS_PROXY", "-e", "NO_PROXY"]
    if ca := os.environ.get("SSL_CERT_FILE"):
        cmd += ["-v", f"{ca}:/ca.pem:ro", "-e", "SSL_CERT_FILE=/ca.pem"]
    done = subprocess.run([*cmd, SCANNER, *args], capture_output=True, text=True, timeout=900)
    if done.returncode:
        raise OSError("grype: " + " ".join(done.stderr.split())[-300:])
    return done.stdout


def scan(reference):
    return judge(json.loads(scanner("-o", "json", "--platform", "linux/amd64", "registry:" + reference)))


def main():
    known = parse_known((ROOT / "scripts/weekly-known.txt").read_text())
    images = [l for l in (ROOT / "internal/deploy/images.txt").read_text().splitlines() if l and not l.startswith("#")]
    tofu = re.search(r"opentofu:([\d.]+)", (ROOT / "scripts/plan-test.sh").read_text())[1]
    provider = re.search(r'providerVersion = "([\d.]+)"', (ROOT / "internal/plan/export.go").read_text())[1]

    findings, failed, notes = [], [], []

    def note(what, future):
        try:
            return future.result()
        except Exception as e:  # whatever it is, the check has not been done
            failed.append(f"{what}: {e}")

    with concurrent.futures.ThreadPoolExecutor(8) as pool:
        # First the list of vulnerabilities, which the scans share.
        update = pool.submit(scanner, "db", "update")
        versions = {}
        for image in images:
            name, tag, digest = re.fullmatch(r"([^:]+):([^@]+)@(sha256:[0-9a-f]{64})", image).groups()
            versions[f"versions of {short(name)}"] = pool.submit(check_image, name, tag, digest)
        versions["versions of opentofu"] = pool.submit(check_image, "ghcr.io/opentofu/opentofu", tofu, None)
        versions["versions of the provider"] = pool.submit(check_provider, provider)
        for what, future in versions.items():
            findings += note(what, future) or []
        if note("list of vulnerabilities", update) is not None:
            scans = {short(i.split(":")[0]): pool.submit(scan, i) for i in images}
            for name, future in scans.items():
                if result := note(f"scan of {name}", future):
                    look, rest = result
                    findings += [(name, i, text) for i, text in sorted(look.items())]
                    notes.append(f"{name}: {rest} more severe in packages of its base, none with known attacks")

    today = datetime.datetime.now(datetime.timezone.utc).date()
    look, wait = split_known(findings, known, today)
    gone = [k for k in known if k not in {f[:2] for f in findings}]
    out = [f"# Weekly check of {today}", ""]
    for title, lines in [
        ("Not checked", failed),
        ("To look at", [f"**{n}** {i}: {t}" for n, i, t in look]),
        ("Known, can wait", [f"{n} {i}: until {known[n, i]}" for n, i, _ in wait]),
        ("For information", notes),
        ("In weekly-known.txt, but not found any more", [] if failed else [" ".join(k) for k in gone]),
    ]:
        if lines:
            out += [f"## {title}", *(f"- {l}" for l in lines), ""]
    if not look and not failed:
        out.append("Nothing to do.")
    else:
        out.append("What to do: docs/deploy/upgrade.md, \"The weekly check\".")
    text = "\n".join(out)
    print(text)
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a") as f:
            f.write(text + "\n")
    return 2 if failed else 1 if look else 0


if __name__ == "__main__":
    sys.exit(main())

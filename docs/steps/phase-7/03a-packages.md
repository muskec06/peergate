# 03a — Packages

**Goal:** A version of peergate can be handed over as files.

**To do**
- One script builds binaries for Linux amd64 and arm64 (and the CLI for Windows and macOS) with the console inside, the version in `peergate version`, checksums and the licences of everything included. The same commit gives the same files.
- CI runs it, so that it works on the day of a release.

**Done when:** CI makes all files.

**Out of scope:** publishing a release and the workflow for a tag (needs the owner's word), upgrades (03b).

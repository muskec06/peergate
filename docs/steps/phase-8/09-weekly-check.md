# 09 — A weekly check for new versions and vulnerabilities

**Goal:** somebody is told when a deployment runs something old or with a dangerous hole.

Added while the servers of the owner are not ready; asked for by the owner. Nothing real is touched.

**To do**
- A job in Actions, once a week: new versions, images built anew, known vulnerabilities in the images and libraries.
- Red only if a person has to look. What was looked at can wait until a date, with a reason in the repository.
- What could not be checked is red too, never quiet.

**Done when:** the job runs in Actions, is quiet for the versions of today, and is red for a copy with old ones.

**Out of scope:** taking new versions by itself, issues or messages of its own, the operating systems of the servers.

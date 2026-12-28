# 03 — Web skeleton, design system, TR/EN

**Goal:** The console opens, logs in and looks like one product in both languages.

**To do**
- `web/`: React, TypeScript, Vite (D-009); built files embedded into the binary; the build works without them for Go-only work. Pin versions, check licenses, add to THIRD_PARTY.md.
- Colors, type, spacing, tables, status labels, forms, dialogs as own small components; light and dark; usable on a phone (docs/PROJECT.md section 5).
- i18n with typed keys; a test fails if a key is missing in Turkish or English or a text is hard-coded. Times in Europe/Istanbul by default.
- Login, logout, session expiry, error and offline states. Strict Content-Security-Policy, nothing loaded from other servers.
- CI: tsc, vitest, build; one browser test for login.

**Done when:** login works in the lab in both languages, screenshots on desktop and phone looked at.

**Out of scope:** the pages with data (04 to 06).

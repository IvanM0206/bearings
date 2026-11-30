# Security review: `bearings serve` v0.1

| | |
|---|---|
| Branch | `web/serve-v0.1` |
| Reviewed commit | `6ad390c6cfef308b086da6cc328b88195bd222e1` |
| Base | `main` at `f3a2b3c74c79b4d1a69528950830e5dd467989c5` (`git diff main...HEAD`, 24 commits) |
| Date | 2026-11-29 |
| Result | No Critical or High findings. 1 Medium, 6 Low and 7 Info findings, all Open. |
| Re-verified | `bb626c9` on 2026-11-30: SRV-01 and SRV-05 verified fixed; 1 new Low (SRV-15) and 1 new Info (SRV-16). See section 8. |

## 1. Scope

In scope: the diff against `main`:

- `cli/internal/server/` (HTTP server, JSON API, middleware, static files, browser opener, `gen/` generator, tests) and `cli/internal/cmd/serve.go`.
- `web/` (React and TypeScript UI, Markdown renderer, API client, i18n, `package.json`, `package-lock.json`, `.npmrc`, Vite config) and the committed build in `cli/internal/server/webdist/`.
- CI: `.github/workflows/cli.yml`, `.github/workflows/web.yml`, `.gitattributes`.
- Windows test changes in `cli/internal/cmd/*_test.go` and `cli/internal/notebook/security_test.go`.
- Docs that make security claims: `docs/serve.md`, `cli/internal/server/doc.go`, `cli/README.md` (Windows section).

The `internal/notebook` package was not in the diff. I read the parts the server relies on (slug and id validation, `lstat` and symlink checks, version checks, delete paths) to check the boundary between the two packages.

## 2. Method

- Read the code, plus `CLAUDE.md` (security bar), `format/SPEC.md` §7–§8, `docs/serve.md` and `cli/internal/server/doc.go`.
- Built the binary (`GOTOOLCHAIN=auto go build`, Go 1.27.4). Created a notebook from the `trading-bots-developer` template in a scratch directory. Ran `serve --no-open --port 18790`, plus `--read-only --port 18791`.
- Probed with `curl` and raw sockets: wrong or missing Host, Origin and `Sec-Fetch-Site` values; missing, wrong and cross-port cookies; content types; oversized, chunked, escaped and deeply nested bodies; traversal payloads (encoded, backslash, NUL, device names, ADS, UNC, drive letters); OPTIONS, HEAD, PUT, TRACE, PROPFIND; slow headers and slow bodies; 10 concurrent PATCHes with the same version; symlinked files and directories; a topic with broken YAML.
- Drove headless Chromium with Playwright against a hostile notebook. XSS payloads went into section titles and descriptions, topic titles (including U+202E), topic notes, resource titles and URLs, and journal entries, through the API and as files. The script recorded dialogs, `securitypolicyviolation` events, requests to other hosts, the DOM attributes and elements that were produced, framing, and cross-site `fetch`. A second listener on `127.0.0.1:18799` recorded which cookies the browser sent to another local port.
- Timed Markdown rendering with pathological inputs, both in markdown-it alone and in the browser.
- Ran `go test -race ./...` (all packages pass) and `go vet ./...` (clean). In `web/` I ran `npm ci --ignore-scripts`, `npm audit`, `npm audit --omit=dev`, `typecheck`, `lint` and `test` (134 tests pass). I rebuilt `web/` into a temporary directory and diffed the result against the committed `webdist/`.
- Checked the lockfile's integrity fields and registries, and each direct dependency's publish date (npm registry). Checked that the GitHub Actions SHAs match their tags (`git ls-remote`).
- Compared test skips before and after (`git diff main...HEAD -- '*_test.go' | grep Skip`).

Not run here:

- `govulncheck@v1.9.0`: the sandbox proxy blocks `vuln.go.dev` (`Forbidden`). The `vuln` job in `cli.yml` runs it in CI.
- `golangci-lint`: the installed v2.5.0 is built with Go 1.25 and refuses a module that targets Go 1.27.4. CI installs v2.14.0 with `goinstall`.
- Windows and macOS: not run. Windows behaviour was checked by reading the code and the Go 1.27.4 standard library source.

## 3. Threat model

A single person runs `bearings serve` on their own Windows, macOS or Linux machine. Attackers:

- **(a) Websites open in the same browser.** CSRF, DNS rebinding, cross-origin reads, clickjacking, scanning localhost ports.
- **(b) Other local users or processes** on a shared machine.
- **(c) Malicious notebook content** from someone else's template or archive. It is rendered in the UI and can attempt stored XSS, CSS or Markdown tricks, link spoofing or resource exhaustion.
- **(d) Supply chain:** npm packages, GitHub Actions.
- **(e) Malicious pull requests** against CI.

## 4. Findings

| ID | Severity | Title | Location | Status |
|---|---|---|---|---|
| SRV-01 | Medium | The session cookie, whose value is the auth token, is sent to every other port on 127.0.0.1 | `cli/internal/server/middleware.go:76-82`, `server.go:107` | Fixed in f7f67bd (server) and 6a297cb (web): no cookie; `/auth` redirects to `/#token=T`, the page keeps the token in `sessionStorage` and sends `Authorization: Bearer` |
| SRV-02 | Low | The auth token can be used again for the whole run, but the docs call it one-time | `cli/internal/server/middleware.go:62-84`, `docs/serve.md:74,126` | Open |
| SRV-03 | Low | Markdown makes `mailto:` links clickable, which SPEC §8 forbids | `web/src/markdown/safeUrl.ts:1` | Open |
| SRV-04 | Low | DELETE routes take no version, so changes made elsewhere are deleted without a conflict | `cli/internal/server/api_write.go:99,266,490` | Open |
| SRV-05 | Low | A wide Markdown table in a note freezes the tab for about 22 s | `web/src/markdown/Markdown.tsx:109` | Fixed (commit da41a6c), verified at bb626c9 |
| SRV-06 | Low | The CI `web` job runs `npm ci` with install scripts enabled | `.github/workflows/web.yml:42` | Open |
| SRV-07 | Low | `npm audit` reports 7 moderate advisories in dev dependencies (minimatch) | `web/package.json` (`typescript-eslint` 8.72.0) | Open |
| SRV-08 | Info | Errors that net/http writes itself carry none of the security headers | `cli/internal/server/server.go:135-143` | Open |
| SRV-09 | Info | `localhost:PORT` is accepted as Host and Origin but nothing listens on `[::1]` | `cli/internal/server/server.go:103-104` | Open |
| SRV-10 | Info | No Windows test proves that junctions and other reparse points are refused | `cli/internal/notebook/fs.go:137-155`, tests | Open |
| SRV-11 | Info | Markdown link text can hide the real destination | `web/src/markdown/Markdown.tsx:79-86` | Open |
| SRV-12 | Info | No limit on concurrent connections | `cli/internal/server/server.go:135-143` | Open |
| SRV-13 | Info | Error code `invalid_argument` is missing from the documented error table | `cli/internal/server/api.go:113`, `api_write.go:144`, `docs/serve.md` | Open |
| SRV-14 | Info | govulncheck and golangci-lint could not be run in this review | tooling | Open |
| SRV-15 | Low | The Markdown limits apply per note, not per page: the journal page renders 100 in-limit entries and freezes the tab for about 14 s | `web/src/markdown/Markdown.tsx:49-89`, `web/src/pages/JournalPage.tsx:15` | Open (found at bb626c9) |
| SRV-16 | Info | `docs/serve.md` says the token is removed from "the history"; only the tab history is cleaned, not the browser's global history | `docs/serve.md:75-77`, `docs/serve.es.md` | Open (found at bb626c9) |

### SRV-01 (Medium): the session cookie, whose value is the auth token, is sent to every other port on 127.0.0.1

**Description.** `/auth` sets `bearings_session_<PORT>=<token>` with `Path=/; HttpOnly; SameSite=Strict` and no `Domain`. Browsers do not isolate cookies by port. All ports of `127.0.0.1` are also the same *site*, so `SameSite=Strict` does not stop the cookie either. The browser therefore attaches the cookie to every request to any other service on `127.0.0.1`. The cookie value is the per-run token itself (`middleware.go:78`), and anyone holding it has full read and write access to the notebook API. The port in the cookie name (`server.go:107`) prevents collisions between instances. It does not prevent the leak.

**Evidence.** I ran the server on 18790, a plain logging HTTP server on 127.0.0.1:18799, and Playwright with Chromium.

1. A topic resource and a Markdown link pointed to `http://127.0.0.1:18799/leak`. Clicking it in the Bearings UI produced this log line on the other server:
   `/leak Cookie=bearings_session_18790=N0pqM1ah…LDQ8 SFS=same-site`
2. Typing `http://127.0.0.1:18799/typed` in the same browser produced:
   `/typed Cookie=bearings_session_18790=N0pqM1ah…LDQ8 SFS=none`
3. A cross-site page (`localhost:18799`) got no cookie, as expected.

**Impact.** Two attackers are relevant:

- Any program on another loopback port that the person visits with the same browser receives the notebook credential. Examples: a local dev server, a Jupyter instance, a compromised local tool, or a listener that another local user (attacker b) started on a free port.
- A hostile template (attacker c) can plant a link such as `http://127.0.0.1:8080/…` that looks harmless. Clicking it sends the token to whatever listens there.

The credential stays valid until the server stops (see SRV-02). With it, the receiver can read and change every note through the API. The docs say *"Other programs and other users of your computer cannot read the notebook through the API without it"*. The cookie undermines that claim by handing the token to those programs.

**Recommended fix.** Do not use an ambient cookie as the API credential. One approach:

1. Deliver the token in the URL fragment (`/#auth=<token>`) so that it never reaches the server or the history as a query string.
2. Have the page keep it in memory or in `sessionStorage`, which is isolated per origin, port included.
3. Send it as `Authorization: Bearer …` on every `/api/` request, and drop the cookie.

This also makes CSRF structurally impossible. If the cookie is kept, the leak cannot be fixed, only documented. In that case, at least use a session value that is not the token, and say in `docs/serve.md` that other local web services see the cookie.

### SRV-02 (Low): the auth token can be used again for the whole run, but the docs call it one-time

**Description.** `docs/serve.md:74` calls the token "a random, one-time secret", and `serve.go:39` calls it "the one-time token". `serveAuth` never invalidates the token after an exchange. Every later `GET /auth?token=…` sets the cookie again, until the server stops. The token therefore stays usable wherever it ends up: terminal scrollback, the `xdg-open`/`open`/`rundll32` argument list, and possibly browser history (the 303 source URL).

`docs/serve.md:126` says the token is visible in the process list only "for that moment". On Linux, if the browser was not already running, `xdg-open` usually starts the browser with the URL as an argument. That browser process keeps the argument for its whole lifetime, in `/proc/<pid>/cmdline`, which other users can read unless `/proc` is mounted with `hidepid`. I could not confirm this here (there is no `xdg-open` in the sandbox). To confirm: on a desktop Linux with the browser closed, run `bearings serve` and then `ps -eo user,args | grep auth?token` as another user.

**Evidence.**

```
$ for i in 1 2; do curl -s -o /dev/null -w '%{http_code}\n' "http://127.0.0.1:18790/auth?token=$TOK"; done
303
303
```

Both requests got a `Set-Cookie`. Also, `?token=$TOK&token=x` returned 303 and `?token=x&token=$TOK` returned 401. Only the first value is used, which is fine.

**Impact.** Anyone who gets the URL later can still take over the session. This gives other local users (attacker b) more time to use it than the docs suggest.

**Recommended fix.**

- Make the token single-use: invalidate it after the first successful exchange, or give it a short lifetime (for example 2 minutes) and issue a separate random session secret.
- Combine this with the fragment delivery described in SRV-01.
- Correct both sentences in `docs/serve.md` and `docs/serve.es.md`.
- Add a test that a second exchange of the same token gets 401.

### SRV-03 (Low): Markdown makes `mailto:` links clickable, which SPEC §8 forbids

**Description.** SPEC §8 (Content): "Only `http:` and `https:` links may become clickable". `safeHref` also allows `mailto:`, and `Markdown.test.tsx:17,100` and `web/README.md:36` treat that as intended. `CLAUDE.md` says that a deviation from the spec must be raised, not invented. The server already rejects `mailto:` for resource URLs (`notebook.CheckURL`), so only Markdown bodies are affected.

**Evidence.** In the hostile topic, `[l13](mailto:a@evil.example?body=x)` and the autolink `<mailto:x@y.z>` were rendered as `<a href="mailto:…" target="_blank" rel="noopener noreferrer nofollow">`.

**Impact.** Notebook content can make a link that opens the mail client with a recipient, subject and body chosen by the template author. This is a phishing aid and a spec violation, not code execution.

**Recommended fix.** Remove `'mailto:'` from `ALLOWED_PROTOCOLS`, or propose a SPEC change and update every implementation. Change the two tests so that `mailto:` is rendered as text, and update `web/README.md`.

### SRV-04 (Low): DELETE routes take no version, so changes made elsewhere are deleted without a conflict

**Description.** `deleteSection`, `deleteTopic` and `deleteEntry` take no `version`. The notebook layer reads the file *at deletion time* and passes that version to `removeFile` (`notebook/write.go:466-499`, `609-627`). The check only catches a change during the request itself, not one made after the page loaded the item. `docs/serve.md` says "If a file was changed by another program … after the page loaded it, the change is refused with a conflict and nothing is overwritten". For deletes, that is not true. `changeStatus` and `advance` also accept an empty version (`api_write.go:330-348`), but by design they change a single field and keep the rest of the file.

**Evidence.** Code path above. There is no version field in `deleteTopic` or `deleteEntry`, and no body is read. In the live server, `DELETE /api/v1/journal/<id>` with no body was accepted (403 only in read-only mode).

**Impact.** The person deletes a topic or entry from a stale page while they, or `bearings sync` from another machine, have edited it meanwhile. The newer content is lost without a warning. This is an integrity problem, not a confidentiality one.

**Recommended fix.** Require the version on DELETE (query parameter or `If-Match`), pass it to `removeFile`, and return 409 when it is stale. For a section, check the section version and the versions the client saw for its topics, or refuse when any topic is newer. Add tests.

### SRV-05 (Low): a wide Markdown table in a note freezes the tab for about 22 s

**Description.** Topic notes may be up to 256 KiB (`MaxTopicNotesSize`). The renderer turns every table cell into a React element. Nothing limits the number of columns, rows or tokens rendered.

**Evidence.** The test used notes of about 250 KB, written as files as a template would ship them, and opened in Chromium through Playwright:

| Note | Time to render | Elements |
|---|---|---|
| 62 500-column table (`"|a"*62500` plus a delimiter row) | **21 786 ms** | 62 504 |
| 41 666-row table | 1 680 ms | 125 005 |
| `"[!["*83333` | 758 ms | 1 |
| `"*a"*125000` | 735 ms | 62 501 |

markdown-it 15.0.3 alone parses 1 MiB worst cases in at most 2.8 s. Parsing is bounded, and the cost is in React and the table layout.

**Impact.** A malicious template can make a topic page unusable: the tab hangs while it loads. There is no data exposure. The CLI still works.

**Recommended fix.** Cap the rendered output, for example at 64 columns or 2 000 rows per table and about 20 000 tokens per document. Above the cap, render the source as plain text in a `<pre>`. Add a test that uses the inputs above.

### SRV-06 (Low): the CI `web` job runs `npm ci` with install scripts enabled

**Description.** `web.yml:42` runs plain `npm ci`. The generator (`gen/main.go:157`), `docs/serve.md` and this review all use `npm ci --ignore-scripts`. The current lockfile has only one package with an install script, `fsevents`, which is optional, macOS-only and not installed on the Linux runner. Any future dependency or compromised version with a `postinstall` would run in CI.

**Impact.** The job has `contents: read`, no secrets and `persist-credentials: false`, so the blast radius is small. A script could still tamper with the build or with test results in that job, and could write into the npm cache, which is shared through `actions/setup-node` caching.

**Recommended fix.** Use `npm ci --ignore-scripts` (the project needs no install scripts). Optionally add `ignore-scripts=true` to `web/.npmrc` so that local installs behave the same.

### SRV-07 (Low): `npm audit` reports 7 moderate advisories in dev dependencies (minimatch)

**Description.** `npm audit` reports 7 moderate advisories, all from `minimatch` `>=7.0.0 <11.0.1` (GHSA-g3hv-75wg-m249, denial of service via globparts amplification). It comes in through `typescript-eslint` 8.72.0 and its `@typescript-eslint/*` packages. `npm audit --omit=dev` reports 0, so nothing ships in `webdist`. The fix is `typescript-eslint` 8.74.0, published 2026-10-27, which meets the 14-day rule.

**Impact.** Lint time only. The patterns come from the repository's own config, so this is hard to exploit. CI only gates `--omit=dev`, so it does not catch this.

**Recommended fix.** Bump `typescript-eslint` to 8.74.0 (exact). Consider running a full `npm audit --audit-level=high` in CI, so that dev-tool advisories are seen.

### SRV-08 (Info): errors that net/http writes itself carry none of the security headers

**Description.** `doc.go` and `docs/serve.md` say that every response has the CSP and the other headers. Responses that the Go server writes before the handler runs do not.

**Evidence.**

```
HTTP/1.1 431 Request Header Fields Too Large
Content-Type: text/plain; charset=utf-8
Connection: close
```

and `400 Bad Request: malformed Host header` (no CSP, no `nosniff`, no `X-Frame-Options`). Neither echoes request content.

**Impact.** None found: the body is fixed `text/plain`. The finding is about the accuracy of the claim.

**Recommended fix.** Reword the docs to "every response written by the handler". The headers cannot be added to these responses without replacing net/http's behaviour.

### SRV-09 (Info): `localhost:PORT` is accepted as Host and Origin but nothing listens on `[::1]`

**Description.** The listener is `tcp4` on 127.0.0.1 only. `curl -6 http://[::1]:18790/` was refused, which is correct. `localhost:PORT` is accepted in `Host` and `Origin`, but the printed URL never uses it. On a host where `localhost` resolves to `::1`, another local user could bind `[::1]:PORT`. Pages served there have origin `http://localhost:PORT`. In my tests such pages could not reach the 127.0.0.1 server: requests were cross-site, so `Sec-Fetch-Site` gave 403, the `SameSite=Strict` cookie was not sent, and `fetch` failed.

**Impact.** None demonstrated.

**Recommended fix.** Optional: accept only `127.0.0.1:PORT`, which narrows the surface to exactly the printed address. Either way, keep the existing test that rejects a listener on all interfaces.

### SRV-10 (Info): no Windows test proves that junctions and other reparse points are refused

**Description.** On Windows, the notebook layer relies on `os.Lstat`. In Go 1.27.4, `os.Lstat` reports directory junctions and other name-surrogate reparse points with `ModeIrregular` and without `ModeDir`. I checked this in `os/types_windows.go`. `checkDirInfo` and `checkFileInfo` therefore refuse them as not regular, which is the correct behaviour.

That behaviour is not tested. `symlinkOrSkip` uses `os.Symlink`, which needs a privilege that CI runners may not have, and `symlink_unix_test.go` is Unix-only. A junction (`mklink /J`) needs no privilege. `CLAUDE.md` requires a test for every SPEC §8 rule.

**Recommended fix.** Add a Windows-only test that creates a junction under `sections/`, for example with `exec.Command("cmd", "/c", "mklink", "/J", …)`. The test should assert that API reads and deletes through it return 404 and that the CLI skips it with a warning.

### SRV-11 (Info): Markdown link text can hide the real destination

**Description.** `[https://bank.example/login](https://evil.example/)` shows the first URL and opens the second. The resources list already prints the real URL next to a title, and Markdown links do not. Punycode is shown in `href`: `https://еxample.com/` (Cyrillic е) became `https://xn--xample-2of.com/`. The browser's status bar shows the real target on hover.

**Recommended fix.** Optional: set `title={href}` on Markdown links, or append the host when the link text looks like a URL and differs from the destination.

### SRV-12 (Info): no limit on concurrent connections

**Description.** Timeouts are set: headers 5 s (a slow-header client was cut after about 7 s), whole request 30 s (a slow body was cut at 30 s), idle 60 s. There is no limit on how many connections are open at once.

**Impact.** Another local process (attacker b) can tie up file descriptors and goroutines. Anyone able to do that can also simply kill the process, so this adds little.

**Recommended fix.** Optional: wrap the listener with a small cap on concurrent connections, for example 64 (`golang.org/x/net/netutil`-style, implemented in the standard library to avoid a new dependency).

### SRV-13 (Info): error code `invalid_argument` is missing from the documented error table

**Description.** `intQuery` (`limit`, `offset`) and the reorder `delta` check return code `invalid_argument`. That code is not listed in the 400 row of `docs/serve.md`. The UI maps errors by status code, so it handles this correctly.

**Recommended fix.** Add the code to the table in both languages.

### SRV-14 (Info): govulncheck and golangci-lint could not be run in this review

`govulncheck` was blocked by the network (`vuln.go.dev`), and the local `golangci-lint` is too old for Go 1.27. Both run in CI (`cli.yml` jobs `vuln` and `lint`). To confirm, check that those jobs pass on `6ad390c` before merging. The go.mod bump to `toolchain go1.27.4` (commit `b619d98`) is meant to address GO-2026-6859, and I could not independently confirm that here.

## 5. Verified controls

Each control below was checked and works. The method and evidence are given with it.

**Binding**

- `Listen` uses `tcp4` on the constant `127.0.0.1`, and `New` refuses any other listener (unit test).
- Live: `[::1]:18790` was refused, and the Host values `0.0.0.0:PORT`, `127.0.0.1` (no port), `LOCALHOST:PORT`, `127.0.0.1:PORT.` and `evil.example:PORT` all got **421**.

**Token**

- 32 bytes from `crypto/rand`, base64url.
- Compared in constant time on SHA-256 digests (`tokenEqual`), so the length does not leak.
- A wrong token and a cookie with one extra character both got 401.
- A cookie for another port's name got 401.
- The address is printed to stdout only. It is not logged: the slog output has only code, method and relative path.
- Error bodies never contain the token.
- `Referrer-Policy: no-referrer` and `<meta name="referrer">` are set. Popups have `window.opener === null` and send no `Referer` (verified in the listener log).

**Cookie**

- `HttpOnly`, `SameSite=Strict`, `Path=/`, no `Expires` (Playwright: `expires:-1`).
- The 303 redirect goes to the fixed path `/`, so there is no open redirect.
- The address bar shows `/` after the exchange.

**CSRF and cross-site requests**

- Every mutation needs an exact `Origin`. Missing, `null` and `http://evil.example` all got 403 `forbidden_origin`.
- `Sec-Fetch-Site` `cross-site` and `same-site` got 403 on every path, including `/`, `/auth` and the static files.
- A body needs `application/json`, matched case-insensitively with parameters allowed. `text/plain` and form encoding got 415, including with chunked encoding and no `Content-Type`.
- No GET route has side effects: the route table lists only read methods, and only `/auth` sets state.
- OPTIONS returns 405 with no CORS headers. No `Access-Control-*` header appears anywhere.
- In Chromium, cross-site `fetch` (both CORS and `no-cors`) failed, and no entry was created.

**Headers**

- CSP `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`, plus `nosniff`, `X-Frame-Options: DENY`, COOP, CORP, `Permissions-Policy` and `no-store` on the API.
- All of these appear on 200, 303, 401, 403, 404, 405, 413, 415 and 421 responses and on static files. The exceptions are in SRV-08.
- Framing from another origin ended in `chrome-error://`.

**Static files and SPA fallback**

- Static files come from an embedded FS with a fixed content-type table.
- Dot segments, backslashes and hidden files are refused, and directories are not listed: `/licenses/`, `/index.html/`, `/.well-known/x`, `/static.go` and `/%2e%2e/%2e%2e/etc/passwd` all got 404.
- `index.html` is served for unknown paths only with `Accept: text/html`.

**API paths**

- `pathIsClean` refuses `RawPath` (any encoded `/`, `\` or `.`), backslashes, NUL, and empty or dot segments. Live, the following all got 400 `bad_path`:
  - `..`, `%2e%2e` and `..%2f`
  - `%5c` and a literal `\`
  - `%00`, `//` and `/./`
  - `a%3a%24DATA` and `%5c%5cserver%5cshare`
- Parameters are then checked with `ValidSlug` (`^[a-z0-9](?:[a-z0-9-]{0,62}[a-z0-9])?$`, with Windows device names refused: con, prn, aux, nul, com1–9, lpt1–9, the same list as Go's `isReservedBaseName`). Live, `CON`, `con`, `nul`, `a:b`, `C:`, `TECHNICAL` and `t%C3%A9cnico` all got 400.
- Entry ids are checked with `ValidEntryID`. Query references go through `ParseTopicRef` (`../x` and `a/..` got 400).
- Paths reaching the filesystem are built only from these validated values.

**Symlinks**

- A symlinked topic file and a symlinked section directory pointing outside the notebook got 404 on GET and DELETE and were absent from search results. The file outside was not deleted.
- A section containing a symlink got 409 `section_not_deletable`.
- On Windows, junctions get `ModeIrregular` and are refused, by reading the code only (SRV-10).

**Bodies and JSON**

- `MaxBodyBytes` is 1 MiB plus 64 KiB. A 2 MiB body got 413 with and without chunked encoding, and a body inflated by escaping got 413.
- A 1 MiB+ entry body inside the limit got 422 `too_long`.
- Unknown fields, trailing JSON values and 100 000-deep nesting got 400 `invalid_json`.
- Headers above about 20 KiB got 431.

**Timeouts**

- `ReadHeaderTimeout` 5 s, `ReadTimeout` 30 s, `WriteTimeout` 30 s, `IdleTimeout` 60 s, measured with raw sockets.

**Concurrency and conflicts**

- `writeMu` serializes write routes, and the notebook layer has its own mutex.
- 10 concurrent PATCHes with the same version gave one 200 and nine 409.
- `go test -race ./...` passes.

**Errors**

- Messages are fixed and `field` is checked against a whitelist.
- A topic with broken YAML containing `SECRET_CONTENT_123` got 500 `notebook_error`. The text appeared neither in the response nor in the log, which showed only `code=yaml_syntax path=sections/technical/broken.md`.
- Paths in logs pass through `output.Line`.

**Read-only mode**

- All 15 write routes got 403 `read_only`, with and without a body.
- `diff -r` of the notebook before and after showed no change.
- The Origin check still runs first.

**Browser opener**

- `exec.Command` is called without a shell. The program is a fixed name per OS and the URL is checked by `validateLocalURL`: http scheme, host exactly 127.0.0.1, valid port, no userinfo or fragment, no characters up to space or DEL.
- The token alphabet is base64url, so `rundll32 url.dll,FileProtocolHandler` receives one argument with no quote, `&`, `^` or space.
- The `open` and `xdg-open` arguments are just as fixed.
- Unit tests cover all three operating systems.

**Generator (`gen/main.go`)**

- `npm ci --ignore-scripts --no-audit --no-fund`, then `npm run build`.
- The copy uses `WalkDir` with `Lstat` semantics, fails on symlinks and special files, skips dot files, caps each file at 8 MiB and requires `index.html`.
- The arguments come from the `go:generate` line. It runs only for developers.

**Frontend**

- Markdown uses markdown-it with `html: false` and is mapped to a fixed set of React elements. There is no `dangerouslySetInnerHTML`, `innerHTML`, `eval` or `new Function` anywhere in `web/src`. ESLint enforces this with `no-unsanitized` and `security`.
- `safeHref` parses with `URL` and checks the protocol after normalization. These were all rendered as plain text:
  - `javascript:`, `JAVASCRIPT:` and ` javascript:`
  - `&#106;avascript:`, `java&#x09;script:`, `javascript&colon;` and `%6Aavascript:`
  - `<javascript:…>`, reference-style `[ref]: javascript:…` and image `javascript:`
  - `data:`, `vbscript:`, `file:`, `\\evil\share`, protocol-relative `//evil.example` and relative `/api/v1/info`
- Images are never loaded: they become links to the image URL, and there were no requests to `evil.example`.
- Links use `target="_blank" rel="noopener noreferrer nofollow"`.
- Playwright on all nine screens, hostile search queries included: **0 dialogs, 0 CSP violations, 0 requests to other hosts**, `window.__xss` undefined, and no `on*` attributes or injected `script`, `iframe`, `img`, `style` or `object` elements. The only `FORM` element was the app's own search form.
- Titles go into `document.title` as text.
- Search highlighting splits text into React text nodes and `<mark>` (`Highlight.tsx`).
- `localStorage` holds only the language code and is validated on read.
- `fetch` uses `credentials: 'same-origin'`.
- Hash routing has no open redirect: `navigate` only sets the hash, and route parameters are encoded with `encodeURIComponent` and then checked by the server.
- Error display uses translated text based on the error code and never shows content from the server.

**Built `webdist`**

- `index.html` has no inline script or style, only `/assets/*.js` and `/assets/*.css` (`modulePreload.polyfill: false`, `assetsInlineLimit: 0`).
- The JS contains no third-party URLs other than `w3.org` namespaces and `react.dev` error-message links.
- A fresh `vite build` of `web/` is **byte-identical** to the committed `webdist/`.
- `.gitattributes` marks `webdist/**` `-text`.

**npm dependencies**

- Every version is exact (`save-exact=true`).
- Lockfile v3: all 398 packages have `integrity` and resolve from `registry.npmjs.org`.
- The production tree is react, react-dom, scheduler, markdown-it and its five dependencies, and two fontsource packages.
- Every direct dependency was published at least 35 days before the first web commit (2026-11-23). The newest is `typescript-eslint` 8.72.0, published 2026-10-19.
- `npm audit --omit=dev` reports 0. Dev-dependency advisories are in SRV-07.

**CI**

- Third-party actions are pinned to full SHAs, which match their tags: checkout v7.0.1 `3d3c42e…`, setup-node v7.0.0 `8207627…`, setup-go v7.0.0 `b7ad1da…` (`git ls-remote`).
- `permissions: contents: read` is set at workflow and job level, `persist-credentials: false` everywhere, there is no `pull_request_target`, and no secrets are used.
- `${{ matrix.race }}` is a static matrix value, not input from a PR.
- Caches are keyed on the lockfile or `go.sum`. GitHub scopes PR caches to the PR ref, so a fork PR cannot poison the default branch's cache.
- The `webdist` job fails when the committed build is out of date.

**Windows test changes**

- No security test was weakened. Two skips were removed:
  - `cmd/sync_test.go`: `TestSyncDoesNotRunHostileHooksOrFsmonitor` no longer skips on Windows.
  - `fake_editor_test.go`: a skip that applied to all of Windows now applies only when `sh` is missing.
- Path changes use `filepath.ToSlash` so that git config values parse on Windows. The assertions are unchanged.
- `TestJournalLimit` only creates its 200 000 fixture files in parallel on Windows. The limit check is unchanged.
- The Windows CI job runs without `-race`, which is documented.

## 6. Residual risks

- **Windows file permissions (documented in `cli/README.md`).** Windows has no POSIX modes, so `0600`/`0700` are not applied there. Notebook files rely on the inherited ACL. A notebook in a shared or redirected folder can be read by others unless the person restricts the ACL. The same applies to temporary files and exported archives.
- **Anyone with the person's OS account** can read the notebook files directly, read the token from the terminal, or use browser automation. The server does not try to defend against the same user.
- **Plain HTTP on loopback.** Traffic is not encrypted. Capturing loopback traffic needs administrator rights on all three operating systems.
- **The token on screen and in the process list.** It appears on stdout and in the opener's arguments (see SRV-02). `--no-open` is the documented mitigation for shared machines.
- **A fixed `--port`.** Another local user can bind the port first; the server then fails to start, which is safe. After the server stops, a local user can bind the old port and receive the old cookie, which no longer works once the run ended.
- **Link following.** Notebook links can lead to phishing pages. Links are restricted to http(s) and opened with `noopener noreferrer`. Spoofing is described in SRV-11.
- **Browser extensions** run with the page's privileges and are out of scope.

## 7. Dependency and CI notes

- Go: `go.mod` pins `toolchain go1.27.4`. Direct dependencies are unchanged by this diff apart from the toolchain bump. `go vet` is clean. govulncheck could not run here; rely on the CI `vuln` job (SRV-14).
- npm: production `npm audit` is clean. There are 7 moderate advisories in dev dependencies (SRV-07). Consider the full audit in CI and `--ignore-scripts` in the `web` job (SRV-06).
- `web/.npmrc` sets `legacy-peer-deps=true` to work around an npm 10 peer-resolution crash. Peers are listed explicitly. This setting weakens npm's peer-conflict checks, so review it when dependencies change.
- CI: the setup is good: SHA pins, least privilege, no `pull_request_target`, no secrets, no persisted credentials, and a reproducibility check of `webdist`. The `web` and `cli` workflows run on `push` to any branch and on `pull_request`. Fork PRs get a read-only token and no secrets.

## 8. Re-verification at bb626c9

| | |
|---|---|
| Commit | `bb626c9` (`git diff 6ad390c..bb626c9`: d5649ef, da41a6c, f7f67bd, 6a297cb, 5c822a9, bb626c9) |
| Date | 2026-11-30 |
| Scope | `cli/internal/server`, `cli/internal/cmd/serve.go`, `web/src/api`, `web/src/main.tsx`, `web/src/lib/router.ts`, `web/src/markdown`, docs, `webdist` |
| Method | Code reading of the diff. The binary was built from `bb626c9` and run on a template notebook (`trading-bots-developer`) seeded with hostile files: `serve --no-open --port 18791`, probed with curl, and driven with Playwright 1.x (headless Chromium). A plain logging HTTP server listened on `127.0.0.1:18799`. |

### SRV-01: Verified fixed

**Server.**

- No cookie anywhere. `grep -rn 'Set-Cookie\|SetCookie\|document.cookie' cli/internal web/src` (non-test) finds nothing. `Set-Cookie` was absent from the responses to `/`, `/auth?token=T`, `/auth?token=x`, `/api/v1/info`, `/nope` and `/assets/x.js`. Playwright's `context.cookies()` was `[]` after login and at the end of the run.
- `authenticated` (`middleware.go:87-98`) accepts only exactly one `Authorization` header with the prefix `Bearer ` (matched without regard to case) and compares the rest with `tokenEqual` (SHA-256 of both sides, then `subtle.ConstantTimeCompare`). curl against `/api/v1/info`: no header 401; old cookie `bearings_session_18791=T` 401; `?token=T` 401; HTTP Basic with T as password 401; two identical Bearer headers 401; `Bearer  T` (two spaces) 401; wrong token 401; `Bearer T` 200; `bearer T` 200 (RFC 7235 makes the scheme case-insensitive).
- The Host, Origin, Sec-Fetch-Site and content-type checks are untouched by the diff (only `serveAuth` and `authenticated` changed in `middleware.go`). Probed again: `Host: evil.com:18791` 421 on `/api` and `/auth`; `Sec-Fetch-Site: cross-site` 403 on `/api` and `/auth`; POST without Origin 403 `forbidden_origin`; POST with `Origin: http://127.0.0.1:18799` 403; POST with `text/plain` 415; POST with correct Origin and no Bearer 401.
- `/auth?token=T` answers `303`, `Location: /#token=T`, `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, `Content-Length: 0` (no body that repeats the Location). HEAD is the same. A wrong token gives the generic JSON 401 without echoing the token. The token did not appear in the server's stderr log.

**Web.**

- `bootstrapSession()` runs in `main.tsx` before `createRoot`. The imported modules do no network or navigation work at import time. A fetch wrapper installed with `addInitScript` saw 0 requests while `location.href` still held the token. After loading `/auth?token=T`: the final URL is `http://127.0.0.1:18791/#/`; `navigation.entries()` lists only `http://127.0.0.1:18791/#/`; the token is in `sessionStorage['bearings.token']` and not in `localStorage`. Every `/api/` request carried `Authorization: Bearer T` and no `Cookie` (`credentials: 'omit'`). The only request whose URL held the token was the `/auth?token=T` navigation itself. No request carried the token in `Referer`.
- **Other ports (original repro).** These requests reached the listener on `127.0.0.1:18799`, and none carried a cookie, an `Authorization` header or a `Referer`: a Markdown link in a topic, a topic resource link, a typed navigation in the same tab, and a navigation after the user went back. Listener log: `/leak-md Cookie=None Auth=None Referer=None SFS=same-site`, `/leak-res … SFS=same-site`, `/typed … SFS=none`. A `fetch` from a page on that port to `http://127.0.0.1:18791/api/v1/info` with `credentials: 'include'` failed (no CORS headers, and no credential to send anyway). `sessionStorage` is per origin, so another port cannot read it.
- **Crafted hashes.** `#token=T&x=1`, `#token=T?#/journal` and `#token=%E0%A4%A` are consumed whole as the token value and removed from the address. The stored value is then wrong, so the tab shows the "not signed in" message. `#/x#token=T` does not start with `#token=` and is left alone: it is routed as an unknown page and not stored. In every case the token is never sent anywhere: fragments are not transmitted, and the router ignores `#token=…` (`router.ts:21`).
- **Hostile notebook / session fixation.** `safeHref` refuses fragment-only and relative links, so `[x](#token=attacker)` renders as text. Absolute same-origin links do render: `http://127.0.0.1:18791/#token=attacker` in a Markdown link or a resource, `/auth?token=attacker` and `/#/x#token=attacker`. Each opens with `target="_blank" rel="noopener noreferrer nofollow"`. That is a fresh browsing context with its own `sessionStorage`, so the original tab kept the right token after every click (verified). The new tab stored `attacker` and showed "not signed in". `/auth?token=attacker` gave 401. Writing `#token=attacker` into the current tab and then reloading does replace the stored token, but this needs the user to do it. **Fixation does not matter here.** The server accepts only its own random per-run token, so an attacker-chosen value can never authenticate. The worst outcome is a signed-out tab, which is fixed by reopening the printed address. No finding.
- **History.** The tab's session history no longer holds the token (above). The browser's global, on-disk history could not be checked: headless Chromium keeps no `History` database. A desktop browser normally records the `/auth?token=T` address it was asked to open. This was already noted under SRV-02, and the token is valid only for the run. See SRV-16 for the docs wording.
- **CSRF.** Still impossible. The credential is never sent ambiently (no cookie, no HTTP auth). Every mutating request needs a custom `Authorization` header, which a cross-origin page cannot add without a CORS preflight, and the server never answers one. The Origin, Sec-Fetch-Site and JSON content-type checks are still enforced.

### SRV-05: Verified fixed

`withinLimits` (`Markdown.tsx:61-89`) walks the parsed token stream, including inline children, iteratively. It enforces ≤ 100 000 opening/leaf tokens, ≤ 50 cells per row, ≤ 1 000 rows per table and nesting depth ≤ 32. It runs before any React element is created. Above any limit the whole source is shown in `<pre class="md-plain">` under a translated notice. Timings below are from hash change to the end marker in the DOM, in headless Chromium, with topic notes written as files:

| Note (~250 KB unless noted) | Before | bb626c9 | Result |
|---|---|---|---|
| 62 500-column table (original repro) | 21 786 ms | **330 ms** | fallback, `<pre>` text equals the source |
| Many 50×1 tables (tokens over the cap) | n/a | 220 ms | fallback, exact |
| One cell holding `*a*`×80 000 | n/a | 151 ms | fallback, exact |
| `>`×200 (deep nesting) / nested lists ×30 | n/a | 33 / 84 ms | fallback, exact |
| 3 000 reference definitions + ~31 000 reference links | n/a | 304 ms | rendered, 19 154 elements |
| `<div>…</div>` blocks (`html: false`) | n/a | 305 ms | rendered as escaped text, 0 HTML elements |
| Largest in-limit tables: 50×600 and 50×985 empty cells (61 KB / 100 KB) | n/a | 398 / 477 ms | rendered, 30 706 / 50 291 elements |
| `a\n`×49 000 (98 KB, just under the token cap) | n/a | 303 ms | rendered, 49 001 elements |

The cap cannot be bypassed within one note. With `html: false`, markdown-it emits no `html_block`/`html_inline` tokens. Inline children are counted. Reference definitions produce no tokens. Many small tables hit the token cap. The fallback always shows the full source. Across notes the limits do not hold: see SRV-15.

### Regression checks

- `cd cli && GOTOOLCHAIN=auto go test -race ./...`: all packages pass (`server` and `cmd` re-run with `-count=1`). `go vet ./...` is clean.
- `cd web && npm ci --ignore-scripts && npm test`: 149 tests pass.
- `cd cli && GOTOOLCHAIN=auto go generate ./internal/server/...` followed by `git status --porcelain`: empty, so the committed `webdist` matches the source. `webdist/index.html` has one external module script and one external stylesheet: no inline script, no inline style and no `style=` attributes.
- `docs/serve.md`, `docs/serve.es.md`, `web/README.md` and `doc.go` no longer mention a cookie session. They now say the token is valid for the whole run, which resolves the "one-time" wording part of SRV-02. SRV-02 itself stays Open, because the token is still reusable.

### SRV-15 (Low): the Markdown limits apply per note, not per page: the journal page renders 100 in-limit entries and freezes the tab for about 14 s

**Description.** `MARKDOWN_LIMITS` is checked separately by each `<Markdown>` instance. `JournalPage` loads `PAGE = 100` entries (`JournalPage.tsx:15`), and "load more" adds 100 more each time. Each `EntryCard` renders its whole body (≤ 64 KiB, `MaxEntryBodySize`). A body of about 50 KB fits under every limit, and 100 such bodies give millions of elements on one page. `SectionsPage` has the same per-instance pattern (≤ 500 sections × 2 000-character descriptions), but at much lower density. It was not measured.

**Evidence.** 100 journal entries were written as files, each a 50-column table with 975 rows of empty cells (50 993 bytes, under 1 000 rows and 100 000 tokens). Opening `#/journal` took **14 368 ms** until all 100 bodies were in the DOM, with 4 979 068 elements and no fallback. With bodies of `a\n`×32 000 (64 KiB): 9 061 ms and 3 201 068 elements. With bodies over a per-note limit (all 100 fall back to `<pre>`): 7 424 ms. Even the fallback path is slow for 6.4 MB of note text on one page.

**Impact.** The same as the original SRV-05, on a different page. A notebook imported from someone else's archive (attacker c) can make the journal page hang. Templates cannot ship journal entries (SPEC §1), so an archive is needed. There is no data exposure, and the rest of the UI and the CLI still work.

**Recommended fix.** Bound the cost per page, not only per note. For example: render entry bodies in the list collapsed or truncated (say, the first ~2 000 characters or ~1 000 tokens, with "show more" rendering that single entry with the per-note limits); lower the page size; or share a token budget across the `<Markdown>` instances of one page and fall back to plain text once it is used up. Add a test with 100 maximal in-limit entries.

### SRV-16 (Info): `docs/serve.md` says the token is removed from "the history"; only the tab history is cleaned

**Description.** `docs/serve.md:75-77` says that the page "removes it from the address bar and the history". `docs/serve.es.md` says the same. `history.replaceState` removes the token from the tab's session history, as verified with `navigation.entries()`. Desktop browsers also keep a global, on-disk history. It usually records the `/auth?token=T` address the browser was launched with, and it may record `/#token=T` too. `replaceState` cannot remove those entries.

**Impact.** Small. The token is valid only while the server runs, and anyone who can read the browser profile is the same OS user (out of scope). The docs promise slightly more than the code delivers.

**Recommended fix.** Say "the tab's history", and note that the browser's own history may keep the address until the server stops, at which point the token is worthless.

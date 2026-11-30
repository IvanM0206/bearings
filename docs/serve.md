# Bearings web interface (`bearings serve`)

*Español: [serve.es.md](serve.es.md)*

`bearings serve` starts a local web server on your computer and opens your
notebook in the browser. It is the same notebook the `bearings` commands use,
shown as pages you can read and change. Nothing leaves your machine: the
server listens on `127.0.0.1` only, and the page makes no requests to other
sites.

```
bearings serve [--port N] [--read-only] [--no-open] [--notebook DIR] [--lang en|es]
```

## Quick start

You need only Go (1.27 or later, see `cli/go.mod`) and `git`. Go downloads the
exact toolchain it needs by itself when `GOTOOLCHAIN=auto` (the default).

### Windows (PowerShell)

```powershell
git clone https://github.com/IvanM0206/bearings.git
cd bearings
git checkout <branch-or-tag>
cd cli
go build -trimpath -o bearings.exe .\cmd\bearings
.\bearings.exe init --template trading-bots-developer --name "My first role"
.\bearings.exe serve
```

### macOS and Linux

```sh
git clone https://github.com/IvanM0206/bearings.git
cd bearings
git checkout <branch-or-tag>
cd cli
go build -trimpath -o bearings ./cmd/bearings
./bearings init --template trading-bots-developer --name "My first role"
./bearings serve
```

Replace `<branch-or-tag>` with the version you want to run. Then:

1. `init --template` creates the notebook in `~/bearings` (or wherever
   `--notebook` or `BEARINGS_NOTEBOOK` points). It only works on an empty or
   new directory. Run `./bearings init --list-templates` to see the built-in
   templates (`trading-bots-developer` in English, `trading-bots-developer-es`
   in Spanish). Leave out `--template` to start with a blank notebook.
2. `serve` prints an address and opens it in your browser.

Keep the terminal open while you use the interface. Press **Ctrl+C** to stop.

## Flags

| Flag | Meaning |
|---|---|
| `--port N` | Listen on port `N` (0 to 65535). Without it, the system picks a free port, so the address changes on every run. Use a fixed port only when you need one. |
| `--read-only` | Show the notebook but refuse every change from the browser. The command line still works. |
| `--no-open` | Do not open the browser; only print the address. Use it on shared machines (see below). |
| `--notebook DIR` | The notebook folder. Default: `$BEARINGS_NOTEBOOK`, else `~/bearings`. |
| `--lang en\|es` | Language of the messages printed by the command. The interface itself follows the language you pick in the page. |

## What you see

When `serve` starts, the terminal shows:

```
http://127.0.0.1:52417/auth?token=...
```

- The address is printed on stdout and the browser opens it. The `token` is a
  random secret that is valid for the whole run (it is not one-time). The
  server redirects to `/#token=...`; the page reads the token, keeps it in
  this browser tab (`sessionStorage`) and removes it from the address bar and
  the history. No cookie is used. Keep the address private: anyone who has it
  can use the notebook until you stop the server.
- Each browser tab is its own session. If you open the interface in a new tab
  by typing `http://127.0.0.1:PORT/`, or after closing the tab, the tab has no
  token and you see the message *"This session is not signed in. Open the
  address that `bearings serve` printed in your terminal..."*. Open the
  address from the current terminal session again (a tab you duplicate or
  reload keeps its token; a tab you open by hand does not).
- Stopping the server (Ctrl+C) ends the session. Starting it again gives a new
  token and, unless you use `--port`, a new port, so old addresses stop
  working.
- With `--read-only`, the terminal says so and the interface disables every
  change.
- Changes are written straight to your notebook files, with the same safety
  checks as the commands. If a file was changed by another program (or by the
  command line) after the page loaded it, the change is refused with a
  conflict and nothing is overwritten. Reload the page and try again.

## Security model

In plain words:

- **Only this computer.** The server listens on `127.0.0.1`, the loopback
  address. Other computers on your network cannot reach it. The address is not
  configurable.
- **A secret per run.** The token is 256 random bits, created when the server
  starts and never saved. Every API request needs the header
  `Authorization: Bearer <token>`. Other programs and other users of your
  computer cannot read the notebook through the API without it.
- **No cookie.** Browsers send cookies to every port of `127.0.0.1`, so a
  cookie would hand the token to any other local web service you visit. The
  page keeps the token in `sessionStorage`, which belongs to this exact
  address and port, and sends it only to its own server. The token travels in
  the URL fragment (`#token=...`), which browsers never send to a server or
  in a `Referer`, and the page removes it right away. The server sets no
  cookie and ignores any it receives.
- **Wrong host names are refused.** A page on another site can point a domain
  name at `127.0.0.1` (DNS rebinding). The server answers only to
  `127.0.0.1:PORT` and `localhost:PORT`; anything else gets `421`.
- **Other sites cannot act for you.** Changes need an `Origin` header that
  matches the server, and a JSON body. Requests that the browser marks as
  coming from another site are refused. The server never sends CORS headers,
  so other pages cannot read responses either.
- **Strict page rules.** Every response carries a Content-Security-Policy that
  allows scripts and styles only from the server itself (no inline code,
  nothing from other hosts, no `eval`), plus `nosniff`, `X-Frame-Options:
  DENY`, `Referrer-Policy: no-referrer` and a restrictive `Permissions-Policy`.
  API responses are never cached.
- **No third-party requests.** The interface is embedded in the program. It
  loads no fonts, scripts, analytics or images from elsewhere.
- **Notebook text is data.** Titles and notes are shown as text, never as HTML.
- **Read-only mode.** `--read-only` refuses every change with `403`, whatever
  the page sends.
- **One token in the process list.** While the browser is being launched, the
  address (with the token) is an argument of the program that opens it
  (`xdg-open`, `open` or `rundll32`). Other users of the same machine can see
  it in the process list for that moment (and, if the browser was not
  already running, for as long as that browser process lives). On a shared machine, use
  `--no-open` and paste the address into your browser yourself. The token
  still works until you stop the server, so do not paste it anywhere else.

## Troubleshooting

**The browser does not open.** The terminal prints *"Could not open the
browser; open the address above yourself."* Copy the address from the terminal
into your browser. On Linux, `xdg-open` must be installed. On a headless
machine, use `--no-open`.

**"cannot listen on 127.0.0.1" (port in use).** Another program uses the port
you asked for. Leave out `--port` to get a free port, or choose another number.

**401, or "This session is not signed in".** This tab has no token (for example you typed the address
by hand or opened a new tab) or it belongs to an earlier run. Open the address printed by the current `bearings serve`
(the one with `/auth?token=`). If you restarted the server, use the new address.

**The page is blank.** Reload the page. Make sure the terminal still shows
the server running and that the address is `http://127.0.0.1:PORT/...` with
the port of this run. If it still does not load, open the browser's developer
console, note the first error it shows, and report it with your Bearings
version.

**"Read-only mode" and changes refused.** You started with `--read-only`. Stop
the server and start it without that flag.

**A change says it conflicts.** The notebook file changed after the page read
it. Reload the page, check what changed (for example with `git diff` if you use
`bearings sync`), and make the change again.

## For contributors

This section is for people who change the server or the interface. The package
is `cli/internal/server` (see its `doc.go` for the threat model).

### API

Base path: `/api/v1`. Every route needs the `Authorization: Bearer <token>` header. Routes are defined
in one table, `buildRoutes` in `cli/internal/server/api.go`; `GET` routes also
answer `HEAD`. Write routes are refused in read-only mode.

| Method | Path | Access |
|---|---|---|
| GET | `/api/v1/info` | read |
| GET | `/api/v1/sections` | read |
| GET | `/api/v1/sections/{slug}` | read |
| GET | `/api/v1/sections/{slug}/topics` | read |
| GET | `/api/v1/outline` | read |
| GET | `/api/v1/topics/{section}/{topic}` | read |
| GET | `/api/v1/journal` | read |
| GET | `/api/v1/journal/{id}` | read |
| GET | `/api/v1/role-path` | read |
| GET | `/api/v1/progress` | read |
| GET | `/api/v1/search` | read |
| POST | `/api/v1/sections` | write |
| PATCH | `/api/v1/sections/{slug}` | write |
| DELETE | `/api/v1/sections/{slug}` | write |
| POST | `/api/v1/sections/{slug}/move` | write |
| POST | `/api/v1/sections/{slug}/reorder` | write |
| POST | `/api/v1/sections/{slug}/topics` | write |
| PATCH | `/api/v1/topics/{section}/{topic}` | write |
| DELETE | `/api/v1/topics/{section}/{topic}` | write |
| POST | `/api/v1/topics/{section}/{topic}/move` | write |
| POST | `/api/v1/topics/{section}/{topic}/reorder` | write |
| POST | `/api/v1/topics/{section}/{topic}/status` | write |
| POST | `/api/v1/topics/{section}/{topic}/advance` | write |
| POST | `/api/v1/journal` | write |
| PATCH | `/api/v1/journal/{id}` | write |
| DELETE | `/api/v1/journal/{id}` | write |

Outside `/api/`, two more paths exist: `GET /auth?token=...` (checks the
token and redirects to `/#token=...`, with no cookie) and the embedded interface
files under `/` (no token needed, no notebook data). An unknown path returns
`index.html` only when the browser asks for a page (`Accept: text/html`);
other requests get `404`.

Request bodies are JSON with unknown fields rejected. Updates carry the
`version` the client read (an opaque string); a stale version gets `409`.

### Errors

Every error, including those of static files, has this shape:

```json
{"error": {"code": "invalid_slug", "message": "Invalid name.", "field": "slug"}}
```

`message` is a fixed English sentence for logs. The interface translates
`code`. `field` appears only for a fixed set of API argument names, never for
a name taken from a file. Responses never contain file contents, absolute
paths or file names.

| Status | Codes |
|---|---|
| 400 | `bad_path`, `invalid_json`, `missing_version`, `invalid_version`, `invalid_slug`, `invalid_reference`, `invalid_entry_id`, `invalid_date`, `invalid_query` |
| 401 | `unauthorized` |
| 403 | `forbidden` (cross-site request), `forbidden_origin`, `read_only` |
| 404 | `not_found` (also for links and special files, which are never followed) |
| 405 | `method_not_allowed` (with an `Allow` header) |
| 409 | `already_exists`, `conflict` (file changed since it was read), `ambiguous`, `section_not_deletable` |
| 413 | `payload_too_large` |
| 415 | `unsupported_media_type` (body must be `application/json`) |
| 421 | `bad_host` |
| 422 | `empty`, `too_long`, `control_character`, `invalid_value`, `out_of_range`, `topic_section_mismatch`, `limit_exceeded` |
| 500 | `notebook_error`, `internal` |

Requests are checked in this order: Host (`421`), `Sec-Fetch-Site` (`403`),
`OPTIONS` (`405`), then for `/api/` paths: path form (`400`), bearer token (`401`),
route match (`404` or `405`). Mutating requests then need a matching `Origin`
(`403`), are refused in read-only mode (`403`), and need a JSON body of an
allowed size (`413` or `415`).

### Building the interface

The interface source is `web/` (React and TypeScript, see
[`web/README.md`](../web/README.md)). The Go server embeds its build output:

- `cli/internal/server/static.go` has `//go:embed all:webdist` and a
  `//go:generate go run ./gen ../../../web webdist` directive.
- `cli/internal/server/gen/main.go` (the generator) runs `npm ci
  --ignore-scripts` and `npm run build` in `web/`, then replaces `webdist/`
  with a byte-for-byte copy of `web/dist`. It fails on symlinks or special
  files in the output and skips hidden files. It needs Node.js 22 or newer
  (`npm` on the `PATH`).
- `cli/internal/server/webdist/` is committed. Building `bearings` needs Go
  only.

To change the interface:

```sh
cd cli
go generate ./internal/server/...
git add internal/server/webdist
```

Output is reproducible: file names carry a content hash and the copy does
not change timestamps or contents, so the same sources give the same tree.
The CI job `webdist` (`.github/workflows/web.yml`) runs `go generate` and fails if
`git status --porcelain -- internal/server/webdist` is not empty, so a committed
`webdist` that does not match `web/` fails the build. Only people who change
`web/` need Node.js.

## Related

- [`cli/README.md`](../cli/README.md): the `bearings` command-line tool.
- [`mcp.md`](mcp.md): the MCP server (`bearings mcp`) for AI assistants.

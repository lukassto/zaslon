# Security of the dashboard

`zaslon ui` starts a small web server on your machine. This page says what it accepts, how a browser session begins, what a change needs, and what no design here can fix. The commands are in the [CLI reference](../reference/cli.md#ui) and the routes in the [dashboard API](../reference/dashboard-api.md).

## Who could attack a local server

- A web page in your browser. It can send requests to `127.0.0.1`, and it can make its own domain resolve to `127.0.0.1` (DNS rebinding) so the browser treats the server as the page's own origin.
- Another user of the machine, and another local program of yours.
- The agent. It runs as you, it can run `curl 127.0.0.1`, and it can read the files you can read.

## What the server does

- It binds `127.0.0.1` and nothing else. There is no `--host` flag and no setting for another address. The port is random and free at each start, `--port` picks one for a bookmark.
- Every request, including static files, the live feed and error pages, passes one gate. The peer must be a loopback address, and the `Host` header must be exactly `127.0.0.1:<port>` or `localhost:<port>`, otherwise the answer is 421. That ends DNS rebinding, because a rebound name carries its own name in `Host`.
- The first request to a new server carries a launch ticket. It is valid once and for 20 seconds, is held only in memory and is printed only to a terminal. The server swaps it for a session cookie (`HttpOnly`, `SameSite=Strict`, no `Domain`) and a session key, and redirects, so the ticket leaves the address bar, the history and the referrer.
- The cookie alone opens nothing on the API. A cookie ignores the port, so the browser also sends it to every other web app on `127.0.0.1`, and `SameSite=Strict` does not help because all ports of one host count as the same site. Such an app could replay the cookie. So the server hands out a second secret, the session key, only in the redirect of the ticket exchange, in the fragment of the address (`/#zk=...`). A fragment never goes to any server. The page moves it into `sessionStorage`, which belongs to the origin including the port, removes it from the address and sends it as the header `X-Zaslon-CSRF` on every API request, reads included. The live feed cannot set a header, so there the key is the query parameter `csrf`, which is never logged. The page itself holds no secret. A new tab has no key: run `zaslon ui` again.
- Wrong guesses are throttled, not locked. Anyone who can reach the port can send a wrong ticket, and a web page needs only an image tag for it, so a lock that stopped everything would let a stranger take the dashboard away from you. Five wrong tickets or control secrets within a minute make further wrong guesses answer 429 until the minute has passed. A valid ticket, a valid session and the right control secret are never refused. A request without a cookie, or with a stale one, is no guess and is not counted. A session that is idle for the idle time (30 minutes) is forgotten, and at most 16 sessions exist at once: a new one replaces the one unused longest.
- On macOS and Linux the browser is opened on a file that only you can read and that holds the link, not on a command line that another process could list with `ps`. The file is removed after the exchange.
- A change is a `POST`, `PUT` or `DELETE` with a JSON body, the session key in the header `X-Zaslon-CSRF`, an `Origin` that equals the origin of the page, and `Sec-Fetch-Site: same-origin` when the browser sends it. A request without `Origin` is refused. Nothing changes on a `GET`.
- There are no CORS headers, no JSONP and no WebSocket. The live feed is a plain `GET` with the cookie.
- The policy is `default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`, together with `nosniff`, `no-store`, `no-referrer` and `Cross-Origin-Resource-Policy: same-origin`. The pages have no inline script or style. Your theme is served as `/theme.css`. Commands and paths from the audit log are inserted as text, never as markup.
- There is no endpoint that runs a command, reads a file by path or serves a directory. The static files are the ones compiled into `zaslon-ui`, and only from a fixed list of folders.
- The server stops on Ctrl-C, on SIGTERM and after 30 idle minutes. A second `zaslon ui` finds the running server and prints a fresh link for it, valid for 15 seconds. The caller sends a random nonce and accepts the link only when the answer carries a proof over it that is made with the control secret, and when the link is the launch link of the recorded port. A leftover record of a crashed server, with another program on its port, cannot choose what the browser opens.

## What a change needs

The dashboard starts read-only. A change needs, in this order:

1. You press "Enable changes" in the bar at the bottom of the page, or in the "Changes are off" dialog that a write button opens. That arms the session. It is only a switch in the page and proves nothing by itself.
2. The change goes through the same command that you would type, `zaslon learn --apply`, `zaslon allow --dir` and so on, started by the server with `--ui-confirmed`. These commands refuse in an agent session, when a hook starts them, and while a possession factor is on, and they need the [proof of human presence](../reference/cli.md#proof-of-human-presence): a system prompt that a script cannot answer for you.
3. A strong proof opens a grace window for the dashboard session, so that several changes in a row ask once. The token of the window lives only in the memory of the server.

The writes of the server itself (trusted hosts, grants) skip the command but not the proof: they prove presence before they write, and the Grants tab calls the same service as `zaslon grant`, so a refused folder, the lifetime limits and the two confirmations of a forever grant are enforced on the server and not only in the page. Revoking a grant tightens the guard and needs the armed session only.

The audit log records every change with `confirmed_by: ui`. The log cannot prove that a click happened, it records what the caller claimed. The proof is the system prompt.

## The agent

The selfprotect rules stop an agent from running `zaslon ui` and `zaslon ui install`, and from reaching the port of the server with `curl`, `wget`, `nc`, a Python or Node one-liner or a similar tool. The server answers 401 to every request without the session cookie and 403 to every API request without the session key, reads included, because the audit log is sensitive. The ticket exists only in your terminal and in the one file that opens your browser. That file is written only when a browser is started, lives in a directory with the mode 0700 as a file with the mode 0600, and is removed as soon as the ticket is used. Its path, `zaslon-ui-launch-*/open.html`, is denied to an agent for reading and writing. The record of the running dashboard, `ui-instance.json`, holds the secret that a second `zaslon ui` uses to ask for a link. It has the mode 0600, and the selfprotect rules deny an agent reading or changing it, like the other guard state.

## What remains

An agent that runs outside the hook, as your user, can read the memory of your browser or the cookie store and drive the server like you. The dashboard is no stronger a boundary than your account. What stays true in that case is that a change still needs the system prompt, which such a process cannot answer.

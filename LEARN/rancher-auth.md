# Rancher authentication — study notes

> How Rancher auth works end to end: providers (local, LDAP/AD, OIDC, SAML,
> OAuth), tokens, and the flows. Plus the one that matters most for us: a
> **headless connect right after we create a cluster — no web UI, no prompt**.
>
> Companion to `rancher-cli.md` (how the CLI drives these), `norman-api.md` (the
> `/v3` + `/v3-public` endpoints), and `os-keychains-and-secret-service.md` (where
> the resulting token is stored).

## 1. The mental model

Rancher auth has three layers:

1. **Authentication** — *who are you?* Handled by an **auth provider**. The
   **local** provider (username/password in Rancher's own DB) is always present;
   admins can enable **one** external provider (LDAP/AD, OIDC, SAML, or an OAuth
   provider like GitHub). You authenticate against a provider and Rancher mints a
   **token**.
2. **Tokens** — *proof of who you are.* A bearer token in the form
   `Authorization: Bearer <access-key>:<secret-key>` (e.g. `token-abc12:xyz…`).
   Two kinds:
   - **Session token** — short-lived, created by a login (a browser session or a
     provider sign-in).
   - **API key** — a token you create deliberately (`/v3/token` or
     `rancher create token`), optionally long-lived, for CLI/automation.
   Tokens are first-class objects: list/create/delete under `/v3/tokens`.
3. **Authorization** — *what may you do?* RBAC (global roles,
   cluster/project role templates, bindings). Independent of which provider
   authenticated you. (See `norman-api.md` / the `access` commands.)

The key split for us: **authentication is provider-specific and often
interactive; a token is provider-agnostic and always works as a bearer header.**
So "connect to Rancher" ultimately means "obtain a token."

## 2. The providers, and whether each can be headless

| Provider | How the user proves identity | Headless (no browser)? |
|---|---|---|
| **local** | username + password in Rancher's DB | **Yes** — POST the credentials to the public login endpoint |
| **LDAP / Active Directory** | username + password, Rancher binds to the directory | **Yes** — same public login endpoint, provider = `activedirectory`/`openldap`/`ldap` |
| **OIDC** | redirect to the IdP; tokens exchanged | Partly — **device-code** or **auth-code** flow; both need a browser once |
| **SAML** (Okta, Keycloak-SAML, ADFS, Shibboleth, Ping) | browser redirect to the IdP, POST assertion back | **No** — inherently browser-based |
| **OAuth with server-held secret** (GitHub, Google OAuth, Azure AD v1) | browser OAuth consent | **No** from the CLI — the client secret lives on the server; the CLI reports `CAPABILITY_UNSUPPORTED` — create an API key in the UI and use the token instead |

Rule of thumb: **username/password providers (local, LDAP, AD) can be fully
headless** by POSTing the credentials; **browser-based providers (SAML, GitHub,
most OIDC)** need a human once — after which you can mint a long-lived API key and
go headless from then on.

### The public login endpoint (the headless door)

```
POST /v3-public/<providerType>Providers/<configName>?action=login
Content-Type: application/json
{ "username": "<user>", "password": "<pass>", "responseType": "token", "ttl": 0 }
→ 201 { "token": "token-abc12:xyz…", "type": "token", ... }
```

- `local` → `POST /v3-public/localProviders/local?action=login`.
- LDAP/AD → `POST /v3-public/activeDirectoryProviders/activedirectory?action=login`
  (names vary: `openLdapProviders/openldap`, `ldapProviders/…`). The exact path is
  the provider's object under `/v3/<type>configs`; list enabled ones at
  `GET /v3-public/authProviders` (no auth required).
- `responseType: "token"` returns the token in the body (vs `cookie` for a
  browser session). `ttl: 0` = non-expiring (a session login usually sets a TTL).

OIDC/SAML/OAuth instead start a redirect: `GET /v3-public/authProviders` gives each
provider's `loginUrl`/redirect; the CLI's `--auth-flow devicecode` prints a URL +
code, `authcode` opens a browser and catches the callback on a local port.

## 3. How rancher-cli (v0.1.0-beta.2) maps to this

`rancher auth login <name> --url <url>` with:

- **`--token-stdin`** — you already have a token/API key; piped in, verified,
  stored. Provider-agnostic. **The one fully-scriptable path.**
- **`--auth-provider <name>`** — sign in via a provider. For **local/LDAP/AD** the
  CLI **prompts for username + password on the terminal** (no flags for them, and
  the password prompt needs a TTY — so from a TUI it needs a **terminal handover**,
  not plain stdin). For **OIDC/SAML** add `--auth-flow devicecode|authcode`.
- **GitHub & server-secret OAuth** → `CAPABILITY_UNSUPPORTED` (exit 11); use a
  token.
- The provider login mints its own **purpose-made, individually revocable token**
  behind the scenes.

Details: `rancher-cli.md` §3 and the clone's `skills/rancher/references/auth.md`.

beta.3 is expected to change login — we keep all of this behind the
`internal/rancher` runner so the surface swap is localized ([[rancher-cli-pin-beta2]]).

## 4. Tokens — session vs API key

- **Session token**: from a login; has a TTL; good for a working session.
- **API key**: created on purpose for automation; can be non-expiring and
  described. Create it with the session token as Bearer:

  ```
  POST /v3/token
  Authorization: Bearer <session-token>
  { "type": "token", "description": "rancher-tui", "ttl": 0 }
  → { "token": "token-def34:…" }   // the secret is shown ONCE
  ```

  Or `rancher create token` once logged in. Revoke with `DELETE /v3/tokens/<id>`
  or `rancher delete token`.

Store tokens in the OS keychain (rancher-cli does this), never in our YAMLs, never
in logs (see `os-keychains-and-secret-service.md`).

## 5. ⭐ Headless connect right after we create a cluster (what we want)

When rancher-tui's deployer stands up a Rancher, it installs it with a
**`bootstrapPassword`** (Helm `--set bootstrapPassword=…`; see the orchestrator
templates). **We already know the server URL and the bootstrap password**, so we
can connect with **no web UI and no interactive prompt**:

```
# 1. First-login as admin with the bootstrap password → a session token
POST https://<rancher>/v3-public/localProviders/local?action=login
{ "username": "admin", "password": "<bootstrapPassword>", "responseType": "token" }
→ { "token": "token-xxxxx:session…" }

# 2. First-boot housekeeping Rancher expects (idempotent; skip if already set):
#    - set the server URL so agents/UI work:
PUT /v3/settings/server-url        { "value": "https://<rancher>" }   # Bearer session
#    - accept the EULA / telemetry choice if the server requires it:
PUT /v3/settings/telemetry-opt     { "value": "out" }
#    - (optional) rotate the admin password away from the bootstrap value:
POST /v3/users?action=changepassword { "currentPassword": "<bootstrap>", "newPassword": "<new>" }

# 3. Mint a long-lived API key for the TUI:
POST /v3/token                     { "type":"token","description":"rancher-tui","ttl":0 }   # Bearer session
→ { "token": "token-yyyyy:apikey…" }

# 4. Hand that API key to rancher-cli — done, fully headless:
printf '%s' 'token-yyyyy:apikey…' | rancher auth login <name> --url https://<rancher> --token-stdin
```

Notes & caveats:
- Step 1 works while the bootstrap password is still valid (before it is changed).
  If someone already changed the admin password, use that instead.
- Some Rancher versions **require** setting `server-url` and answering the EULA
  before other calls succeed — do step 2 defensively and ignore "already set."
- `ttl: 0` makes a **non-expiring** API key; prefer a bounded TTL + renewal for
  production. For a throwaway test Rancher, 0 is fine.
- Verify TLS: a freshly-installed Rancher often has a self-signed cert — pass the
  CA (`--cacert`) or, for a disposable test box, the CLI's insecure path, loudly.
- **Never log the bootstrap password or the token.** The bootstrap password is
  already in our cluster config (deployer-set); mint the API key, hand it over,
  and don't persist extra copies.

### How this maps to our code (proposed)

A small bootstrap helper (raw HTTP to `/v3-public` + `/v3/token`, no CLI session
needed yet) that takes `{url, bootstrapPassword}` → returns an API key, then calls
`rancher.Client.AddServer(..., token)` to register it. This is the **Milestone 1
auto-connect**: deployer finishes → auto-connect the TUI to the new Rancher. It is
distinct from SF-2's "connect to an existing Rancher" (where you paste a token or
sign in interactively). Tracked separately from SF-2.

## 6. Decision tree (which path to use)

- **We just created this Rancher** (we hold the bootstrap password) → **§5 headless
  bootstrap** → API key → `--token-stdin`. No UI.
- **Existing Rancher, you have/ can make an API key** → paste the token
  (`--token-stdin`). No UI after the key exists.
- **Existing Rancher, local/LDAP/AD account** → interactive provider login
  (`--auth-provider local|<ldap>`) via a **terminal handover** from the TUI.
- **Existing Rancher, OIDC** → `--auth-provider <oidc> --auth-flow devicecode`
  (browser once), then rely on the stored credential.
- **Existing Rancher, SAML / GitHub / server-secret OAuth** → create an API key in
  the UI once, then `--token-stdin`. (The CLI cannot drive these directly.)

## 7. Further reading

- `norman-api.md` — `/v3-public` login, `/v3/tokens`, bearer usage.
- `rancher-cli.md` §3 — the CLI's auth flags and the beta.2 vs main difference.
- clone `skills/rancher/references/auth.md` — login methods, credential stores,
  the token taxonomy, and every login error code.
- Rancher docs: Authentication (auth providers), API Keys, "about the bootstrap
  password".

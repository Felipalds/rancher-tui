# OS keychains, the Secret Service & libsecret — study notes

> Study material. Why rancher-tui delegates Rancher-token storage to the OS
> keychain (through rancher-cli), what that actually is on each platform, and the
> one gotcha that will bite us on headless/SSH test boxes. Companion to
> `rancher-cli.md`.

## 1. The problem a keychain solves

A bearer token (a Rancher API key) is a password-equivalent: whoever has it can
act as you against the server. The lazy option is to write it to a file. Even at
mode `0600` that means:

- it sits in plaintext on disk (backups, snapshots, `cat` by any process running
  as you, a stray `scp`),
- every tool that can read your home dir can read it,
- it is trivial to leak into logs, dotfile repos, or a shared container volume.

An **OS keychain** (a.k.a. secret store / credential store) is an OS-provided
service that keeps secrets **encrypted at rest**, unlocked by your login session,
and hands them out only to your processes through an API — so the secret never
lives as plaintext in an app's own files. That is why we store the Rancher token
there, not in rancher-tui's YAMLs.

## 2. The three platforms

| OS | Service | Client/tooling | Where secrets live |
|---|---|---|---|
| **Linux** | **Secret Service API** (a D-Bus spec) | **libsecret** (C lib), `secret-tool` (CLI) | a provider daemon: **GNOME Keyring** or **KWallet** |
| **macOS** | **Keychain Services** | `security` CLI, Keychain Access.app | the login keychain (`~/Library/Keychains`) |
| **Windows** | **Credential Manager** (DPAPI) | `cmdkey`, Credential Manager UI | the user credential vault |

### Linux is the interesting one

On Linux there is no single built-in keychain. Instead there is a **standard: the
Secret Service API**, which apps talk to over **D-Bus** (the desktop message bus).
Two pieces:

- **Provider (the daemon that stores secrets):** usually **GNOME Keyring**
  (`gnome-keyring-daemon`) on GNOME, or **KWallet** (`kwalletd`, via its Secret
  Service bridge) on KDE. It owns an encrypted store (GNOME Keyring's default
  collection is called *"login"* and is unlocked by your login password via PAM).
- **libsecret:** the client library apps link against to *talk* to whatever
  provider is running. "libsecret" is often used loosely to mean "the Linux
  keychain", but strictly it's the client side; the provider is the daemon.

`secret-tool` (ships with libsecret) is the handy CLI to inspect/store:

```bash
secret-tool store --label='test' service myapp account me   # prompts for the secret
secret-tool search service myapp                            # look it up
secret-tool lookup service myapp account me                 # print it
```

## 3. The D-Bus session bus — the gotcha for headless/test boxes

The Secret Service is reached over the **D-Bus session bus**. An app finds it via:

- the env var `DBUS_SESSION_BUS_ADDRESS`, or
- `/run/user/<uid>/bus` existing (the systemd user session), or
- `/run/user/<uid>/dbus-session` naming an address.

**No session bus → no Secret Service → no keychain.** This is exactly the case on:

- a headless server you reached over **plain SSH** (no desktop session, often no
  user D-Bus bus running),
- a minimal container,
- a cron/systemd-system context.

Since you **run several Rancher test servers**, you'll often be on exactly these
boxes. When there's no bus, the keychain simply isn't available and we must fall
back to a file store. Quick checks:

```bash
echo "$DBUS_SESSION_BUS_ADDRESS"     # empty on a bare SSH box
ls -l /run/user/$(id -u)/bus         # present under a real user session
systemctl --user status              # is there a user session/bus at all?
loginctl enable-linger $USER         # make a user bus persist without a login (one fix)
```

## 4. How go-keyring (and therefore rancher-cli) uses all this

rancher-cli stores credentials with **`github.com/zalando/go-keyring`**:

- **Linux:** Secret Service over D-Bus (GNOME Keyring / KWallet). Before its first
  call it checks whether a session bus is reachable; if not, the error says *why*
  (no bus) rather than a vague failure.
- **macOS:** Keychain Services. **Windows:** Credential Manager.

rancher-cli wraps this with its own store abstraction:

- `rancher auth login <name> --credential-store keychain|file|auto|exec:<name>`
  chooses the backend. `auto` = keychain if usable, else file.
- **`file`** backend: a `0600` file in the config dir — the fallback for headless
  boxes with no bus.
- **`exec:<name>`** = a pluggable **credential helper** (see
  `CREDENTIAL_HELPERS.md` in the clone; the repo ships `rancher-credential-vault`).
- Keychain entries are **namespaced by the config directory's id** (so our
  isolated `RANCHER_CLI_CONFIG_DIR` keeps its own set, separate from the user's
  terminal rancher-cli).
- Exit code **`14` = `CREDENTIAL_STORE_UNAVAILABLE`** — the signal that the
  keychain couldn't be reached (e.g. no D-Bus bus). rancher-tui must catch this
  and guide the user to the `file` store or to fixing the session bus.

## 5. What this means for rancher-tui (practical)

- **We never store the Rancher token ourselves.** We pipe it to
  `rancher auth login ... --token-stdin`; rancher-cli puts it in the keychain (or
  file store). Our YAMLs hold no token. (See `rancher-cli.md` §3, and the SF-2
  design in `feats/7-rancher-cli-integration.md`.)
- **Default to `keychain`, fall back to `file` gracefully.** On a headless test
  box, expect exit `14` and offer: use the `file` store, or run
  `loginctl enable-linger` / export `DBUS_SESSION_BUS_ADDRESS`.
- **Don't log tokens** anywhere (zap must redact) — a keychain is pointless if the
  secret lands in a log line.
- **Isolated config dir** means our keychain items are tagged to rancher-tui, so
  removing a profile (`auth delete-profile`) cleans up our items without touching
  the user's own.

## 6. Debugging recipes

```bash
# Is a keychain even reachable here?
echo "$DBUS_SESSION_BUS_ADDRESS"; ls /run/user/$(id -u)/bus 2>&1
# What did rancher-cli store (Linux, libsecret)?
secret-tool search --all service rancher-cli 2>&1 | head
# macOS
security find-generic-password -s rancher-cli 2>&1 | head
# Force the file store for a scripted/headless run
RANCHER_CLI_CREDENTIAL_STORE=file RANCHER_CLI_CONFIG_DIR=/tmp/rt rancher auth status
```

## 7. Further reading

- Secret Service API spec: <https://specifications.freedesktop.org/secret-service/>
- libsecret: <https://wiki.gnome.org/Projects/Libsecret>
- go-keyring: <https://github.com/zalando/go-keyring>
- rancher-cli credential helpers: `~/SUSE/repos/rancher-cli/CREDENTIAL_HELPERS.md`

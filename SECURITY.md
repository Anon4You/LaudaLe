# Security

LaudaLe is an SMS, call and WhatsApp bomber: it points hundreds of third-party
verification services at one number at once. That makes two things worth stating
plainly — what it touches on your device, and what you are allowed to point it
at.

## Scope of use

LaudaLe is for flooding numbers you own or have written permission to exercise.
Using it against anyone else is abuse, is illegal in most jurisdictions, and
will get that number blocked. The disclaimer shown on launch and the guard in
the request path both exist for that reason — neither is a substitute for your
own judgement.

## Abuse, or an endpoint of yours listed here

Please create an issue on this repository (or a private advisory) for any
question or concern — that is the preferred contact for third-party abuse
inquiries, and it reaches the maintainer directly. Removal requests for an
endpoint are honoured in the next commit; see [NOTICE.md](NOTICE.md).

There is no kill switch for the endpoint bank: whatever a third-party service
happens to accept is what LaudaLe can reach. The APIS screen reports what
answered `2xx`, not what was attempted, so the honest signal is always visible.

## What the binary does on your device

| action | when | notes |
|---|---|---|
| writes the theme name | only when you set a theme | `$HOME/.config/laudale/theme` |
| writes a JSONL log | only with `--log <file>` | every result, no redaction |
| asks `https://ipinfo.io/country` | once per launch, or per headless run | returns a two-letter country code; there is no other outbound call outside the endpoint bank |
| reads a proxy list | only with `--proxies <file>` | `ip:port` per line |

What it does **not** do: no telemetry, no update check, no analytics, no
account, no credential storage, no background process, no files outside the two
paths above. Targets are parsed in memory and written only where you ask for a
log. Proxy credentials, if any, stay in the file you point at.

Request bodies and URLs are whatever the endpoint bank contains — they go to
third-party servers and are subject to those operators' logging, not to
anything LaudaLe controls. Treat every number you fire as visible to strangers.

## Installing safely

Prebuilt binaries are published by GitHub Actions from this repository. The
install script downloads the asset for your platform and refuses to install it
unless its SHA-256 matches the release's `SHA256SUMS`:

```sh
curl -fsSL https://raw.githubusercontent.com/Anon4You/LaudaLe/main/install.sh | sh
```

To verify by hand instead:

```sh
VERSION=v1.0
curl -fLO https://github.com/Anon4You/LaudaLe/releases/download/$VERSION/laudale-${VERSION#v}-linux-amd64.tar.gz
curl -fsLO https://github.com/Anon4You/LaudaLe/releases/download/$VERSION/SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing
```

Binaries are not code-signed, and macOS builds are unsigned and unnotarised —
build from source (`go build .`) if either matters to you.

`pkg install laudale` from the TermuxVoid repository installs the same release
binary through APT; trust there follows from the repository's signing key.

## Reporting

Open a private security advisory on this repository
(`Security → Advisories → Report a vulnerability`) rather than a public issue.
Include the version (`laudale --version`), the platform, and the smallest input
that reproduces the problem. Expect an answer within a week.

Only the latest release is supported with fixes.

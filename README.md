**English** · [简体中文](README.zh-CN.md)

<div align="center">

# Captain

**A proxy panel that actually runs the fleet: users, plans, payments, subscriptions — and the nodes themselves.**

[![Release](https://img.shields.io/github/v/release/zeptop-dev/captain?style=flat-square&color=brightgreen)](https://github.com/zeptop-dev/captain/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/zeptop-dev/captain/ci.yml?branch=master&style=flat-square)](https://github.com/zeptop-dev/captain/actions)
[![Go](https://img.shields.io/github/go-mod/go-version/zeptop-dev/captain?style=flat-square)](go.mod)
[![Downloads](https://img.shields.io/github/downloads/zeptop-dev/captain/total?style=flat-square)](https://github.com/zeptop-dev/captain/releases)
[![Docker](https://img.shields.io/docker/pulls/zeptop/captain?style=flat-square)](https://hub.docker.com/r/zeptop/captain)
[![License](https://img.shields.io/badge/license-MIT-blue?style=flat-square)](LICENSE)

[Install](#quick-start) · [Documentation](#documentation) · [Compatibility](docs/COMPATIBILITY.md) · [Changelog](CHANGELOG.md)

</div>

---

Captain v1.57.0 / bosun v0.91.2 add a separate OS-package choice for native setup and bounded recovery of missing network helpers. Doctor distinguishes missing tools and partial enforcement; LXC host capabilities remain a prerequisite. [Compatibility](docs/COMPATIBILITY.md#native-network-dependencies-captain-v1570--bosun-v0912).

Captain v1.57.1 / bosun v0.91.3 add standard sing-box security packages: compatible 1.14.1-r3 is the tested default, while 1.14.4-r1 requires explicit activation after preflight. Existing routing data and selected core versions are preserved. [Core compatibility](docs/COMPATIBILITY.md#standard-sing-box-security-packages-captain-v1571--bosun-v0913).

Captain v1.22 / bosun v0.70 add one-click managed NextTrace installation, runtime tool/ICMP checks and upgrade dialogs showing actual stages.

Monitoring groups and subscription-node categories support Chinese/English display names; either name is sufficient, and interface language determines the preferred label. Node management provides shared status-page groups and ordering: drag or use arrow buttons, move nodes in batches, and save with concurrent-edit protection. No bosun update is required. Country and map lookup share independent location-IP settings: specify an IP, select valid observations automatically, or explicitly reuse a public entry. Manual country, coordinates and hidden modes remain independent. [Groups and order](docs/NODES.md#groups-and-display-order) · [Country and location](docs/MONITORING.md#automatic-country--region).

Captain v1.21 / bosun v0.69 add private three-carrier return-route diagnostics and independently observed public IPv4/IPv6, with optional address following that preserves fixed public entries. [Node monitoring and addresses](docs/NODES.md).

For servers with restricted HTTPS access, Captain v1.58.0 with bosun v0.92.0 adds an explicit per-family option to follow the high-port Cloudflare fallback. It requires an updated agent's conflict and continuity evidence, repeated confirmation, and the existing automatic-follow switch; the default remains observation only. [Fallback following](docs/NODES.md#optional-single-source-fallback-following).

Captain v1.20 / bosun v0.68 add managed reverse WireGuard: B initiates the tunnel, A authenticates and bills users, and explicit private-network grants use B-side SNAT. User speed limits are shared across ordinary egress and WG links on A. [WireGuard](docs/NODES.md#managed-reverse-wireguard-captain-120--bosun-068).

**Captain v1.28 / bosun v0.75 WG improvements:** new connections default to IPv4 preference for
dual-stack domains and explicit automatic UFW forwarding on B. Existing links
keep their routing and manual rules until edited. Fresh node capabilities gate
both options; unsupported firewalls/routing and disabled global auto-open report
failure. Rule synchronization and tunnel handshakes do not prove client access.
[Forwarding support and address-family limits](docs/NODES.md#automatic-forwarding-on-b).

Captain v1.28 / bosun v0.75 also add WG dependency checks and explicit package installation, faster initial IP/DNS synchronization, and supported core-only private grants that preserve WARP/proxy split routing.

Captain is one Go binary with the admin console and the user portal embedded.
It sells access (plans, orders, eight payment gateways, invites, coupons,
tickets), renders subscriptions for every client people actually use, and
drives the nodes: you paste one command on a fresh server and the node
appears in the console, configured, with certificates.

The node side is [**bosun**](https://github.com/zeptop-dev/bosun), a root
agent that runs sing-box, Xray, mita (mieru), Hysteria, snell-server and
realm as child processes from the desired state Captain pushes. The two
speak a documented, add-only protocol, so a node never has to be upgraded
in lockstep with the panel.

> [!IMPORTANT]
> This is infrastructure for running your own service for yourself, your
> friends or your customers. You are responsible for what runs through it
> and for the law where your servers and your users are. Check both before
> you deploy.

Monitor-only nodes can be installed without proxy cores and later switched to full nodes. Monitoring, alerts and agent updates remain available; proxy configuration is blocked on both panel and agent. See [node modes](docs/NODES.md#monitor-only-nodes-captain-118--bosun-066).

- **Agent connection entries (Captain v1.67 / bosun v0.98.1):** detect target paths from nodes before final confirmation (Captain1.69/bosun0.100), retain multiple HTTPS origins on shared or separate ports, choose node-specific connections and explicitly migrate batches with same-panel verification, runtime confirmation and retirement protection. Migration records open on demand in entry settings or migration operations. [Configuration and limits](docs/AGENT_CONNECTIONS.md).

## Features

- Full native Agent installation separates OS dependency installation from Captain/GitHub program downloads, with explicit package-source opt-in and compatibility checks for older installers. [Installation dependencies](docs/AGENT_DELIVERY.md#scope-limits).
- Serve an optional Agent-only HTTPS port directly from Captain, reusing existing certificates with hot reload and the authenticated package cache. Keep 1Panel website HTTPS separate; the console prepares node install commands and offers explicit origin diagnostics. Host setup can configure an active UFW/firewalld firewall and inspect Docker publication; local, host, panel-originated and remote-node checks remain distinct. [Agent entry](docs/AGENT_DELIVERY.md#captain-managed-agent-https-entry) · [Docker and 1Panel](docs/AGENT_HTTPS_DOCKER.md).

- Install monitor-only OpenWrt observation points with bosun v0.89.0, and bind ICMP/TCP tasks to an actual Linux device with independent path history. Optional Captain HTTPS origins and authenticated native package delivery cover installers, upgrades and managed prebuilt cores while preserving existing endpoints. [Monitoring](docs/MONITORING.md) · [Agent delivery](docs/AGENT_DELIVERY.md).
- Original Komari themes can be installed as ZIP packages on an isolated probe hostname, with per-version configuration and private read-only access. Komari 1.6.1 public APIs share Captain's richer native probe model; legacy APIs remain compatible. [Theme setup and limits](docs/PROBE_THEMES.md).
- Optional per-server traffic protection combines automatic cycle policies with independent manual pause/rate controls. Requires bosun v0.83.0 for enforcement; management access and customer billing stay separate. [Server controls](docs/COMPATIBILITY.md#server-traffic-controls-captain-v1480--bosun-v0830).
- Inspect IPv4/IPv6 DNS health independently, review manual record synchronization, and optionally publish Mihomo dual-stack connection selection from the subscription designer. Existing DNS ownership, listener and template settings are preserved. [Dual-stack workflow](docs/DUAL_STACK_DNS.md).

- Curated client downloads separate official release checks, optional installer caching and explicit publication. Per-platform recommendations and homepage/user-center visibility coexist with custom links; Apple clients use official pages or store links. [Client downloads](docs/CLIENT_DOWNLOADS.md).
- Shared web branding provides light/dark logos, favicon and browser title for the public site, portal, authentication and administration. Server probes can follow the main brand or keep independent assets, preserving those assets when switching. Uploaded images are stored with database backups; web naming does not rewrite mail or notification settings. [Brand settings](docs/ADMIN.md#theme-and-page-injection).
- The customer portal matches the homepage's light/dark visual style with compact appearance and six-language controls, browser-local theme memory and mobile bottom navigation. Individual plan quotas and expiry sit beside quick connection actions, with dedicated Connect, billing, help and account sections. Login, registration and password reset share the web brand. Downloads, supported imports, QR codes and searchable nodes share one setup flow; payment returns use actual order status. [Customer portal](docs/BILLING.md#the-portal).
- The optional public homepage and service-status page share responsive navigation, a light default with an icon to switch light/dark appearance, a six-language selector initially following browser preferences, and locally rendered geographic visuals. Administrators can disable the homepage to open login or the signed-in customer's portal directly, retaining its content and independent public pages. The current browser remembers appearance and language independently of portal/admin and server-probe preferences, without account synchronization. Existing custom brand content, plans, registration policy and download links remain authoritative. [Appearance](docs/ADMIN.md#theme-and-page-injection).
- Captain v1.56 adds a global default probe plan and per-server inherit, custom or disabled modes under server **Settings → Monitoring and probes**. TCP/ICMP, IP family and targets can differ per server; ordinary resource collection and custom tasks retain their controls. bosun v0.90 adds automatic high-port public-IP fallback as advisory evidence, without changing entries or DNS. [Probe plans](docs/MONITORING.md#default-and-per-server-probe-plans).
- Built-in carrier monitoring supports TCP or ICMP with IPv4, IPv6 or independent dual-stack histories. TCP offers 31 Zstatic provincial presets; ICMP keeps NextTrace Beijing. Each mode retains custom targets, unavailable checks remain distinct from timeouts, and Glass preserves separate v4/v6 bars. Managed bosun v0.82.0 or newer receives explicit targets, with no agent upgrade needed for province selection. [Carrier monitoring](docs/MONITORING.md).
- Customer service status groups subscription nodes by category in the portal and an opt-in public page. Explicit publication and maintenance settings are separate from server monitoring; fresh runtime evidence never promises end-to-end connectivity. Confirmed application status requires bosun v0.81.0 or newer. [Service status](docs/MONITORING.md#customer-service-status).
- Glass financial summaries use one configurable currency with daily server-side exchange-rate caching, while server details retain original prices. Missing quotes and old cached rates stay explicit; server metadata is never sent to the rate provider. [Cost estimates](docs/MONITORING.md#probe-and-status-page).
- Administrator subscription presets combine Basic, synchronized official ACL4SSR configurations and saved custom designs. Regional selectors offer automatic latency selection and individual nodes, prioritize registered entry regions, and omit unused empty regions. Regional groups, Claude routing and WebRTC/QUIC restrictions use native adapters for all seven designer formats; DNS and individual rule/group features report client-specific limits. Cached upstream notes identify the source revision before loading. Claude updates use pinned community snapshots, a difference review and per-format publication versions; syncing either library never changes drafts or published templates. [Preset workflow and limits](docs/SUBSCRIPTIONS.md#templates-and-the-designer).
- Administrator operation history combines retained line/path releases, node tasks, topology changesets and new upgrade requests with original outcomes and source permissions. [Operation history](docs/OPERATION_HISTORY.md).
- Administrators can inspect bounded evidence of the native files actually activated by supporting bosun cores, with process-scoped private digests and explicit runtime-update limits. Historical observations remain distinct from current configuration confirmation. [Activated configuration evidence](docs/RENDERED_CONFIG.md).
- Administrator-requested live CPU, memory and NIC diagnostics use one-second samples and short leases without enabling regular monitoring. Private traffic history shows bounded collection provenance and current persisted backlog; billing and permanent receipts retain their existing semantics. Requires bosun v0.86.0 for live diagnostics and detailed source metadata. [Live diagnostics](docs/NODE_DIAGNOSTICS.md), [traffic history](docs/TRAFFIC_HISTORY.md).
- Server details open a monitoring overview, with separate Information, Diagnostics and Settings tabs. Manual specifications, supplier bills, traffic accounting options and per-server probe visibility are managed together in Information; diagnostics and maintenance open only when selected. [Server workspace](docs/NODES.md#server-detail-workspace).
- Server lists and details separate network-interface traffic for the saved reset cycle from today's user proxy traffic (UTC). Managed reverse WireGuard / VLESS Reverse traffic is measured on front server A and displayed against exit B, with collection details and incomplete-history indicators; customer billing still happens once. bosun v0.76.1 avoids counting managed WireGuard and shaping interfaces twice in automatic host totals. [Traffic definitions](docs/MONITORING.md#probe-and-status-page).
- Register an independent WireGuard identity for each device in the portal or user details, then copy its WG-only subscription or download a single-node configuration. Devices share their parent's usage and limits; revoking one does not revoke the others. Use bosun v0.77.1 or later and explicit activation of the supported Xray `26.7.28-r3` package; the default core version is not changed automatically. [Device subscriptions and limits](docs/SUBSCRIPTIONS.md#independent-wireguard-devices).
- Status cards show CPU specifications and selectable filesystem capacity, with advertised bandwidth below remaining days on Glass cards and inside network information in details. Enter monthly traffic limits directly in MB, GB or TB; use automatic storage recommendations or choose, name and order public volumes without exposing mount paths. Captain v1.34 adds an independent capacity history chart for each selected volume. Full CPU topology and mergerfs collection require bosun ≥ v0.76.0; older nodes remain compatible. [Status-page monitoring](docs/MONITORING.md).
- Reuse each server's registered internal IP for explicitly selected forwarding hops and landing inbounds. Preview actual targets, check TCP from the preceding server, and refresh referenced paths when addresses change. Existing paths and published subscription endpoints retain their defaults. [Internal forwarding addresses](docs/NODES.md#reusing-a-servers-internal-address).
- Manage subscription nodes and reusable server lines together: create a direct node, publish a relay/nft/realm path, or connect two subscription nodes as a supported client chain. Server details show the associated configuration and reported state. Lines support TCP failover and weighted candidate selection, with explicit transport and firewall limits. [Lines](docs/NODES.md#managed-server-lines) · [Client chains](docs/SUBSCRIPTIONS.md#managed-server-lines-and-client-chains).
- Inspect atomic managed-line change history, including automatic recompiles and deletions, with before/after rules and recent per-server application confirmation. Metadata-only edits preserve pending targets; confirmation remains separate from connectivity. Configuration confirmation requires bosun v0.84.0. [Change history](docs/NODES.md#line-change-history).
- Publish ordinary TCP relay lines and complete TCP/UDP/both candidate routes with per-hop relay, realm or nft backends in confirmed stages with structural snapshots, pause/retry and explicit compensation. Reuse fixed path versions without changing their original consumers, including separate listeners on a shared server. [Release and path workflows](docs/LINE_RELEASES.md).
- Prepare inbound, ordinary-line and subscription-node changes together, review the final topology, then commit them atomically with stale-draft protection and the original object permissions. [Topology changesets and supported fields](docs/TOPOLOGY_CHANGESETS.md).
- Optionally observe supported TLS/HTTP/SOCKS5 handshakes through complete TCP relay candidates. Automatic failover is disabled by default and, when enabled, admits only confirmed healthy candidates; no healthy candidate means new connections are refused. Requires bosun v0.85.0 and fresh capability evidence. [Path health and limits](docs/PATH_HEALTH.md).
- Organize subscription nodes into display categories, assign them individually or in batches, and filter them in administration and the customer portal. Categories remain separate from billing, tags and subscription order; plans can snapshot current members or explicitly follow category membership for authorization. [Categories](docs/SUBSCRIPTIONS.md#entries-what-each-user-sees).
- NAT/IPLC entry domains share the registered-domain editor and automatic DNS setup. NAT addresses can explicitly follow server IPv4/IPv6, and ordinary subscription endpoints can follow ingress address and port changes while existing fixed entries stay unchanged. [Entry domains and address inheritance](docs/INGRESS_ADDRESS_SOURCE.md).
- Server hostnames can be composed from a prefix and a registered domain, with random name suggestions and explicit DNS-check results. Shared or external names remain directly editable. [Server domains](docs/NODES.md).
- Node domain conflict checks and explicit shared/external DNS management prevent accidental record overwrites. DNS health checks, sustained alerts and durable automatic-write history help diagnose failures and recover recorded previous values. [DNS operations](docs/MONITORING.md).
- Download reviewed core packages and activate a version from node details (bosun ≥ 0.64). Official and Extended sing-box can coexist; SSH TCP proxy subscriptions use persistent host-key pins. [Core management and limitations](docs/NODES.md#managing-node-core-packages).
- Captain v1.27 / bosun v0.74 separate private-policy capabilities from nft runtime status, show prerequisite checks, and automatically select supported enforcement with explicit acknowledgement for core-only access. [Automatic protection](docs/NODES.md#automatic-protection-mode).
- Administrators can grant private destinations per inbound, with explicit CIDR/protocol/port scopes and default isolation elsewhere. Managed Reverse policies are enforced separately at the exit; requires bosun ≥ 0.63 and a supported Linux nft sing-box/Xray configuration. [Usage and boundaries](docs/NODES.md#per-inbound-private-access-captain-114--bosun-063).
- Node routing includes administrator-only, port/protocol-scoped private upstream exceptions (bosun ≥ 0.62). Forwarding distinguishes TCP probe health from untested UDP, and nft supports same-family IPv6 targets.
- Eight business workspaces with a flat sidebar and direct page navigation, filtered by staff permissions; a dashboard that puts node issues and daily tasks first and links to filtered lists. Eight direct settings tabs with cross-category search, independent saves, protected drafts and responsive forms, and direct user-to-subscription and node-to-entry workflows. [Console navigation](docs/ADMIN.md#finding-a-task).
- Fleet administration: scoped automation tokens, staff Passkeys, subscription-aware user filters and previewed bulk operations, private metadata, named subscription profiles/templates, typed configuration presets, and a supplier/asset renewal ledger linked to server details. Select or create suppliers inline, optionally link a primary bill, and record payments separately from expiry changes while retaining online date extension. [Workflows and boundaries](docs/ADMIN_WORKFLOWS.md).
- Reliable traffic delivery pairs atomic receipts/accounting with bosun's durable frozen batches; node exit diagnostics add structured IPv4/IPv6, ASN/region and optional service observations (bosun >= 0.57.0).

Node deletion can retain bosun in standalone mode, uninstall it with optional
data retention, or only remove the panel record. Remote actions need bosun
≥ v0.55.0; see [node removal](docs/NODES.md#removing-a-node).

**Protocols and cores** ([docs](docs/NODES.md#inbounds)) — VLESS (+ REALITY, with a decoy site and a target
scanner), VMess, Trojan, Shadowsocks (incl. 2022 ciphers and ShadowTLS v3),
Hysteria2, TUIC, AnyTLS, mieru, Snell, SOCKS, HTTP, SSH TCP proxy, NaiveProxy and
WireGuard. Each inbound
picks its core; bosun installs and supervises the reviewed binaries as
separate processes, including the optional sing-box Extended distribution.
Inbound core choices follow protocol and feature compatibility, with automatic previews, node availability and a separate running-core indicator.

**Subscriptions that fit the client** ([docs](docs/SUBSCRIPTIONS.md)) — mihomo/Clash, Stash, sing-box,
Egern, Surge, Surfboard, Loon, Quantumult X, base64 share links (v2rayN,
Shadowrocket) and WireGuard `.conf`, each following that client's own
reference so a server it cannot express is simply left out. Per-format
templates, a visual proxy-group and rule designer with the ACL4SSR
catalogue, remark variables (`{{DAYS_LEFT}}`, `{{TRAFFIC_LEFT}}`, …), info
lines, short links and revocable temporary links.

**Billing** ([docs](docs/BILLING.md)) — plans with periods, quotas, device and speed limits; several
plans per user (stacked, queued, replace); orders paid by balance, EPay
易支付 (v1 MD5 and v2 RSA), Stripe, Alipay F2F, Coinbase Commerce,
CoinPayments, BTCPay Server or MGate. Every callback is signature-verified
before a field is read, settlement is idempotent, and a callback whose
amount differs from the order is refused. Coupons, gift codes, invite
commissions with withdrawals, surplus credit on upgrades.

**The fleet** ([docs](docs/NODES.md)) — one-line node install and pairing; inbounds with quick-setup
recipes; entries that decide what each group of users sees; port forwards
(built-in relay, nftables DNAT or realm) for relay chains with PROXY
protocol across hops and backup or weighted extra targets; NAT / IPLC ingresses with shared inbound/forward port restrictions and range or individual mappings; egress that follows ingress;
multi-transit VLESS Reverse connections with authentication, accounting and target scans at each transit;
REALITY TLS record size screening with bosun v0.61.0 (older nodes show not checked);
per-node speed limits; node jobs (upgrade, rollback, REALITY scan,
speedtest) driven from the console.

**Hardening that is checked, not claimed** ([docs](docs/ADMIN.md#access-control-and-the-client-address)) — cores run under an
unprivileged account with only the capabilities they need; the node's own
address space (loopback, link-local, cloud metadata, RFC 1918) is refused
both in the cores' routing and by an nftables egress guard; the cores'
unauthenticated control APIs are reachable only by root. Origin checks on
cookie writes, argon2id passwords, TOTP for staff, API tokens with a
read-only scope and an expiry, an admin allow-list that also covers the MCP
endpoint, and a per-node doctor that reports what is actually wrong.

**Operations** ([docs](docs/MONITORING.md)) — probe page with per-node history and alerts, Prometheus
metrics, connection log and panel-wide audit rules with auto-ban, dynamic
speed limits computed across nodes, HWID device identification, response
rules on `/sub`, daily `VACUUM INTO` backups uploaded to WebDAV/S3 encrypted
with age and carrying the config file, a panel self-check on the dashboard, self-update for the panel and every node, Telegram bot and event webhooks,
and an MCP server so an agent can answer "which node is down" for you.

Resource monitoring adds per-NIC selection, filesystem/inode and disk I/O detail, logical CPUs and managed-process usage in node details, with a separate public-page switch (bosun ≥ 0.56). Network quality adds failure reasons, P50/P95, jitter and DNS/connect/TLS/response timing, with history counted by actual attempts. The monitoring workspace adds grouping, filtering, four-node comparison and per-device average/peak history; the six-language public page has configurable sections and compact layout. Persistent incidents, acknowledgement/recovery, maintenance/silence windows and contact availability with coverage complete the alert workspace. Node details also provide on-demand DNS, service, download and MTR/traceroute diagnostics with bounded execution and recent results. Optional NVIDIA/AMD GPU readings have private, deduplicated history; the public page offers Aurora/Paper/Terminal/Glassmorphism presets and light/dark/system modes. Glassmorphism embeds the original Komari public UI, including cards/list, latency and loss bars, detail charts and an optional local globe. External Komari/DStatus exporters are retired; the built-in monitoring and theme remain available. See [monitoring](docs/MONITORING.md#resource-detail-captain-17--bosun-056).


**Six languages** in both interfaces — 简体中文, 繁體中文, English, 日本語,
Русский, 한국어 — and the mail users receive has its own language picker in
Settings → Mail.

## Screenshots

<details open>
<summary>Console and portal</summary>

| | |
|---|---|
| **Overview** — fleet, traffic, revenue | **Nodes** — one machine, one bosun |
| ![Overview](docs/img/overview.png) | ![Nodes](docs/img/nodes.png) |
| **A node** — host metrics, cores, inbounds | **Entries** — what users see, with tags and regions |
| ![Node](docs/img/node.png) | ![Entries](docs/img/entries.png) |
| **A user** — plans, devices, throttle, subscription | **Portal** — what the customer gets |
| ![User](docs/img/user.png) | ![Portal](docs/img/portal.png) |

</details>

## Quick start

```sh
curl -fsSL https://raw.githubusercontent.com/zeptop-dev/captain/master/install.sh | sh
```

Console accounts and customers are stored separately in the same database,
with independent IDs; the first customer on a new installation is user 1.
An administrator manages the console; create a separate customer account to
purchase a plan or use a subscription. See [account migration details](docs/ADMIN.md#staff-roles).
Administrators can change customer and staff IDs from their detail/edit views,
keeping subscriptions, credentials and account history intact.
Settings → Reset site clears business data and console settings, retaining the
current administrator's login and deployment files. See [reset scope and node
cleanup](docs/ADMIN.md#reset-site) before using it.

Control public signup in Users → More → Registration and trials → Registration limits.
The registration master switch takes effect immediately and also blocks OIDC
automatic account creation when off; existing users can still sign in.

The installer asks for the panel domain and an admin account, picks Docker
when Docker is present and a systemd service otherwise, obtains a
certificate, and prints the console URL with the credentials. Piped through
`sh` it never writes itself to disk.

Non-interactive, every answer as a flag:

```sh
curl -fsSL https://raw.githubusercontent.com/zeptop-dev/captain/master/install.sh | sh -s -- \
  --mode docker --domain panel.example.com --email you@example.com \
  --admin-email you@example.com --admin-password 'a-long-secret'
```

Then sign in at `https://panel.example.com/admin/`, add a node, and paste
the command the node page gives you on a fresh server:

```sh
curl -fsSL https://panel.example.com/api/agent/install.sh?pair=CODE | sh
```

That installs bosun, pairs it with the panel and applies the configuration.
Users get the portal at `/portal/` and their subscription URL there.

Docker deployments support optional web upgrades through a separate host updater.
Use installer `upgrade` to preserve existing settings and `--web-upgrade` on a new
Docker install to enable the button. See [upgrade and removal](docs/LIFECYCLE.md).

Removing everything the installer set up:

```sh
curl -fsSL https://raw.githubusercontent.com/zeptop-dev/captain/master/install.sh | sh -s -- uninstall --yes
```

Docker Compose, a bare-metal layout, HTTPS choices and Cloudflare Tunnel
are in [docs/DEPLOY.md](docs/DEPLOY.md).

## Supported platforms

|  | Panel (Captain) | Node (bosun) |
|---|---|---|
| Linux amd64 / arm64 | ✅ systemd, OpenRC or Docker | ✅ systemd, OpenRC (Alpine) or Docker |
| Other Unix | builds, unsupported | needs Linux: nftables, tc and capabilities |
| Behind a reverse proxy | ✅ Caddy, nginx, 1Panel, cloudflared | — |

The panel needs no public ports of its own if you publish it through
Cloudflare Tunnel ([docs/CLOUDFLARE_TUNNEL.md](docs/CLOUDFLARE_TUNNEL.md)).

## Database

SQLite, and only SQLite — no Postgres, no MySQL, no Redis. That is a
measured decision, not a shortcut: a repeatable benchmark in the repo
(`internal/store/scale_test.go`) puts a node report that charges 1 000
users at 85 ms, which is a 7 % duty cycle on the single connection at
50 000 users across 50 nodes. Every table that grows with traffic has a cap.
The numbers, the ceilings and what would change the answer are in
[docs/COMPATIBILITY.md](docs/COMPATIBILITY.md#database-sqlite-only-and-what-that-is-good-for).

Backups are a daily `VACUUM INTO` snapshot you can copy, gzip and restore;
restore, upgrade and rollback procedures are in
[docs/OPERATIONS.md](docs/OPERATIONS.md).

## Configuration

`/etc/captain/config.yaml` (full example: [config.example.yaml](config.example.yaml)).
Unknown keys are refused at start, so a typo never becomes a silent default.

| Key | What it does | Default |
|---|---|---|
| `base_url` | the panel's public origin; used for links, origin checks and ACME | — |
| `listen` | address to serve on | `:8080` |
| `tls.auto`, `tls.email` | obtain the panel's own certificate | off |
| `database.dsn` | SQLite file | `/var/lib/captain/captain.db` |
| `agent.pull_seconds`, `agent.push_seconds` | how often a node fetches state and reports | 60 / 60 |
| `trusted_proxies` | proxies whose forwarding headers are believed | loopback + private |
| `admin_allow_cidrs` *(setting)* | addresses allowed to reach the console and `/mcp` | open |
| `min_version` | floor for self-update and rollback | unset |
| `payments.*` | gateway credentials | none enabled |

## Documentation

| | |
|---|---|
| [DEPLOY.md](docs/DEPLOY.md) | installer, Docker, bare metal, HTTPS, subscription hosts |
| [BILLING.md](docs/BILLING.md) | plans, payment gateways, coupons, gift codes, invites, registration limits |
| [SUBSCRIPTIONS.md](docs/SUBSCRIPTIONS.md) | formats and templates, entries, remark variables, response rules, HWID, short links |
| [NODES.md](docs/NODES.md) | nodes and inbounds, relays and forwards, line ingresses, egress, certificates |
| [MONITORING.md](docs/MONITORING.md) | probe and status page, alerts, metrics, connection log, audit rules, dynamic limits |
| [ADMIN.md](docs/ADMIN.md) | staff roles, API tokens, access control, webhooks, Telegram, mail, OIDC, backups |
| [OPERATIONS.md](docs/OPERATIONS.md) | backups, restore, upgrade, rollback, what to monitor, client addresses |
| [COMPATIBILITY.md](docs/COMPATIBILITY.md) | what a release promises, the bosun version matrix, the database ceiling |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | packages, domain model, agent protocol, jobs |
| [CLOUDFLARE_TUNNEL.md](docs/CLOUDFLARE_TUNNEL.md) | no public IP, no open ports |
| [MCP.md](docs/MCP.md) | the Model Context Protocol server and its tools |
| [bosun](https://github.com/zeptop-dev/bosun) | the node agent: cores, forwards, certificates, isolation |

## Versioning

Semantic versioning from 1.0.0. The agent protocol only ever gains fields,
so a node older than the panel keeps working; subscription URLs, the admin
API, webhook payloads and config keys are stable within 1.x; migrations run
forward only. The details, and the Captain ↔ bosun matrix, are in
[docs/COMPATIBILITY.md](docs/COMPATIBILITY.md).

Every release requires the CI gates (i18n parity, oxlint, gofmt, vet and
`go test -race`). A tag can reuse a successful, verified `master` push CI
run for its exact commit instead of repeating the full Go suite; missing
or incomplete evidence falls back to the full suite. Manual release dry
runs always run it. Release binaries still pass build and smoke checks.
See [CI validation](scripts/ci/VALIDATION.md). Releases that touch the node
protocol, subscription output or the money paths also pass a live regression
against real nodes and a real client (`scripts/e2e/README.md`).

## Building from source

Go 1.26 and pnpm:

```sh
make build            # builds web/admin, web/portal, web/site and web/probe, then the binary with them embedded
cp config.example.yaml /etc/captain/config.yaml       # set base_url
bin/captain admin create -c /etc/captain/config.yaml -email you@example.com -password '...'
bin/captain serve -c /etc/captain/config.yaml
```

`make test` runs the Go tests; `internal/http/e2e_test.go` drives the whole
API end to end against a temporary database.

## Contributing

Issues and pull requests are welcome. Please run `make test` and
`python3 scripts/i18n-check.py web/admin/src/i18n web/portal/src/i18n`
before opening one. For anything security-sensitive, open a private
advisory instead of a public issue.

## Acknowledgements

Captain would be pointless without the cores it drives:
[sing-box](https://github.com/SagerNet/sing-box),
[Xray-core](https://github.com/XTLS/Xray-core),
[mieru](https://github.com/enfein/mieru),
[Hysteria](https://github.com/apernet/hysteria),
[snell-server](https://manual.nssurge.com/others/snell.html) and
[realm](https://github.com/zhboner/realm); the clients it renders for,
above all [mihomo](https://github.com/MetaCubeX/mihomo); and
[certmagic](https://github.com/caddyserver/certmagic) for certificates.
The rule catalogue comes from [ACL4SSR](https://github.com/ACL4SSR/ACL4SSR).
Prior art that shaped the feature set: [Xboard](https://github.com/cedar2025/Xboard),
[3x-ui](https://github.com/MHSanaei/3x-ui) and
[Remnawave](https://github.com/remnawave/panel).

## License

MIT — see [LICENSE](LICENSE).

<details>
<summary>Star history</summary>

[![Star History Chart](https://api.star-history.com/svg?repos=zeptop-dev/captain&type=Date)](https://star-history.com/#zeptop-dev/captain&Date)

</details>

### Host management

Automatic listener firewall rules show their sources and synchronization state; shared ports stay open until their last reference disappears. Manual and ambiguous legacy rules are retained (bosun v0.72.0+).

Captain node details expose observed host state, individual changes and operation history. Native root Debian/Ubuntu systemd nodes support bounded management jobs with independent local recovery for access/network changes. Other environments are read-only; missing system packages are not installed automatically.

Node probe settings support structured amounts/currencies/payment cycles, calendar expiry dates, and monthly traffic resets linked to the day before expiry, the expiry day or the following day. Optional online automatic renewal advances expiry after a new resource report, preserving the original calendar day through short months. It maintains the probe record without making hosting payments. Legacy price text and manual reset settings are preserved; see [Monitoring](docs/MONITORING.md#node-cost-and-expiry-linked-traffic-reset).

Node probe settings also record advertised Mbps/Gbps capacity, optionally separated into server RX/TX, with opt-in display in both status-page themes. This is metadata only, not shaping or a speed test; see [Advertised bandwidth](docs/MONITORING.md#advertised-server-bandwidth).

Captain can provide customer login to New API through registered confidential OAuth applications. Configure New API Custom OAuth with `profile email`; see [setup and limits](docs/CAPTAIN_LOGIN.md).

### Bounded monitoring-history cleanup

Monitoring history keeps its existing retention periods. Housekeeping removes
up to 500 expired rows per table/resolution in one round, with a two-second
cancellation budget for the round and a rotating starting point. It releases
SQLite's connection between statements. Possible backlog or an interrupted
round is retried on the next minute; a clear round returns to hourly checks.
Billing history, subscription lifetimes and connection-log retention are unchanged.

The administrator self-check reports the latest run time, rows removed, elapsed
time and last successful complete pass. A full batch means that expired data
may remain; it is not an exact backlog count. Budget exhaustion and unvisited
or failed tables remain unknown. These observations belong to the running
process and start unknown after restart. A successful pass can still have
backlog, and no full-table COUNT is needed to display this status.

See [subscription node connection IP version](docs/ENTRY_IP_VERSION.md) for per-node IPv4, IPv6 and dual-stack selection in Captain v1.59.0 (shared bosun v0.93.0; no agent upgrade required).

Captain v1.61.0 adds [optional subscription account information](docs/SUBSCRIPTION_ACCOUNT_INFO.md),
[mail branding, templates and sample previews](docs/MAIL_TEMPLATES.md), and
[city display corrections](docs/LOCATION_CORRECTIONS.md). Plan prices are edited
as yuan amounts with structured billing-period rows; the cents API is unchanged.
These panel-only additions keep bosun v0.93.0 and schema 117.

Captain v1.66.0 adds [monitoring storage/maintenance, confirmed return-route changes,
network anomaly baselines and exact-type silence, infrastructure cost analysis
and expense reversals, and guided line creation](docs/OPERATIONS_INSIGHTS.md).
Migration 121 preserves existing configuration and payments; new alerts are opt-in.
Subscription DNS can explicitly follow the main group, use a dedicated group or
retain a custom policy. The shared library is formal bosun v0.97.0; installed
agents and cores need no change for these panel features. The rollback floor is
v1.66.0 to preserve DNS mode semantics. [Compatibility](docs/COMPATIBILITY.md).

Captain v1.65.0 adds an administrator close button for the completed plan-access migration notice. Dismissal persists across browsers and administrators, retains audit history and does not invalidate permission drafts. No schema or agent upgrade is required. [Conversion notice](docs/PLAN_ACCESS.md#dismissing-the-conversion-notice).

Captain v1.64.0 uses plan names directly for independent permission groups, synchronizes renames atomically and rejects duplicate new/renamed plan names including disabled plans. Migration 120 preserves historical duplicate plans and conflicting shared names without changing permission IDs. No installed-agent upgrade is required. [Names and compatibility](docs/PLAN_ACCESS.md#names-captain-v1640-migration-120).

Captain v1.63.0 moves node authorization into plans, with individual selection, category snapshots and explicit category following. Migration 119 preserves existing-plan grants and records conversion of historical global access; node editors show authorization read-only and console-created listeners start unassigned. Shared schemes remain optional. Formal bosun v0.95.0 adds non-fatal core preparation diagnostics and native upgrade preflight; update Captain before adopting it. [Permission and compatibility boundaries](docs/PLAN_ACCESS.md).

Captain v1.62.0 makes [plan permissions](docs/PLAN_ACCESS.md) independent by default with explicit reusable schemes, retains legacy account grants, and includes the reviewed Surge VLESS and Go 1.26.11 security updates. Migration 118 and rollback floor v1.62.0 protect ownership; the formal bosun v0.94.0 library is used without new agent fields for plan access.

### Inbound workspace and independent credentials

Use **Subscription nodes / Inbounds / Lines / External nodes** to manage publishing
and actual listeners separately. The global inbound directory supports server,
protocol and usage filters, linked subscription counts and owner-bound editing.
Independent SOCKS5 and single-key SS2022 listeners use their own credentials and
cannot be assigned to plans or subscriptions. See
[standalone inbound operation](docs/STANDALONE_INBOUNDS.md).

NaiveProxy TLS has a quick preset and sing-box / naive+https subscription output
in v1.71.0. Use a compatible client, trusted certificate, and bosun v0.101.0 or
later for corrected user accounting. See [Naive subscriptions](docs/SUBSCRIPTIONS.md#naiveproxy-captain-v1710).

Captain v1.72.0 / bosun v0.102.0: [Agent communication modes and installation feedback](docs/AGENT_CHANNELS.md) describe automatic WebSocket / HTTP / Pull selection, immediate execution receipts and staged readiness checks.

Captain v1.72.1 / bosun v0.102.1 refresh backup/database, monitoring, frontend and
build dependencies. Existing SSH key formats remain supported in 1.x; the legacy
DSA migration is deferred to 2.0. See [compatibility](docs/COMPATIBILITY.md#ssh-key-parsing-dependency-boundary).

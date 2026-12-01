# Agent communication channels (Captain v1.72.0 / bosun v0.102.0)

The node's **Agent access and downloads** card separates the desired communication
policy, last authenticated channel, fallback reason and observation time. This is
independent of the HTTPS origin and download source. A connected channel is not a
configuration application receipt or end-to-end proxy health check.

- `auto`: negotiate capability through authenticated HTTP, then prefer WebSocket.
  If unavailable, use HTTP long polling, then periodic Pull after a long-poll
  transport/server failure. Retry higher-priority channels after approximately
  two minutes with per-process jitter. Authorization rejection never becomes a
  network fallback or extends an offline authorization lease.
- `websocket`: use the WebSocket channel after bootstrap negotiation; report an
  error when unavailable rather than silently selecting another mode.
- `http`: retain conditional HTTP long polling.
- `pull`: periodic conditional GET without a held request (five-second watcher).

All three channels are initiated outbound by bosun. No inbound node management
port is opened. In this implementation HTTP means long polling, not Captain
calling a public agent listener. This definition is intentional: upstream MMWX
manuals disagree about the directions of HTTP/Pull. We reuse the useful selection
and fallback behavior without depending on those ambiguous descriptions or
copying unpublished agent code.

WebSocket carries state, report, probe beat and execution feedback operations on
one bounded multiplexed connection. Pairing, artifacts, diagnostic streaming and
same-panel migration proofs retain their existing HTTP paths and trust rules.
The state wait is 20 seconds; server-side change checks remain two seconds.
This periodic exchange keeps an idle socket active without increasing billing
sampling frequency. Reverse proxies must forward WebSocket upgrades and allow an idle timeout
comfortably above the normal 20-second exchange interval. The peer read deadline
is 65 seconds. Certificates remain verified; do not disable
TLS verification to make a channel connect.

Custom HTTP transports/proxies are retained through HTTP when their behavior
cannot safely be reproduced by the WebSocket dialer. Strict WebSocket mode then
reports unavailability. Automatic mode does not bypass an explicitly configured
proxy. A lost WebSocket write/ACK is not replayed automatically over HTTP. Reports
retry through their original durable traffic receipt; independent observations
keep their existing freshness/session fences.

Execution feedback is separate from accounting: startup, configuration application
and Doctor completion wake a one-second coalescing loop with one outstanding
request and bounded retries. Failed feedback rebuilds current evidence rather
than replaying an old success. Configuration, delivery, process and sequence
checks are shared with regular reports; feedback never reads/resets traffic
counters, changes usage, or acknowledges a journal batch. The first regular
report is requested promptly at startup. Doctor starts about three seconds after
application and runs on the serialized control loop. The configuration card polls
at two seconds while awaiting a result for up to one minute, then returns to the
normal interval. Cached success still expires when offline or stale.

The native installer reports named stages and elapsed time; downloads its service
file before replacing the binary; preserves existing configuration/identity;
starts the service once; and distinguishes service activity, state receipt and
first acknowledged report. A supported agent with no confirmation within 30
seconds reports a pending installation and exits unsuccessfully while leaving the
service available for diagnosis. Proxy readiness/enforcement must still be checked
through execution receipts and Doctor. Clock checks are advisory and do not
modify NTP, networking or kernel settings. SHA256 verification is not described as
an independent publisher signature.

Migration 127 stores per-node policies and identity-bound observations. Older
agents ignore the added capability headers and keep their existing HTTP paths;
older panels are negotiated without speculative WebSocket requests. Changing
policy does not change desired proxy configuration or restart cores. No existing
API path, field or configuration key is removed. New native configuration may set
`panel.captain.connection_mode`; omit this key when targeting old strict YAML
parsers. The installer keeps compatibility by leaving new defaults implicit.

A separate authenticated HTTP policy read remains available when a forced WebSocket channel fails. It carries only the administrator-selected mode/revision, never desired configuration, subscriber credentials or usage. This lets an operator select Auto again without SSH. Monotonic policy revisions fence delayed responses and prevent old replies from restoring a previous choice.

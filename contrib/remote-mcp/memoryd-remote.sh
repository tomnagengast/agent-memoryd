#!/usr/bin/env bash
# memoryd-remote.sh - stdio MCP launcher that works both on the machine that
# runs the memoryd daemon and inside a remote sandbox (Claude Code on the web,
# Codex cloud, Cursor background agents) reached over Tailscale + SSH.
#
# The sandbox environment setup script installs this file on PATH as `memoryd`,
# so the same .mcp.json entry works everywhere with no per-repository files:
#   { "command": "sh", "args": ["-lc", "exec memoryd mcp"] }
# On the daemon host `memoryd` is the real binary; in a sandbox it is this shim.
#
# Local sessions exec `memoryd mcp` directly. Remote sessions join the tailnet
# as an ephemeral node, then exec ssh to the daemon host; a forced command in
# authorized_keys on that host runs `memoryd mcp`, so ssh becomes the stdio
# transport. See docs/remote-access.md for the full setup.
#
# Required environment in remote sessions:
#   TS_AUTHKEY           reusable + ephemeral + tagged Tailscale auth key
#   MEMORYD_MAC_HOST     MagicDNS name of the daemon host
#   MEMORYD_SSH_USER     login user on the daemon host
#   MEMORYD_SSH_KEY_B64  base64 of the dedicated SSH private key (single line)
set -euo pipefail

fail() {
  echo "memoryd-remote: $*" >&2
  exit 1
}

# Installed as `memoryd`, this shim is invoked as `memoryd mcp`. Only the MCP
# server makes sense over the forced-command transport; reject anything else.
case "${1:-mcp}" in
  mcp) ;;
  *) fail "only the mcp subcommand is supported by the remote launcher (got: $1)" ;;
esac

# Claude Code on the web sets CLAUDE_CODE_REMOTE=true. Other sandboxes can
# export MEMORYD_REMOTE=true to force the remote path.
if [ "${CLAUDE_CODE_REMOTE:-}" != "true" ] && [ "${MEMORYD_REMOTE:-}" != "true" ]; then
  real="$(command -v memoryd 2>/dev/null || true)"
  [ -n "${real}" ] || fail "memoryd not on PATH in local session"
  self="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
  resolved="$(cd "$(dirname "${real}")" && pwd)/$(basename "${real}")"
  if [ "${resolved}" = "${self}" ]; then
    fail "PATH resolves memoryd to this launcher; install the real memoryd or export MEMORYD_REMOTE=true"
  fi
  exec "${real}" mcp
fi

for var in TS_AUTHKEY MEMORYD_MAC_HOST MEMORYD_SSH_USER MEMORYD_SSH_KEY_B64; do
  [ -n "${!var:-}" ] || fail "$var is not set; configure it in the environment settings"
done

command -v tailscaled >/dev/null 2>&1 || fail "tailscaled not installed; add the Tailscale install to the environment setup script"
command -v ssh >/dev/null 2>&1 || fail "ssh not installed; add openssh-client to the environment setup script"
command -v nc >/dev/null 2>&1 || fail "nc not installed; add netcat-openbsd to the environment setup script"

# Bring up the tailnet once per sandbox. MCP clients may launch several server
# processes, so serialize startup with a lock. Userspace networking because the
# sandbox has no TUN device; in-memory state so node keys never touch disk.
exec 9>/tmp/memoryd-tailscale.lock
flock 9
if ! tailscale status >/dev/null 2>&1; then
  nohup tailscaled --tun=userspace-networking --socks5-server=localhost:1055 \
    --state=mem: >/tmp/tailscaled.log 2>&1 &
  up=false
  for _ in $(seq 1 30); do
    if tailscale up --auth-key="$TS_AUTHKEY" --hostname=memoryd-remote 2>/dev/null; then
      up=true
      break
    fi
    sleep 1
  done
  [ "$up" = true ] || fail "tailscale up did not succeed within 30s; see /tmp/tailscaled.log"
fi

key=/tmp/memoryd-ssh-key
if [ ! -f "$key" ]; then
  umask 077
  printf '%s' "$MEMORYD_SSH_KEY_B64" | base64 -d >"$key" || fail "MEMORYD_SSH_KEY_B64 is not valid base64"
fi
flock -u 9

# SSH rides the tailnet through tailscaled's SOCKS5 proxy, which also resolves
# the MagicDNS hostname. The forced command on the daemon host ignores any
# requested command and runs `memoryd mcp`.
exec ssh -i "$key" \
  -o IdentitiesOnly=yes \
  -o ProxyCommand="nc -X 5 -x 127.0.0.1:1055 %h %p" \
  -o StrictHostKeyChecking=accept-new \
  -o ServerAliveInterval=30 \
  "$MEMORYD_SSH_USER@$MEMORYD_MAC_HOST"

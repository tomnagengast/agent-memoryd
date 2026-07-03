# Remote Access Over Tailscale

Remote coding agents (Claude Code on the web, Codex cloud, Cursor background agents) run in sandboxes that cannot reach the memoryd daemon on your machine. This guide connects them to it without exposing the daemon to any network: the sandbox joins your tailnet as an ephemeral node and uses SSH as the stdio MCP transport.

The flow, end to end:

```text
sandbox MCP client
  └─ /usr/local/bin/memoryd (launcher shim from contrib/remote-mcp/memoryd-remote.sh)
       └─ tailscaled (userspace, ephemeral node)
            └─ ssh over the tailnet to your machine
                 └─ forced command: memoryd mcp
                      └─ daemon Unix socket ($MEMORYD_HOME/memoryd.sock)
```

Nothing on the daemon host listens on a new port. SSH is the only network entry point, the key is locked to a single command, and the daemon stays the sole store owner.

The daemon host below is assumed to be a Mac; the same shape works on Linux with distribution-equivalent steps. Note that the Tailscale macOS GUI app cannot act as a Tailscale SSH *server* (that requires the open-source `tailscaled` variant), which is why this setup uses macOS's built-in OpenSSH instead.

## Daemon host setup

Confirm the baseline first. The forced command needs the absolute binary path, and the daemon must be running because `memoryd mcp` is a socket client:

```sh
which memoryd
memoryd status
launchctl print gui/$(id -u)/dev.memoryd | grep state
```

**Enable Remote Login**: System Settings → General → Sharing → Remote Login, restricted to your user. Leave "Allow full disk access for remote users" off.

**Harden sshd to keys only** with a drop-in:

```sh
sudo tee /etc/ssh/sshd_config.d/010-hardening.conf <<'EOF'
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
EOF
sudo launchctl kickstart -k system/com.openssh.sshd
```

**Create a dedicated keypair** used for nothing else (no passphrase; the sandbox cannot answer a prompt):

```sh
ssh-keygen -t ed25519 -N "" -C memoryd-remote -f ~/.ssh/memoryd_web
```

**Install the public key with a forced command** in `~/.ssh/authorized_keys`, all on one line. Substitute your username, binary path, and the contents of the `.pub` file:

```text
command="MEMORYD_HOME=/Users/you/.local/share/memoryd /Users/you/.local/bin/memoryd mcp",no-port-forwarding,no-agent-forwarding,no-X11-forwarding,no-pty ssh-ed25519 AAAA... memoryd-remote
```

With a forced command, sshd ignores whatever command the client requests and runs this instead. A leaked key plus tailnet access yields only the MCP tool surface (search, get, add, forget, reflect, status on the memory store), never a shell. `MEMORYD_HOME` is explicit because forced commands run without shell profiles.

Check permissions, since sshd silently ignores loose ones:

```sh
chmod 700 ~/.ssh && chmod 600 ~/.ssh/authorized_keys
```

Produce the base64 payload for the sandbox environment, then optionally remove the private key from disk:

```sh
base64 -i ~/.ssh/memoryd_web | tr -d '\n' | pbcopy
```

**Keep the machine reachable.** An SSH-backed MCP call against a sleeping machine hangs until timeout. Enable "Prevent automatic sleeping when display is off" and "Wake for network access" in Energy settings, and stay logged in: LaunchAgents such as `dev.memoryd` only run inside a logged-in user session.

## Tailnet setup

In the Tailscale admin console:

1. Enable MagicDNS and note the host's full name (`your-mac.tailnet-name.ts.net`).
2. Define a tag and scope the ACLs. The stock ACL is `src: ["*"]`, and `*` includes tagged nodes, so leaving it in place would let a sandbox reach every device on the tailnet:

   ```jsonc
   "tagOwners": {
     "tag:remote-agent": ["autogroup:admin"]
   },
   "acls": [
     {"action": "accept", "src": ["autogroup:member"], "dst": ["*:*"]},
     {"action": "accept", "src": ["tag:remote-agent"], "dst": ["your-mac:22"]}
   ]
   ```

3. Generate an auth key: **Reusable**, **Ephemeral** (nodes self-delete when the sandbox dies), **Pre-approved** if device approval is on, tagged `tag:remote-agent`. Auth keys expire after at most 90 days; when remote sessions suddenly fail to join the tailnet, regenerate the key and update the environment variable.

## Sandbox environment setup (Claude Code on the web)

Configure the cloud environment at claude.ai/code (environment selector → Add/Edit environment).

**Network access**: the sandbox routes outbound traffic through an HTTPS proxy, and `tailscaled` honors `HTTPS_PROXY`. Direct WireGuard/UDP cannot traverse the proxy, so traffic rides Tailscale's DERP relays over 443 — higher latency, fine for this protocol. Choose **Full**, or **Custom** with `*.tailscale.com` plus the default package-manager list (which covers the install script below).

**Environment variables** (`.env` format). Do not wrap values in quotes — quotes are stored as part of the value, and a quoted `TS_AUTHKEY` fails login with `invalid key`. There is no dedicated secrets store yet — these are visible to anyone who can edit the environment, which is why the forced-command key and the scoped ACL matter:

```text
TS_AUTHKEY=tskey-auth-...
MEMORYD_MAC_HOST=your-mac.tailnet-name.ts.net
MEMORYD_SSH_USER=you
MEMORYD_SSH_KEY_B64=<single-line base64 of the private key>
```

**Setup script** (runs as root on Ubuntu, result is cached across sessions). The sandbox image ships neither an SSH client nor netcat, so install both alongside Tailscale, then install the launcher on PATH as `memoryd`:

```sh
#!/bin/bash
curl -fsSL https://tailscale.com/install.sh | sh
apt-get update
apt-get install -y openssh-client netcat-openbsd
curl -fsSL https://raw.githubusercontent.com/tomnagengast/agent-memoryd/main/contrib/remote-mcp/memoryd-remote.sh \
  -o /usr/local/bin/memoryd
chmod +x /usr/local/bin/memoryd
```

The cache stores files, not processes, so `tailscaled` is started per session by the launcher. With `raw.githubusercontent.com` unavailable under Custom network access, either allowlist it or inline the launcher into the setup script with a heredoc.

## Repository setup

MCP servers registered with `claude mcp add` do not carry into cloud sessions; only the repository's `.mcp.json` does. Because the environment setup script installs the launcher as `memoryd`, the repository needs nothing but this entry — no per-repository script copies:

```json
{
  "mcpServers": {
    "agent-memoryd": {
      "type": "stdio",
      "command": "sh",
      "args": ["-lc", "exec memoryd mcp"]
    }
  }
}
```

On the daemon host `memoryd` resolves to the real binary and the entry runs the MCP server directly. In a sandbox it resolves to the launcher shim, which accepts the `mcp` argument and branches: remote sessions (detected via `CLAUDE_CODE_REMOTE`, or forced with `MEMORYD_REMOTE=true` for other sandboxes) start `tailscaled` in userspace-networking mode with in-memory state, join the tailnet with the auth key, then exec `ssh` through the local SOCKS5 proxy, which also resolves the MagicDNS hostname. On any other machine the shim refuses to run rather than loop on itself.

## Verification

Test the daemon-host half from any tailnet device, before involving a sandbox. Send a full MCP handshake through SSH, keeping stdin open long enough to read the responses:

```sh
{ printf '%s\n' \
    '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"probe","version":"0"}}}' \
    '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
    '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'; \
  sleep 2; } | ssh -i ~/.ssh/memoryd_web -o IdentitiesOnly=yes you@your-mac.tailnet-name.ts.net
```

Two JSON lines should come back: an `initialize` result naming `agent-memoryd`, then the tool list. That confirms MagicDNS, the ACL, key auth, the forced command, and the MCP-process-to-daemon socket hop in one shot. A "Pseudo-terminal will not be allocated" warning is expected (`no-pty`). If the probe instead prints `server is closing: EOF`, stdin closed before the handshake finished — real MCP clients hold the pipe open, so this only affects probes without the `sleep`.

Then start a remote session in the configured environment and ask the agent to call the memoryd `status` tool.

While a remote session is connected, `tailscale status` on the daemon host should show the sandbox node owned by `tag:remote-agent`. If it shows your own user instead, the auth key was generated without the tag: the scoped ACL is not constraining that node, and unless the key is ephemeral the device entry will outlive the sandbox. Regenerate the key with the tag and delete the stray device from the admin console.

## Troubleshooting

- **Shell prompt instead of MCP output**: the forced command did not match; check for line wrapping in `authorized_keys` and the permissions above.
- **`Permission denied (publickey)`**: run the probe with `ssh -v` to see which keys were offered; confirm the key file and `IdentitiesOnly`.
- **Sandbox never joins the tailnet**: `cat /tmp/tailscaled.log` in the sandbox and match the signature. A healthy proxy path logs `tshttpproxy: CONNECT response ... for target "controlplane.tailscale.com:443" ...: 200 Connection Established` — tailscaled honors the sandbox's `HTTPS_PROXY` and the proxy CA is already in the system trust store, so no certificate work is needed. `invalid key: unable to validate API key` after a `200` CONNECT means the problem is the key value itself: quotes stored into `TS_AUTHKEY`, an expired or revoked key, or a single-use key that was already consumed (it must be **Reusable**). A CONNECT line with a `403` or no CONNECT line at all means the environment's network access level is blocking `*.tailscale.com`. A registration that succeeds but never comes online with `machineAuthorized=false` means the key was not **Pre-approved** while device approval is enabled.
- **Joined the tailnet but SSH fails**: check the ACL (`tag:remote-agent` → host:22) and watch `tailscale status` on the daemon host for the ephemeral node appearing.
- **Tool calls hang**: the daemon host is asleep or at the login window.

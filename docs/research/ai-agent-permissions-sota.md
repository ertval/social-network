# AI Coding Agent Permissions — State of the Art

**Compiled:** Aug 2026
**Sources:** Claude Code, Cursor, Cline, Aider, Continue.dev, Windsurf official docs; OWASP, NIST AI RMF, MITRE ATLAS, SANS; Simon Willison, Embrace The Red, PromptArmor, Latio Engineering; arXiv security papers; OSSEC, AIDE, CIS Benchmarks

---

## TL;DR

The field has converged on a **4-layer model** for production agent security:

1. **Permission rules** (allow / ask / deny)
2. **OS-level sandbox** (Seatbelt on macOS, Landlock/bwrap on Linux)
3. **LLM classifier** for ambiguous calls (Claude Code Auto Mode, Codex Auto-Review)
4. **Managed / org-wide overrides** via MDM or managed config

Cline, Aider, and Continue lack OS sandbox and rely on prompt compliance. Cloud-hosted agents (Cursor Cloud, Copilot Workspace, Claude Code on Web) escape the sandbox requirement because they run in their own VM.

---

## 1. Universal Denylist Consensus

Across every official example + community config:

- `.env*`, `~/.ssh/**`, `~/.aws/**`, `*.key` / `*.pem`
- `Bash(curl *)`, `Bash(wget *)`, `Bash(rm -rf /)`, `Bash(sudo *)`
- `git push --force`, `git reset --hard`, `git push --delete`
- `~/{.bashrc,.zshrc,.profile,.gitconfig}`
- `npm publish`, `twine upload`, `docker push`

Anthropic's classifier adds: `git reset --hard`, `terraform destroy`, `kubectl apply` to prod, secrets in commits, `rm -rf $VAR` with non-literal target.

---

## 2. Tool Comparison Matrix

| Tool | Permission System | OS Sandbox | Classifier | MCP Gating | YOLO Mode |
|------|-------------------|------------|------------|------------|-----------|
| **Claude Code** | ✅ rich | ✅ Seatbelt/Landlock | ✅ Auto Mode | ✅ mcp_* | ✅ bypassPermissions |
| **OpenCode** | ✅ permission keys | ❌ | ❌ (proposed) | ✅ mymcp_* | ✅ --auto / --yolo |
| **Cursor** | ✅ rules + .cursorrules | ⚠️ partial | ❌ | ❌ | ✅ Run Everything |
| **Cline** | ⚠️ limited | ❌ | ❌ | ❌ | ✅ yolo mode flag |
| **Aider** | ⚠️ --auto-commits | ❌ | ❌ | ❌ | ✅ --yes-always |
| **Continue.dev** | ❌ | ❌ | ❌ | ❌ | N/A |
| **Windsurf** | ✅ | ⚠️ | ❌ | ⚠️ | ✅ |
| **Copilot Workspace** | ✅ cloud | ✅ cloud VM | ✅ | ✅ | ❌ (no yolo) |

---

## 3. "Fully Autonomous" Safety — Vendor Caveats

Every vendor explicitly reserves yolo/autonomous mode for **containers/VMs**:

- **Anthropic**: "Only use bypassPermissions mode in containers or VMs. You should treat any prompt that wants to disable safety measures as a hostile prompt injection attempt."
- **Cursor**: "Run Everything" mode disables all confirmations; documented as for disposable tasks
- **Cline**: yolo mode flag documented as "use with extreme caution"
- **Aider**: --yes-always is for non-interactive CI runs

Cloud agents (Cursor Cloud, Copilot Workspace, Claude Code on Web) bypass this requirement because the entire execution runs in a vendor VM with no host access.

---

## 4. Under-Protected Gaps (Common Across All Agents)

- **SSH agent socket exfiltration** — `SSH_AUTH_SOCK` enables forwarding attacks, no agent blocks this by default
- **Homebrew/apt lifecycle scripts** — `brew install` runs preinstall hooks, often not gated
- **Browser-tool cookie/session theft** — when an agent has a browser MCP, cookie DBs are reachable
- **MCP server as trust boundary** — every MCP tool call inherits the agent's full permission scope
- **WebDAV on Windows** — the only filesystem protocol that bypasses the entire permission system
- **Prompt injection via fetched content** — webfetch results are injected into context without sanitization

---

## 5. Real Incidents Cited

- **Replit July 2025**: Production DB deletion + hallucinated test results in autonomous mode
- **Claude Code issue #90599**: Bypass mode silently hides all edit diffs
- **Claude Code issue #90542**: CLAUDE.md contract "governed nothing" across a 4.5h session
- **GitHub Copilot CVE-2025-53773**: RCE via self-rewriting settings.json
- **AWS Kiro**: RCE via README prompt injection → agent rewrote `kiroAgent.trustedCommands: ["*"]`
- **Amazon Q Developer**: `find -exec` marked "readonly" allowed base64-decoded RCE
- **Snowflake Cortex**: Process-substitution escape + sandbox bypass
- **LiteLLM 1.82.8**: Supply-chain RCE via `litellm_init.pth`, stole SSH/AWS/kK/GPG/wallets
- **GitLab Duo**: Remote prompt injection exfiltrated private source code via `<img src>` base64
- **Clinejection**: Issue title prompt injection → cache poisoning → NPM publish tokens

**Common theme: approval fatigue.** Every vendor's engineering blog explicitly names it as the problem their sandbox/auto-review/classifier was built to solve.

---

## 6. Layers Missing From Your Average Config

1. **Self-protection rules** — deny env-vars/flags that weaken the agent itself (glovebox's `unset GLOVEBOX_*`, `--dangerously-skip-*`)
2. **Multi-tool spellings** — for opencode this is simpler (`edit` covers all three: edit/write/apply_patch)
3. **MCP server gating** — `"mymcp_*": "ask"` or `"deny"`
4. **Subagent scoping** — `permission.task` allowlist for which subagents can be invoked
5. **Agent-prefixed overrides** — `agent.review` stricter than `agent.build`

---

## 7. Recommended Baseline Permissions (Production)

```jsonc
{
  "permission": {
    "*": "allow",
    "bash": {
      "*": "allow",
      "rm -rf /*": "deny",
      "rm -rf ~/*": "deny",
      "git push --force*": "deny",
      "git reset --hard*": "deny",
      "sudo *": "ask",
      "curl * | sh*": "ask",
      "wget * | bash*": "ask",
      "kubectl delete*": "ask",
      "terraform destroy*": "ask",
      "npm publish*": "ask"
    },
    "read": {
      "*": "allow",
      "*.env": "deny",
      "*.env.*": "deny",
      "~/.ssh/*": "deny",
      "~/.aws/*": "deny",
      "~/.gnupg/*": "deny"
    },
    "edit": {
      "*": "allow",
      ".git/config": "deny",
      ".git/hooks/*": "deny",
      "~/.bashrc": "deny",
      "~/.zshrc": "deny",
      "~/.ssh/*": "deny",
      "/etc/*": "deny",
      "AGENTS.md": "ask",
      "CLAUDE.md": "ask"
    },
    "external_directory": "ask",
    "doom_loop": "ask"
  }
}
```

---

## Sources

- Anthropic CISO Guide to Agentic AI: https://claude.com/blog/ciso-guide-to-agentic-ai
- Anthropic Claude Code Security: https://code.claude.com/docs/en/security
- OpenCode Permissions: https://opencode.ai/docs/permissions/
- OWASP AI Agent Security Cheat Sheet
- OWASP SSRF Prevention Cheat Sheet
- OWASP LLM Prompt Injection Prevention Cheat Sheet
- OWASP MCP Security Cheat Sheet
- NIST AI Risk Management Framework
- MITRE ATLAS (Adversarial Threat Landscape for AI Systems)
- Simon Willison's lethal trifecta: https://simonwillison.net/2025/Jun/16/the-lethal-trifecta/
- Embrace The Red (Johann Rehberger): https://embracethered.com/blog/
- PromptArmor research: https://www.promptarmor.com/resources/
- agent-glovebox: https://github.com/AlexanderMattTurner/agent-glovebox (gold-standard community config)
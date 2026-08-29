# Subagent Safety — Permission Inheritance, Privilege Escalation, Patterns

**Compiled:** Aug 2026
**Sources:** OpenCode docs, Claude Code docs (8 pages), Anthropic engineering blog, OWASP Agentic Security Initiative, Aider, Cursor

---

## TL;DR

Permission inheritance in multi-agent systems is **task-conditioned**. OpenCode uses *intersection-not-union* per-agent (you can narrow but not widen). Claude Code's behavior is **asymmetric** — subagents can tighten except when the parent is in `bypassPermissions`/`acceptEdits`/`auto` modes.

The single most important architectural defense: **tokens never reachable from the sandbox where generated code runs** (Anthropic's Managed Agents pattern).

---

## 1. Permission Inheritance Models

### OpenCode
- `merge([...global, ...agent])` then `findLast` matches → **agent rules win when they match the same (key, pattern)**
- Falls through to global if agent doesn't define a match
- `permission.task` allowlist for which subagents can be invoked
- `subagent_depth` top-level config (default 1) prevents subagents from spawning subagents

### Claude Code
- Subagent permissions defined in markdown frontmatter
- Inherits from parent by default
- **Asymmetric**: subagents can tighten, but cannot loosen parent restrictions when parent is in `bypassPermissions`
- `Bash` deny removes the tool from context entirely (good — model won't try)
- `Write(path)` rules silently never match if pattern syntax is wrong (bad — false sense of security)
- `@`-mention bypasses `task: deny` (deliberate feature for users)

### Anthropic Managed Agents (production reference)
- Credentials kept **out of sandbox entirely**
- Connector calls proxied — real creds never enter sandbox
- `mask` mode for tokens, per-socket auth
- `SendMessage` never counts as consent for consequential actions

---

## 2. Privilege Escalation Vectors (Documented)

1. **Depth bypass**: Subagent launches sub-subagent that has different permission scope
2. **Settings-file overwrite**: Agent rewrites its own config to widen permissions
   - Defeated by Claude Code's `protected paths` list
3. **MCP smuggle via plugin**: Claude Code blocks `mcpServers`/`hooks`/`permissionMode` keys in plugin subagent definitions, but not all agents do
4. **Wrapper-bypass attacks**: `Bash(devbox run *)`, `Bash(nix-shell *)`, `Bash(docker run *)` — wrapper passes arbitrary args to a tool marked as a known-safe prefix

---

## 3. Recursive Spawning — Stop Conditions

- **Claude Code**: depth limit + `maxTurns` per subagent
- **OpenCode**: `steps` per agent + `subagent_depth` top-level
- **Cross-session messaging**: burst throttling + 50-queue cap
- **Doom loop detection**: fires after 3 identical calls — ask vs deny

---

## 4. Common Mistakes

| Mistake | Why it's wrong |
|---|---|
| Bare `Bash` deny hides tool from context | Good for safety but agent can't even attempt legitimate use |
| `Write(path)` rules silently never matched | False sense of security; verify with test |
| `@`-mention bypass of `task: deny` | Deliberate feature; design for it |
| `--dangerously-skip-permissions` outside containers | Documented anti-pattern; only safe in disposable VM |
| Relying on `subagent_depth` only | Doesn't catch wrapper-bypass attacks |
| MCP tool with broad scope | Inherits agent's full permission set |

---

## 5. Per-Agent Configuration Patterns

### OpenCode (in opencode.json)

```jsonc
"agent": {
  "build": {
    "permission": {
      "edit": { "AGENTS.md": "ask", "CLAUDE.md": "ask" },
      "task": { "*": "allow", "review-*": "ask" }
    }
  },
  "plan": {
    "permission": {
      "edit": "deny",
      "bash": "deny",
      "task": { "explore": "allow", "scout": "allow" }
    }
  },
  "review": {
    "permission": {
      "edit": "deny",
      "bash": "deny",
      "task": { "*": "deny" }
    }
  }
}
```

### Claude Code Subagent (markdown)

```markdown
---
description: Code review without edits
mode: subagent
permission:
  edit: deny
  bash: deny
  webfetch: deny
---

Only analyze code and suggest changes.
```

---

## 6. Anthropic Managed Agents — Reference Architecture

The gold-standard pattern from Anthropic engineering blog:

1. **Identity from your IdP** — SAML/OIDC, SCIM provisioning, scoped roles
2. **Connector allowlists** — admin-enable + user-authorize two-gate model
3. **Per-tool, per-action approval** — allow drafting, never auto-send; allow reads, never deletes
4. **Sandboxed execution** — agent loop runs in ephemeral VM, **separated from production keys**
5. **Egress allowlisting** — proxy the agent cannot reconfigure
6. **Telemetry to SIEM over OpenTelemetry** — tool name, MCP server, params, outcome, user identity
7. **Org-wide off switch** — disable connectors for all users including active sessions

---

## 7. Confused Deputy — The Core Problem

The classic confused-deputy in agent systems: the agent (deputy) is authorized by the user, but performs an action on behalf of an attacker (principal).

**Mitigations:**
- **Capability-based auth** — short-lived scoped tokens, not long-lived service credentials
- **Step-up auth** — require re-auth for high-risk actions (push, delete, deploy)
- **Audit trail** — every consequential action traceable to user identity, not just agent
- **No ambient authority** — agent has no ambient creds; every action is explicit

---

## Sources

- OpenCode docs: https://opencode.ai/docs/agents/
- Claude Code subagents: https://code.claude.com/docs/en/sub-agents
- Anthropic Equipping Agents with Skills: https://www.anthropic.com/engineering/equipping-agents-for-the-real-world-with-agent-skills
- Anthropic Scaling Managed Agents: https://www.anthropic.com/engineering/managed-agents
- Anthropic CISO Guide: https://claude.com/blog/ciso-guide-to-agentic-ai
- OWASP Agentic Security Initiative
- Aider docs: https://aider.chat/docs/
- Cursor docs: https://docs.cursor.com/
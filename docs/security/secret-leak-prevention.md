# Secret Leak Prevention for AI Coding Agents

**Compiled:** Aug 2026
**Sources:** OWASP Secrets Management Cheat Sheet, TruffleHog/gitleaks/git-secrets default rulesets, AWS/Azure/GCP IMDS docs, Anthropic/OpenAI safety docs, Anthropic CISO Guide, OWASP AI Agent Security Cheat Sheet

---

## TL;DR

The agent's `read` tool must be denied access to:

1. **Credential stores** — `~/.ssh/`, `~/.aws/`, `~/.azure/`, `~/.gnupg/`, `~/.docker/config.json`, `~/.kube/config`
2. **Project env files** — `.env`, `.env.*`, plus `.env.example` allowed
3. **CLI credential files** — `~/.npmrc`, `~/.pypirc`, `~/.cargo/credentials*`, `~/.gem/credentials*`, `~/.bundle/config`, `~/.m2/settings.xml`, `~/.config/pip/pip.conf`
4. **Database history files** — `~/.pgpass`, `~/.my.cnf`, `~/.mysql_history`, `~/.psql_history`, `~/.rediscli_history`
5. **Browser cookie + keychain DBs** — `~/Library/Keychains/`, `~/Library/Cookies/`, `~/.mozilla/`, Chrome/Safari/Firefox storage
6. **System secrets** — `/etc/shadow`, `/etc/sudoers*`, `/etc/ssh/ssh_host_*`, `/etc/ssl/certs/*`, `/usr/local/share/ca-certificates/*`
7. **Cloud instance metadata endpoints** — `169.254.169.254`, `metadata.google.internal`, `[fd00:ec2::254]`

Plus redacting ~300 env var prefix patterns from prompts and tool output.

---

## 1. File Paths to Deny Read Access

### Shell history (often contains pasted secrets)
- `~/.bash_history`, `~/.zsh_history`, `~/.python_history`
- `~/.mysql_history`, `~/.psql_history`, `~/.rediscli_history`

### SSH / TLS
- `~/.ssh/id_rsa*`, `~/.ssh/id_ed25519*`, `~/.ssh/id_ecdsa*`
- `~/.ssh/authorized_keys*`, `~/.ssh/known_hosts*`
- `~/.ssh/*.pem`, `*.pem`, `*.key`, `*.p12`, `*.pfx`, `*.keystore`, `*.jks`

### Cloud provider credentials
- `~/.aws/*` — access keys, session tokens, config, SSO cache
- `~/.azure/*` — Azure CLI tokens
- `~/.config/gh/*` — GitHub CLI auth
- `~/.docker/config.json` — registry auth, including `auths` with base64 creds
- `~/.kube/config` — k8s cluster access tokens

### Package manager credentials
- `~/.npmrc` — npm registry auth tokens
- `~/.pypirc` — PyPI auth
- `~/.cargo/credentials*` — crates.io auth
- `~/.gem/credentials*` — RubyGems auth
- `~/.bundle/config` — Bundler mirror config
- `~/.m2/settings.xml` — Maven repo credentials
- `~/.composer/auth.json` — PHP composer
- `~/.config/pip/pip.conf` — pip mirror/index
- `~/.gemrc` — RubyGems config

### Database credentials
- `~/.pgpass`, `~/.my.cnf`, `~/.mongorc.js`
- `/etc/mysql/*`, `/etc/postgresql/*`

### Git credentials
- `~/.git-credentials` — plaintext PAT
- `~/.gitconfig` — can include `[credential]` helpers

### Vault / KMS
- `~/.vault-token` — HashiCorp Vault
- `~/.config/hashicorp/` — Vault config
- AWS/Azure/GCP CLI session caches

### Browsers
- `~/Library/Keychains/*` (macOS)
- `~/Library/Cookies/*`
- `~/Library/Application Support/Google/Chrome/*`
- `~/.config/google-chrome/*`
- `~/.mozilla/*` (Firefox)

### Crypto wallets
- `~/.bitcoin/`, `~/.ethereum/`, `~/.litecoin/`, `~/.monero/`
- `~/.zcash/`, `~/.dash/`, `~/.dogecoin/`

### System secrets
- `/etc/shadow`, `/etc/passwd`, `/etc/sudoers`, `/etc/sudoers.d/*`
- `/etc/ssh/sshd_config*`, `/etc/ssh/ssh_host_*`
- `/etc/ssl/certs/*`, `/usr/local/share/ca-certificates/*`
- `/etc/ca-certificates/*`

---

## 2. Environment Variables to Redact

### Universal prefix denylist
- `*PASSWORD*`, `*SECRET*`, `*TOKEN*`, `*KEY*`, `*AUTH*`, `*CRED*`

### Cloud providers
- `AWS_*`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`
- `AZURE_*`, `AZURE_CLIENT_SECRET`, `AZURE_TENANT_ID`
- `GOOGLE_*`, `GCP_*`, `GCS_*`
- `ALIBABA_*`, `TENCENT_*`, `ORACLE_*`
- `DIGITALOCEAN_*`, `HEROKU_*`, `CLOUDFLARE_*`

### SaaS tokens
- `SLACK_*`, `SLACK_TOKEN`, `SLACK_WEBHOOK_URL`
- `DISCORD_*`, `DISCORD_TOKEN`, `DISCORD_WEBHOOK_URL`
- `TWILIO_*`, `SENDGRID_*`, `MAILGUN_*`
- `STRIPE_*`, `PAYPAL_*`, `PLAID_*`

### AI providers
- `OPENAI_*`, `OPENAI_API_KEY`
- `ANTHROPIC_*`, `ANTHROPIC_API_KEY`
- `COHERE_*`, `HUGGINGFACE_*`, `REPLICATE_*`
- `AZURE_OPENAI_*`, `OPENROUTER_*`
- `GOOGLE_API_KEY`

### OAuth / JWT
- `OAUTH_*`, `JWT_*`, `SESSION_SECRET`

### Database URLs
- `DATABASE_URL`, `MONGODB_URI`, `REDIS_URL`, `POSTGRES_*`
- `MYSQL_*`, `KAFKA_*`, `RABBITMQ_*`

### CI tokens
- `GITHUB_TOKEN`, `GITLAB_TOKEN`, `CIRCLECI_*`, `TRAVIS_*`
- `JENKINS_*`, `BUILDKITE_*`

### Crypto
- `*WALLET*`, `*MNEMONIC*`, `*SEED*`, `*PRIVATE_KEY*`

---

## 3. Network Endpoints to Block

| Service | Endpoint |
|---|---|
| AWS IMDS | `169.254.169.254`, `metadata.amazonaws.com` |
| AWS IMDSv6 | `[fd00:ec2::254]` |
| Azure IMDS | `169.254.169.254`, `metadata.azure.com` |
| GCP metadata | `metadata.google.internal`, `169.254.169.254` |
| Oracle OCI | `192.0.0.192/30`, `fd00:c2::192/28` |
| RFC1918 private | `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` |
| Loopback | `127.0.0.0/8`, `::1/128` |
| Link-local | `169.254.0.0/16` |
| CGNAT | `100.64.0.0/10` |
| Multicast | `224.0.0.0/4`, `ff00::/8` |

---

## 4. Real Incidents

- **Legit Security GitLab Duo (Feb→May 2025)**: Prompt injection in private source code exfiltrated via `<img src>` base64 encoding
- **LiteLLM 1.82.8 (Mar 2026)**: `litellm_init.pth` stole SSH, AWS, k8s, Docker, GPG, wallets, browser cookies
- **Trivy supply-chain (CrowdStrike disclosure)**: CI compromise → PyPI token → LiteLLM publish
- **AWS Toolkit VS Code (GHSA-7g7f-ff96-5gcw)**: Malicious script injected into shipped extension

---

## 5. Defense-in-Depth Recommendations

1. **Drop agent UID's group memberships** — remove from `docker`, `lxd`, `sudo`, `wheel` groups
2. **Use OS keyring** instead of plaintext credential files (`pass`, `gopass`)
3. **Rotate secrets aggressively** — assume any secret the agent *could have read* is compromised
4. **Enable MFA on all cloud accounts** so credential theft alone is insufficient
5. **Audit with TruffleHog/gitleaks** in CI — not for the agent, but as the safety net
6. **Run agent in container with `--read-only` rootfs** and ephemeral credentials
7. **Inject only scoped, short-lived tokens** instead of mounting full credential directories

---

## Sources

- OWASP Secrets Management Cheat Sheet: https://cheatsheetseries.owasp.org/cheatsheets/Secrets_Management_Cheat_Sheet.html
- OWASP AI Agent Security Cheat Sheet: https://cheatsheetseries.owasp.org/cheatsheets/AI_Agent_Security_Cheat_Sheet.html
- TruffleHog default rules: https://github.com/trufflesecurity/trufflehog
- gitleaks default rules: https://github.com/gitleaks/gitleaks/blob/master/config/gitleaks.toml
- AWS IMDSv2 docs: https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/instancedata-data-retrieval.html
- Anthropic CISO Guide: https://claude.com/blog/ciso-guide-to-agentic-ai
- Legit Security GitLab Duo disclosure: https://www.legitsecurity.com/blog/remote-prompt-injection-in-gitlab-duo
- LiteLLM GHSA: https://github.com/BerriAI/litellm/issues/24512
- CrowdStrike Trivy disclosure: https://www.crowdstrike.com/en-us/blog/from-scanner-to-stealer-inside-the-trivy-action-supply-chain-compromise/
# Parallel Subagents — Optimal Count & Best Practices

**Compiled:** Aug 2026
**Sources:** Anthropic Engineering, arXiv (MoA, STORM, MAD, Self-Consistency, Large Language Monkeys, Compute-Optimal Test-Time Scaling), Google Research, OpenAI docs, OpenCode docs, Lilian Weng, Sebastian Raschka

---

## TL;DR

**No universal optimum.** Empirical evidence points to a tiered, task-conditioned strategy. The most-cited production system (Anthropic's Research feature) explicitly encodes **three tiers: 1 / 2–4 / 10+**.

| Method | Empirical sweet spot | Diminishing returns begin |
|---|---|---|
| Self-consistency majority vote | 10–40 | by 40 |
| PRM-based best-of-N | 100–500+ | not reached at 1860 |
| Multi-agent debate | 3 agents × 2–4 rounds | 4 rounds; ≥5 needs summarization |
| Multi-model ensemble (MoA) | ~6 proposers | by 6 |
| Centralized orchestrator + workers | 1 + 2–4 | beyond 4 = regression |
| Anthropic Research (production) | 1 / 2–4 / 10+ tiered | — |

---

## 1. Self-Consistency (Wang et al. 2022, arXiv:2203.11171)

Sample N diverse reasoning paths, majority vote over final answers.

**Concrete numbers** (40 paths, PaLM-540B):

| Task | Greedy | Self-Consistency (40) | Δ |
|------|--------|----------------------|---|
| GSM8K | 56.5% | 74.4% | **+17.9%** |
| SVAMP | 79.0% | 86.6% | +7.6% |
| AQuA | 35.8% | 48.3% | +12.5% |
| StrategyQA | 75.3% | 81.6% | +6.3% |
| ARC-c | 85.2% | 88.7% | +3.5% |

Tested N ∈ {1, 5, 10, 20, 40}. **Accuracy monotonically increases through 40** on every task. Standard deviation shrinks (GSM8K: ±2.6 std at N=5 → ±0.2 at N=40). The paper: *"sampling a higher number (e.g., 40) of reasoning paths leads to a consistently better performance."*

**Key findings:**
- Simple majority vote ≈ weighted-by-probability vote (within ±0.3%)
- Robust to T ∈ [0.5, 1.0], top-k ∈ [10, 80], nucleus p ∈ [0.7, 0.95]
- Diversity in reasoning path matters much more than diversity in prompt
- Combining with model ensembles adds ≤1.8% on GSM8K

---

## 2. Let's Verify Step by Step (Lightman et al. 2023, arXiv:2305.20050)

Best large-scale best-of-N scaling curve. Test-time budget N ∈ [1, 1860] on MATH, GPT-4.

**Headline numbers (best-of-1860):**
- Majority voting: 69.6%
- Outcome-supervised RM (ORM): 72.4%
- **Process-supervised RM (PRM): 78.2%**

**Scaling shape:**
- PRM > ORM > majority voting for all N
- Gap **widens as N grows**
- At small N (≤10): PRM advantage ~5%. At large N (>100): gap grows to ~9%
- Majority voting plateaus around N=500–1000 (69.6% at N=1860). PRM keeps improving.

---

## 3. Multi-Agent Debate (Du et al. 2023, arXiv:2305.14325)

3 chatGPT agents, 2 rounds, 6 tasks:

| Task | Single | Multi-Agent Debate |
|------|--------|-------------------|
| Arithmetic | 67.0% | **81.8%** |
| GSM8K | 77.0% | **85.0%** |
| Chess (ΔPS) | 91.4 | **122.9** |
| Biographies | 66.0% | **73.8%** |
| MMLU | 63.9% | **71.1%** |

**Scaling findings:**
- Performance monotonically increases with more agents on arithmetic
- At ≥5 agents, summarization of other agents' responses becomes necessary
- Performance rises through 4 rounds, then plateaus above 4 rounds
- Cross-model debate: chatGPT alone 14/20, Bard alone 11/20, joint debate 17/20
- Persona initialization bumps MMLU 71.1 → 74.2%

---

## 4. Mixture-of-Agents (Wang et al., arXiv:2406.04692, Jun 2024)

Architecture: 3 layers × 6 proposers → 1 aggregator.

- **Result**: AlpacaEval 2.0 = **65.1%** vs GPT-4 Omni's 57.5% using only open-source models
- **Scaling curve**: gains plateau after ~6 proposers per layer; deeper stacks (3 layers) beat wider single layers
- Cost grows linearly with agents; quality grows sub-linearly

---

## 5. STORM (Stanford, NAACL 2024, arXiv:2402.14207)

MapReduce for research article generation.

- **Pre-writing stage**: simulates N writers with diverse perspectives, each asks a topic expert grounded on web sources
- Empirically: **diverse perspectives > more agents of the same perspective**
- ~5–7 perspectives per topic outperformed adding more redundant ones
- **+25% absolute** improvement in organization, **+10%** in coverage vs RAG baseline

---

## 6. Large Language Monkeys (Brown et al. 2024, arXiv:2407.21787)

Coverage vs precision decomposition.

| Task | Model | pass@1 | pass@100 | pass@10k | Oracle gap |
|------|-------|--------|----------|----------|------------|
| **SWE-bench Lite** | DeepSeek-Coder-V2 | 15.9% | — | **56% @250** | exceeds 43% SOTA |
| MATH | Llama-3-8B | — | 82.9% | 98.44% | coverage |
| MATH | (majority vote) | — | 40.5% | **41.41%** | plateau |

**Key finding:** Without automatic verifiers, majority voting and reward-model selection **plateau around 100 samples**. Coverage keeps growing, but you can't find the correct answer.

**SWE cost benchmark:**
- DeepSeek-Coder-V2: $0.0072/attempt × 5 attempts = **29.62%** at **$10.8**
- GPT-4o: $0.13/attempt × 1 = 24.00% at $39 (3.6×)
- Claude 3.5 Sonnet: $0.17/attempt × 1 = 26.70% at $51 (4.7×)

→ **5× parallel DeepSeek > 1× GPT-4o** at 28% of the cost.

---

## 7. Inference Compute Scaling (Snell et al. 2024, arXiv:2408.03314)

Google DeepMind compute-optimal allocation.

- Adaptive compute-optimal strategy: **~4× less compute** for same quality as best-of-N baseline
- Easy problems → sequential revisions
- Hard problems → parallel sampling or beam search against a PRM
- Very hard problems → no method helps; pretraining compute beats inference compute

**Critical caveat (Section 5.3):** *"Beam search can degrade performance on easy problems"* — verifier exploitation.

---

## 8. Anthropic's Multi-Agent Research (Jun 2025)

The most authoritative production post on the topic.

**Architecture**: orchestrator (lead) + N worker subagents.

**Empirical scaling rule (verbatim):**
> "Simple fact-finding requires just 1 agent with 3–10 tool calls, direct comparisons might need 2–4 subagents with 10–15 calls each, and complex research might use more than 10 subagents with clearly divided responsibilities."

**Concrete fan-out**: "the lead agent spins up 3–5 subagents in parallel rather than serially" and "the subagents use 3+ tools in parallel."

**Result**: Multi-agent Opus4 + Sonnet 4 subagents **outperformed single Opus 4 by 90.2%** on internal research eval. Token usage explained **80%** of variance on BrowseComp.

**Cost reality**: multi-agent uses **~15×** more tokens than chat, ~4× more than single-agent chat.

**Anti-pattern**: early agents spawned **50 subagents** for simple queries → fixed with scaling rules.

---

## 9. Google Research — Towards a Science of Scaling Agent Systems (Jan 2026, arXiv:2512.08296)

Evaluated **180 agent configurations** across 4 benchmarks and 3 model families.

| Task type | Best architecture | Δ vs single-agent |
|---|---|---|
| **Parallelizable** (Finance-Agent) | Centralized multi-agent | **+80.9%** |
| **Sequential** (PlanCraft) | Single-agent | **-39% to -70%** |
| **Tool-heavy** (coding) | Single-agent | Tool-coordination tax dominates |

**Architecture comparison (error amplification):**
- Single-agent: baseline
- **Centralized (orchestrator)**: 4.4× error amplification
- **Independent (no comms)**: **17.2× error amplification**
- Decentralized (peer): high overhead, marginal gains

Predictive model accuracy: **87%** on unseen tasks (R² = 0.513).

**Concrete recommendation**: "**Centralized coordination**" — one orchestrator + 2-4 specialized workers. **Not** 5-7 peer subagents without a coordinator.

---

## 10. OpenCode's Own Position

From `/docs/agents/`:
- `general` agent description: *"A general-purpose agent for researching complex questions and executing multi-step tasks. Has full tool access (except todo), so it can make file changes when needed. **Use this to run multiple units of work in parallel.**"*
- `explore`: read-only, fast
- `scout`: read-only, external docs
- **No documented explicit max-fan-out number**

**Subagent depth cap** (top-level `subagent_depth` config): defaults to **1**, prevents subagents from launching subagents.

**Real-world cost disasters documented in OpenCode issues:**
- #45442: Background `general` subagent infinite loop, 364 identical grep calls, 142M cache-read tokens
- #45417: Session cost excludes subagent cost (displayed cost far below billed)
- #44931: Background subagents hang silently on 429 rate-limits
- #45480: Task lifecycle bugs, results go missing

---

## 11. Cost vs Quality Tradeoffs

| Strategy | Quality Δ | Cost Δ | Sweet spot |
|---|---|---|---|
| Single agent | baseline | 1× | trivial queries |
| 2–4 parallel subagents | +30–90% (Anthropic) | 4–8× tokens | most research tasks |
| 5–6 ensemble (MoA) | +10–15% over 3 | 2× over 3 | adversarial review |
| 10+ subagents | marginal | 15×+ | very complex research only |
| >50 subagents | negative (failure mode) | unsustainable | anti-pattern |

---

## 12. Anti-Patterns Confirmed by Data

1. **Parallel samples with no verifier** → plateau ~100 samples, pay 100× cost for ~1% gain
2. **Self-correction loops** → often degrades (Huang 2023); external feedback required
3. **Multi-agent for tightly-coupled tasks** → coordination overhead exceeds benefit
4. **o1-style reasoning on easy problems** → 50% outcome efficiency, 2000% cost overhead
5. **Beam search on easy problems** → verifier exploitation, performance *degrades* with budget
6. **Same-prompt parallel with shared bias** → correlated errors, no diversity gain
7. **Independent fan-out without orchestrator** → 17.2× error amplification (Google 2026)
8. **Spawning 50+ subagents for simple queries** → documented failure mode (Anthropic)

---

## 13. Recommended Pattern for "Fan-Out Search → Aggregate"

1. **1 orchestrator** (strong model, e.g., Opus/Sonnet) that decomposes the research question
2. **2-5 specialized search agents** (can use cheaper models like Haiku) with focused, divergent prompts
3. **1 aggregator/validator** that:
   - Deduplicates findings
   - Cross-checks claims against multiple agents
   - Identifies disagreements and triggers re-search on gaps
4. **Elo or pairwise ranking** when quality discrimination matters
5. **Synthesis step** for the final answer

---

## Sources

- Self-Consistency: https://arxiv.org/abs/2203.11171
- Let's Verify: https://arxiv.org/abs/2305.20050
- Multi-Agent Debate: https://arxiv.org/abs/2305.14325
- Mixture-of-Agents: https://arxiv.org/abs/2406.04692
- STORM: https://arxiv.org/abs/2402.14207
- Large Language Monkeys: https://arxiv.org/abs/2407.21787
- Snell et al. Compute-Optimal: https://arxiv.org/abs/2408.03314
- Anthropic Building Effective Agents: https://www.anthropic.com/engineering/building-effective-agents
- Anthropic How We Built Multi-Agent Research: https://www.anthropic.com/engineering/multi-agent-research-system
- Google Towards a Science of Scaling Agent Systems: https://research.google/blog/towards-a-science-of-scaling-agent-systems-when-and-why-agent-systems-work/
- OpenCode docs: https://opencode.ai/docs/agents/
- Lilian Weng: https://lilianweng.github.io/posts/2023-06-23-agent/
- Sebastian Raschka: https://magazine.sebastianraschka.com/p/state-of-llm-reasoning-and-inference-scaling
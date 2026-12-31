# AI coding agents workflow research

- Tool: Claude Code, model `claude-opus-5-6`
- From 2026-12-29 to 2026-12-30
- 6 messages of the owner, 31 answers, 99 tool calls
- Rendered from the raw record `b8ac5f5b-f949-461d-beb9-9730b586c67d.jsonl`. See [README.md](README.md) for what was left out and masked.

## User (2026-12-29)

i am working on a take home case for insider one called smart campaign composer.

we are using go, postgresql, vue, docker compose and the claude api. architecture planning is complete and backend implementation has already started.

i want to research how we can improve our ai assisted development workflow using existing skills, plugins or custom project specific skills.

first read AGENTS.md, docs/ARCHITECTURE.md and DECISIONS.md to understand the project and our existing development workflow.

the company specifically evaluates how we use ai coding agents, how we review their output, how we verify correctness and whether our rules, skills and hooks actually support the project.

i want you to research existing solutions from github, official anthropic and openai repositories, plugin marketplaces and other reputable sources.

focus on the following areas.

- go backend development
- test driven development
- concurrency and distributed systems testing
- postgresql and sql review
- code review
- systematic debugging
- implementation verification
- claude api integration
- llm evaluation
- frontend design and vue development
- end to end testing

also inspect the skills and plugins already installed in my claude code

for each candidate evaluate its actual instructions, maintainers, popularity, maintenance activity, compatibility with our architecture, potential conflicts with our existing workflow and the value it would add to this specific project.

do not recommend a skill solely because it has a high github star count.

i also want to understand whether writing our own project specific implementation, testing or review skills would provide meaningful benefits over existing solutions.

compare the following approaches.

- existing skills only
- custom skills only
- a hybrid approach
- continuing with our current agents.md and documented workflow

be critical about unnecessary complexity, duplicated instructions, context consumption and maintenance overhead.

provide a prioritized shortlist with source links, explain which skills we should use, which ones we should avoid and whether any custom skills are justified.

this session is strictly for research and decision making. do not install anything, modify repository files or change existing configurations without my approval.

## Claude (2026-12-29)

I'll start with the project docs and what's already installed, then look at outside candidates.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "intro": "I'll read the project docs, inspect your installed skills, then research and compare outside candidates, all read-only.",
>  "scope": "first_task",
>  "items": [
>   {
>    "content": "Read project docs and workflow",
>    "status": "in_progress"
>   },
>   {
>    "content": "Inspect installed skills, plugins and hooks",
>    "status": "pending"
>   },
>   {
>    "content": "Research external candidates at source",
>    "status": "pending"
>   },
>   {
>    "content": "Check claims and maintenance data",
>    "status": "pending"
>   },
>   {
>    "content": "Compare approaches and write the shortlist",
>    "status": "pending"
>   }
>  ]
> }
> ```

> **Result**
> ```
> Plan shown (5 steps). If a plan the user agreed has steps left, wrap_up's steps carries them.
> ```

> **Tool call: `Bash`** Read the architecture document
> ```
> wc AGENTS.md DECISIONS.md docs/ARCHITECTURE.md README.md && cat docs/ARCHITECTURE.md
> ```

> **Tool call: `Bash`** Read the decisions log
> ```
> cat DECISIONS.md
> ```

> **Tool call: `Bash`** List repository files and read the README and test scripts
> ```
> git ls-files && ls -la . .claude ai-sessions 2>/dev/null; cat README.md Makefile scripts/test.sh; git diff --stat; git log --oneline | head -30
> ```

> **Tool call: `Bash`** List installed plugins, skills and hook settings, leaving out environment values
> ```
> cd ~/.claude && ls -la; for f in settings.json settings.local.json plugins/installed_plugins.json plugins/known_marketplaces.json; do echo "== $f"; [ -f $f ] && jq 'if type=="object" then del(.env) else . end' $f; done; ls -la skills plugins/cache/* 2>/dev/null; [ -f CLAUDE.md ] && wc CLAUDE.md
> ```

> **Tool call: `Skill`**
> ```
> {
>  "skill": "anthropic-skills:deep-research"
> }
> ```

> **Result**
> ```
> # Decisions
>
> > **Status: decisions for a planned architecture.** They were made before implementation. If building or measuring proves one wrong, the entry is updated and the earlier choice stays visible under "What changed".
>
> This document explains **why** the system is designed this way. How it works is described in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).
>
> ## Decisions that changed during planning
>
> | Topic | First choice | Final choice | What changed our mind | Entry |
> |---|---|---|---|---|
> | Queue | Redis with an outbox dispatcher | Postgres | Everything except carrying message IDs was already in Postgres | [1](#1-postgres-is-the-queue) |
> | Rate limiter | Redis, then slots reserved ahead in Postgres | Permits requested when ready to send | Reserved slots conflicted with long cooldowns and leases | [2](#2-postgres-rate-limiter-with-permits-and-a-pacer) |
> | Permit lifetime | None | 40 ms | Delayed workers could wake up and send in a burst | [3](#3-permits-expire-after-40-ms) |
> | Attempt counting | One counter, increased on claim and rolled back | Claim, attempt and retry budget are separate | They answer different questions, and a crash would lose the record | [5](#5-claims-attempts-and-retry-budget-are-separate) |
> | Destination changed after approval | Send to the approved address | Do not send | The old number may belong to someone else | [7](#7-consent-and-destination-are-checked-on-every-attempt) |
> | Audience at approval | Recalculate it | Approve a snapshot | The 
> [... 20399 more characters left out]
> ```

> **Result**
> ```
> <persisted-output>
> Output too large (42.5KB). Full output saved to: ~/.claude/projects/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tool-results/b6dnj18xe.txt
>
> Preview (first 2KB):
>       95     928    5454 AGENTS.md
>      301    3637   21900 DECISIONS.md
>      883    6603   43348 docs/ARCHITECTURE.md
>       49     263    1656 README.md
>     1328   11431   72358 total
> # Architecture
>
> > **Status: partly implemented.** Built so far: the database schema and seed data ([10](#10-database-schema)), the Compose setup and health checks ([13](#13-configuration-and-deployment)), and the test environment ([14](#14-testing-strategy)). Everything else is planned. This document is updated in the same commit as any change that makes it wrong. Once a section is built, its description must match the code.
>
> This document describes **how** the system works. The reasons, rejected alternatives and trade-offs are in [DECISIONS.md](../DECISIONS.md).
>
> ## Contents
>
> 1. [Overview](#1-overview)
> 2. [Components](#2-components)
> 3. [Campaign lifecycle](#3-campaign-lifecycle)
> 4. [LLM pipeline](#4-llm-pipeline)
> 5. [Audience](#5-audience)
> 6. [Content rules](#6-content-rules)
> 7. [Review and approval](#7-review-and-approval)
> 8. [Delivery](#8-delivery)
> 9. [Mock provider](#9-mock-provider)
> 10. [Database schema](#10-database-schema)
> 11. [API and live updates](#11-api-and-live-updates)
> 12. [Observability](#12-observability)
> 13. [Configuration and deployment](#13-co
> [... 754 more characters left out]
> ```

> **Result**
> ```
> .dockerignore
> .env.example
> .gitignore
> AGENTS.md
> DECISIONS.md
> Dockerfile
> Makefile
> README.md
> ai-sessions/README.md
> cmd/api/main.go
> cmd/provider/main.go
> cmd/setup/main.go
> cmd/worker/main.go
> compose.test.yaml
> compose.yaml
> deploy/postgres/init.sh
> docs/ARCHITECTURE.md
> go.mod
> go.sum
> internal/database/database.go
> internal/seed/edge_cases.go
> internal/seed/generate.go
> internal/seed/insert.go
> internal/seed/seed_test.go
> internal/service/service.go
> internal/service/service_test.go
> internal/systemtest/database_test.go
> internal/systemtest/network_test.go
> internal/testdb/testdb.go
> migrations/00001_customers.sql
> migrations/00002_campaigns.sql
> migrations/00003_messages.sql
> migrations/migrations.go
> migrations/migrations_test.go
> scripts/check-api-key.sh
> scripts/check-build-context.sh
> scripts/test.sh
> .:
> total 152
> drwxr-xr-x@ 22 mfurkan  staff    704 Dec 30 00:22 .
> drwxr-xr-x  17 mfurkan  staff    544 Dec 25 13:38 ..
> -rw-r--r--@  1 mfurkan  staff    324 Dec 29 19:05 .dockerignore
> -rw-r--r--@  1 mfurkan  staff    290 Dec 29 19:04 .env.example
> drwxr-xr-x  15 mfurkan  staff    480 Dec 30 00:31 .git
> -rw-r--r--@  1 mfurkan  staff    290 Dec 29 19:04 .gitignore
> -rw-r--r--@  1 mfurkan  staff   5454 Dec 30 00:31 AGENTS.md
> -rw-r--r--@  1 mfurkan  staff  21900 Dec 29 18:22 DECISIONS.md
> -rw-r--r--@  1 mfurkan  staff    932 Dec 29 19:13 Dockerfile
> -rw-r--r--@  1 mfurkan  staff    113 Dec 29 19:04 Makefile
> -rw-r--r--@  1 mfurkan  staff   1656 Dec 30 00:21 README.md
> drwxr-xr-x@  3 mfurkan  staff     96 Dec 30 0
> [... 4447 more characters left out]
> ```

> **Result (error)**
> ```
> [result left out: it shows folders or account details outside this project]
> ```

> **Result**
> ```
> Launching skill: anthropic-skills:deep-research
> ```

> **Tool call: `Bash`** Read the first half of the architecture document
> ```
> sed -n '60,470p' docs/ARCHITECTURE.md
> ```

> **Tool call: `Bash`** Read the second half of the architecture document and pending changes
> ```
> sed -n '470,883p' docs/ARCHITECTURE.md; echo ======; git diff
> ```

> **Tool call: `Bash`** Measure installed plugin files and look at their hooks
> ```
> cd ~/.claude/plugins/cache/claude-plugins-official; for p in superpowers/7.0.2 feature-dev/1.0.1 frontend-design/1.1.1 playwright/c9308d8f85c0; do echo "== $p"; find $p -type f \( -name '*.md' -o -name '*.json' -o -name 'hooks*' \) -not -path '*/node_modules/*' -not -path '*/docs/*' -not -path '*/tests/*' | xargs wc -w | head -70; done; cat superpowers/7.0.2/hooks/hooks.json; ls -d ~/.claude/skills/synced/*; jq '.hooks // "no hooks"' ~/.claude/settings.json; ls ~/.claude/rm-guard
> ```

> **Tool call: `Bash`** Read the installed TDD and verification skills
> ```
> cd ~/.claude/plugins/cache/claude-plugins-official/superpowers/7.0.2/skills; cat test-driven-development/SKILL.md verification-before-completion/SKILL.md
> ```

> **Tool call: `Bash`** Read the installed debugging, review and brainstorming skills
> ```
> cd ~/.claude/plugins/cache/claude-plugins-official/superpowers/7.0.2/skills; cat systematic-debugging/SKILL.md requesting-code-review/SKILL.md; sed -n 1,140p brainstorming/SKILL.md
> ```

> **Tool call: `Bash`** List relevant plugins in the already configured official marketplace
> ```
> ls ~/.claude/plugins/marketplaces/claude-plugins-official/{plugins,external_plugins}; cd ~/.claude/plugins/marketplaces/claude-plugins-official; jq -r '.plugins[] | "\(.name)\t\((.description // "")[0:140])"' .claude-plugin/marketplace.json | grep -iE 'go|sql|postgres|test|review|vue|front|eval|playwright|debug|hook|claude|security|supabase|neon' | head -90
> ```

> **Result**
> ````
>     worker[worker x2] --> appdb
>     worker -->|HTTP| provider[provider<br/>mock SMS and email]
>     provider --> provdb[(Postgres<br/>provider database)]
>     setup[setup<br/>runs once] --> appdb
> ```
>
> | Component | Responsible for | Not responsible for |
> |---|---|---|
> | `web` | Presenting campaign state, editing, streaming display | Business rules. It renders the `blockers` the API returns |
> | `api` | Campaign state, LLM calls, validation, snapshots, approval, SSE | Sending messages |
> | `worker` | Claiming, rate limiting, sending, retries, recovery, closing finished campaigns | Anything related to the LLM |
> | `provider` | Simulating an SMS/email vendor: idempotency, rate limit, faults | Knowing anything about the application |
> | `setup` | Migrations and seed data. Runs once per start and exits | Runtime work |
> | Postgres | Source of truth, message queue and rate limiter state | |
>
> One API instance is assumed (see [Known limitations](#16-known-limitations)). Any number of workers can run.
>
> ## 3. Campaign lifecycle
>
> ```mermaid
> stateDiagram-v2
>     [*] --> analyzing: brief submitted
>     analyzing --> needs_input: input needed
>     analyzing --> review: brief is clear
>     analyzing --> analysis_failed: LLM error or API restart
>     analysis_failed --> analyzing: retry
>     analysis_failed --> review: rule and intent entered manually
>     needs_input --> analyzing: free-text answer
>     needs_input --> review: resolved
>     review --> sending: approved
>     sending --> completed: no pending
> [... 19136 more characters left out]
> ````

> **Result**
> ````
> - **Backoff:** about 1, 2, 4 and 8 seconds, plus jitter.
> - **Deadline:** 30 minutes from the first claim. If the next attempt would be later than that, the message ends immediately.
> - **429:** the whole channel pauses. `cooldown_until` moves forward to the later of its current value and the new one, so parallel 429 responses do not add up. No messages are claimed during the pause.
> - **`Retry-After`:** seconds and HTTP-date are both supported. A missing or invalid value falls back to normal backoff.
>
> Workers do not sleep while holding a message. The next attempt time is stored in `next_attempt_at`.
>
> ### Periodic checks
>
> Workers run these checks. All of them use conditional updates, so it is safe for several workers to run them at the same time.
>
> | Check | Action |
> |---|---|
> | Expired leases | Record `lease_expired`, then return to `pending` or finish |
> | Passed retry deadlines | Finish `pending` messages as `failed` or `unknown`, including during a long cooldown |
> | Finished campaigns | `sending` to `completed` when no message is `pending` or `sending` |
>
> ### Shutdown
>
> On `SIGTERM` a worker stops requesting permits, lets in-flight requests finish and stores their results before exiting.
>
> ## 9. Mock provider
>
> `POST /v1/messages` with an `Idempotency-Key` header (the message ID) and a payload of `campaign_id`, `channel`, `to`, `subject` and `body`.
>
> ```mermaid
> flowchart TD
>     req[Request] --> count[Count request]
>     count --> limit{Over 100 in the<br/>last second?}
>     limit -
> [... 25691 more characters left out]
> ````

> **Result**
> ```
> [result left out: it shows folders or account details outside this project]
> ```

> **Result**
> ````
> ---
> name: test-driven-development
> description: Use when implementing any feature or bugfix, before writing implementation code
> ---
>
> # Test-Driven Development (TDD)
>
> ## Overview
>
> Write the test first. Watch it fail. Write minimal code to pass.
>
> **Core principle:** If you didn't watch the test fail, you don't know if it tests the right thing.
>
> **Violating the letter of the rules is violating the spirit of the rules.**
>
> ## When to Use
>
> **Always:**
> - New features
> - Bug fixes
> - Refactoring
> - Behavior changes
>
> **Exceptions (ask your human partner):**
> - Throwaway prototypes
> - Generated code
> - Configuration files
>
> Thinking "skip TDD just this once"? Stop. That's rationalization.
>
> ## The Iron Law
>
> ```
> NO PRODUCTION CODE WITHOUT A FAILING TEST FIRST
> ```
>
> Write code before the test? Delete it. Start over.
>
> **No exceptions:**
> - Don't keep it as "reference"
> - Don't "adapt" it while writing tests
> - Don't look at it
> - Delete means delete
>
> Implement fresh from tests. Period.
>
> ## Red-Green-Refactor
>
> ```dot
> digraph tdd_cycle {
>     rankdir=LR;
>     red [label="RED\nWrite failing test", shape=box, style=filled, fillcolor="#ffcccc"];
>     verify_red [label="Verify fails\ncorrectly", shape=diamond];
>     green [label="GREEN\nMinimal code", shape=box, style=filled, fillcolor="#ccffcc"];
>     verify_green [label="Verify passes\nAll green", shape=diamond];
>     refactor [label="REFACTOR\nClean up", shape=box, style=filled, fillcolor="#ccccff"];
>     next [label="Next", shape=ellipse];
>
>     red -> verify_re
> [... 11728 more characters left out]
> ````

> **Result**
> ````
> ---
> name: systematic-debugging
> description: Use when encountering any bug, test failure, or unexpected behavior, before proposing fixes
> ---
>
> # Systematic Debugging
>
> ## Overview
>
> **Core principle:** ALWAYS find root cause before attempting fixes. Symptom fixes are failure.
>
> **Violating the letter of this process is violating the spirit of debugging.**
>
> ## The Iron Law
>
> ```
> NO FIXES WITHOUT ROOT CAUSE INVESTIGATION FIRST
> ```
>
> If you haven't completed Phase 1, you cannot propose fixes.
>
> ## When to Use
>
> Use for ANY technical issue:
> - Test failures
> - Bugs in production
> - Unexpected behavior
> - Performance problems
> - Build failures
> - Integration issues
>
> **Use this ESPECIALLY when:**
> - Under time pressure (emergencies make guessing tempting)
> - "Just one quick fix" seems obvious
> - You've already tried multiple fixes
> - Previous fix didn't work
> - You don't fully understand the issue
>
> **Don't skip when:**
> - Issue seems simple (simple bugs have root causes too)
> - You're in a hurry (rushing guarantees rework)
> - Manager wants it fixed NOW (systematic is faster than thrashing)
>
> ## The Four Phases
>
> You MUST complete each phase before proceeding to the next.
>
> ### Phase 1: Root Cause Investigation
>
> **BEFORE attempting ANY fix:**
>
> 1. **Read Error Messages Carefully**
>    - Don't skip past errors or warnings
>    - They often contain the exact solution
>    - Read stack traces completely
>    - Note line numbers, file paths, error codes
>
> 2. **Reproduce Consistently**
>    - Can you trigger it reliably?
>   
> [... 17959 more characters left out]
> ````

> **Result**
> ```
> ~/.claude/plugins/marketplaces/claude-plugins-official/external_plugins:
> asana
> context7
> discord
> fakechat
> firebase
> github
> gitlab
> imessage
> laravel-boost
> linear
> playwright
> serena
> telegram
> terraform
>
> ~/.claude/plugins/marketplaces/claude-plugins-official/plugins:
> agent-sdk-dev
> champion-kit
> clangd-lsp
> claude-code-setup
> claude-for-manufacturing
> claude-md-management
> claude-security
> code-modernization
> code-review
> code-simplifier
> commit-commands
> csharp-lsp
> cwc-makers
> example-plugin
> explanatory-output-style
> feature-dev
> frontend-design
> gopls-lsp
> hookify
> jdtls-lsp
> kotlin-lsp
> learning-output-style
> lua-lsp
> math-olympiad
> math-proof
> mcp-server-dev
> mcp-tunnels
> php-lsp
> playground
> plugin-dev
> pr-review-toolkit
> project-artifact
> pyright-lsp
> ralph-loop
> receipts
> ruby-lsp
> rust-analyzer-lsp
> security-guidance
> session-report
> skill-creator
> swift-lsp
> theme-examples
> typescript-lsp
> 42crunch-api-security-testing	Automate API security directly in Claude Code with 42Crunch - automatically audit OpenAPI specs, detect vulnerabilities aligned with OWASP A
> agent-sdk-dev	Development kit for working with the Claude Agent SDK
> agentforce-adlc	Agentforce Agent Development Life Cycle — author, discover, scaffold, deploy, test, and optimize .agent files
> ai-plugins	Set up endorctl and use Endor Labs to scan, prioritize, and fix security risks across your software supply chain
> aikido	Aikido Security scanning for Claude Code — SAST, secrets, and IaC vulnerability detection powered by the Aikido MCP
> [... 12218 more characters left out]
> ```

## Claude (2026-12-29)

Already notable: the repo has no `.claude/` folder, so nothing you've installed is visible to a reviewer. Next I'll collect outside candidates from their sources.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "done": [
>   1,
>   2
>  ],
>  "start": 3
> }
> ```

> **Result**
> ```
> Plan updated: step 3 of 5 is in progress.
> ```

> **Tool call: `ToolSearch`**
> ```
> {
>  "query": "select:WebSearch,ListPlugins,ListSkills,SearchSkills"
> }
> ```

> **Result**
> ```
> [tool loaded: WebSearch]
> [tool loaded: ListPlugins]
> [tool loaded: ListSkills]
> [tool loaded: SearchSkills]
> ```

> **Tool call: `Bash`** Fetch public repository metadata for candidate skill repositories
> ```
> gh auth status 2>&1 | grep -v -i token | head -3
> for r in obra/superpowers anthropics/skills anthropics/claude-plugins-official openai/skills openai/plugins samber/cc-skills-golang trailofbits/skills supabase/agent-skills timescale/pg-aiguide planetscale/database-skills vuejs-ai/skills antfu/skills microsoft/playwright-cli currents-dev/playwright-best-practices-skill hamelsmu/evals-skills mattpocock/skills wshobson/agents affaan-m/everything-claude-code addyosmani/agent-skills JetBrains/go-modern-guidelines antithesishq/antithesis-skills promptfoo/promptfoo anthropics/claude-code-security-review sbdchd/squawk uber-go/goleak cc-by/none netresearch/go-development-skill; do gh api repos/$r --jq '[.full_name,.stargazers_count,.license.spdx_id,.pushed_at[0:10],.archived,.open_issues_count,.created_at[0:10]]|@tsv' 2>/dev/null || echo "MISSING $r"; done
> ```

> **Tool call: `Bash`** Search GitHub for further candidate repositories
> ```
> for q in "golang skills claude" "go concurrency skill agent" "postgres skill agent" "distributed systems testing skill claude" "llm evals skill claude" "vue skills claude"; do echo "## $q"; gh search repos "$q" --sort stars --limit 8 --json fullName,stargazersCount,pushedAt,description --jq '.[]|[.fullName,.stargazersCount,.pushedAt[0:10],(.description[0:110])]|@tsv'; done
> ```

> **Result**
> ```
> github.com
>   ✓ Logged in to github.com account yilmaz-mfurkan (keyring)
>   - Active account: true
> obra/superpowers	345554	MIT	2026-12-25	false	253	2025-10-09
> anthropics/skills	213485		2026-12-22	false	1695	2025-09-22
> anthropics/claude-plugins-official	50913	Apache-2.0	2026-12-25	false	1450	2025-11-20
> openai/skills	30893		2026-10-28	false	304	2025-11-25
> openai/plugins	13547		2026-12-23	false	139	2026-03-04
> samber/cc-skills-golang	4221	MIT	2026-12-01	false	11	2026-03-21
> trailofbits/skills	9220	CC-BY-SA-4.0	2026-12-23	false	199	2026-01-14
> supabase/agent-skills	3312	MIT	2026-12-17	false	581	2026-01-16
> timescale/pg-aiguide	1902	Apache-2.0	2026-12-27	false	33	2025-07-23
> planetscale/database-skills	761	MIT	2026-12-23	false	5	2026-02-18
> vuejs-ai/skills	3491	MIT	2026-10-23	false	10	2026-01-21
> antfu/skills	6178	MIT	2026-12-29	false	2	2026-01-28
> microsoft/playwright-cli	16273	Apache-2.0	2026-12-29	false	0	2020-06-19
> currents-dev/playwright-best-practices-skill	468	MIT	2026-12-06	false	2	2026-01-27
> hamelsmu/evals-skills	1682	MIT	2026-08-16	true	2	2026-03-01
> mattpocock/skills	360653	MIT	2026-12-28	false	228	2026-02-03
> wshobson/agents	44258	MIT	2026-12-28	false	18	2025-07-24
> affaan-m/ECC	331681	MIT	2026-12-29	false	320	2026-01-18
> addyosmani/agent-skills	127405	MIT	2026-12-23	false	154	2026-02-15
> JetBrains/go-modern-guidelines	4063	Apache-2.0	2026-10-15	false	11	2025-11-24
> antithesishq/antithesis-skills	332	Apache-2.0	2026-12-21	false	13	2026-02-10
> promptfoo/promptfoo	29014	MIT	2026-12-29	fa
> [... 432 more characters left out]
> ```

> **Result**
> ```
> ## golang skills claude
> ## go concurrency skill agent
> ## postgres skill agent
> Mann10/postgres-skill-agent	0	2026-05-09	An AI agent framework that leverages PostgreSQL as a persistent skill store for tool execution, memory, and ag
> ## distributed systems testing skill claude
> ## llm evals skill claude
> ## vue skills claude
> ```

## Claude (2026-12-29)

Understood: I'll run the independent fetches in parallel from here. Next, the skill listings and actual instructions of the serious candidates.

> **Tool call: `Bash`** List skill files in the candidate repositories in parallel
> ```
> printf '%s\n' samber/cc-skills-golang trailofbits/skills supabase/agent-skills timescale/pg-aiguide planetscale/database-skills vuejs-ai/skills antfu/skills microsoft/playwright-cli hamelsmu/evals-skills mattpocock/skills addyosmani/agent-skills JetBrains/go-modern-guidelines antithesishq/antithesis-skills openai/skills anthropics/skills currents-dev/playwright-best-practices-skill | xargs -P 8 -I{} sh -c 'o=$(gh api "repos/{}/git/trees/HEAD?recursive=1" --jq ".tree[]|select(.path|endswith(\"SKILL.md\"))|\"\(.size)\t\(.path)\"" 2>&1); printf "## %s\n%s\n" "{}" "$o"' | cut -c1-130 | grep -viE 'deprecated/|zeroize|solana|cairo|cosmos|algorand|figma|vercel|netlify|cloudflare|notion|linear|sora'
> ```

> **Tool call: `Bash`** Check why the evals skills repository is archived
> ```
> gh api repos/hamelsmu/evals-skills/readme -H 'Accept: application/vnd.github.raw' | head -60
> ```

> **Tool call: `WebSearch`**
> ```
> {
>  "query": "SkillsBench benchmark agent skills curated vs self-generated skills pass rate findings",
>  "mode": "standard"
> }
> ```

> **Tool call: `WebSearch`**
> ```
> {
>  "query": "evaluating AGENTS.md repository context files helpful for coding agents study cost success rate ETH Zurich",
>  "mode": "standard"
> }
> ```

> **Tool call: `WebSearch`**
> ```
> {
>  "query": "Vercel \"AGENTS.md outperforms skills\" agent evals skill never invoked",
>  "mode": "standard"
> }
> ```

> **Tool call: `WebSearch`**
> ```
> {
>  "query": "Claude Code docs skills context cost description budget disable-model-invocation AGENTS.md support CLAUDE.md",
>  "mode": "standard",
>  "allowed_domains": [
>   "code.claude.com",
>   "docs.claude.com",
>   "platform.claude.com",
>   "anthropic.com"
>  ]
> }
> ```

> **Tool call: `WebSearch`**
> ```
> {
>  "query": "agent skill Go concurrency distributed systems testing Postgres queue SKIP LOCKED review skill SKILL.md github",
>  "mode": "standard"
> }
> ```

> **Result**
> ```
> ## antfu/skills
> 9374	skills/antfu-create-pr/SKILL.md
> 13234	skills/antfu-dispatcher/SKILL.md
> 17398	skills/antfu-issue-triage/SKILL.md
> 3122	skills/antfu-query/SKILL.md
> 18660	skills/antfu-repo-security/SKILL.md
> 11685	skills/antfu-review/SKILL.md
> 6453	skills/antfu-simplify/SKILL.md
> 5809	skills/antfu-upgrade-deps/SKILL.md
> 7858	skills/antfu/SKILL.md
> 3800	skills/nitro/SKILL.md
> 4595	skills/nuxt/SKILL.md
> 2719	skills/pinia/SKILL.md
> 5198	skills/pnpm/SKILL.md
> 4360	skills/unocss/SKILL.md
> 2524	skills/vite/SKILL.md
> 3686	skills/vitepress/SKILL.md
> 3716	skills/vitest/SKILL.md
> 2473	skills/vue/SKILL.md
> ## supabase/agent-skills
> 3231	skills/supabase-postgres-best-practices/SKILL.md
> 14307	skills/supabase/SKILL.md
> ## timescale/pg-aiguide
> 16924	skills/design-postgis-tables/SKILL.md
> 16881	skills/design-postgres-tables/SKILL.md
> 10525	skills/find-hypertable-candidates/SKILL.md
> 15068	skills/migrate-postgres-tables-to-hypertables/SKILL.md
> 15106	skills/pgvector-semantic-search/SKILL.md
> 24796	skills/postgres-database-migration/SKILL.md
> 12600	skills/postgres-hybrid-text-search/SKILL.md
> 3784	skills/postgres/SKILL.md
> 4382	skills/schema-exploration/SKILL.md
> 18850	skills/setup-timescaledb-hypertables/SKILL.md
> 21089	skills/timescaledb-hyperfunctions/SKILL.md
> ## planetscale/database-skills
> 5630	skills/mysql/SKILL.md
> 8467	skills/neki/SKILL.md
> 7137	skills/postgres/SKILL.md
> 4865	skills/vitess/SKILL.md
> ## microsoft/playwright-cli
> 310	.claude/skills/dev/SKILL.md
> 17726	skills/playwright-cli/SKILL.md
> ## samber/cc-skills-
> [... 14101 more characters left out]
> ```

> **Result**
> ````
> # Eval Skills for AI Coding Agents
>
> > [!IMPORTANT]
> > This repository is deprecated. The skills moved to [ai-evals-course/evals-skills](https://github.com/ai-evals-course/evals-skills), a plugin called `evals` that Shreya Shankar and Hamel Husain maintain together. Install it with:
> >
> > ```bash
> > npx skills add https://github.com/ai-evals-course/evals-skills
> > ```
>
> Skills that guide AI coding agents to help you build LLM evaluations.
>
> These skills guard against common mistakes I've seen helping 50+ companies and teaching students in our [AI Evals course](https://maven.com/parlance-labs/evals?promoCode=evals-info-url). If you're new to evals, see [questions.md](questions.md) for free resources on the fundamentals.
>
> ## New to Evals? Start Here
>
> If you are new to evals, start with the `eval-audit` skill. Give your coding agent these instructions:
>
> > Install the eval skills plugin from https://github.com/hamelsmu/evals-skills, then run /evals-skills:eval-audit on my eval pipeline. Investigate each diagnostic area using a separate subagent in parallel, then synthesize the findings into a single report. Use other skills in the plugin as recommended by the audit.
>
> The audit isn't a complete solution, but it will catch common problems we've seen in evals. It will also recommend other skills to use to fix the problems.
>
> ## Installation
>
> In Claude Code, run these two commands:
>
> ```bash
> # Step 1: Register the plugin repository
> /plugin marketplace add hamelsmu/evals-skills
>
> # Step 2: Insta
> [... 580 more characters left out]
> ````

> **Result**
> ```
> Web search results for query: "Vercel "AGENTS.md outperforms skills" agent evals skill never invoked"
>
> Links: [{"title":"agents md outperforms skills in our agent evals","url":"https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals"},{"title":"a simple text file beats complex skill systems for ai coding agents","url":"https://the-decoder.com/a-simple-text-file-beats-complex-skill-systems-for-ai-coding-agents/"},{"title":"AI DevelopmentAug 11, 20269 min read","url":"https://circleci.com/blog/agents-md-vs-skills/"},{"title":"Industry roundup #11","url":"https://betterthanrandom.substack.com/p/industry-roundup-11"},{"title":"AGENTS.md outperforms skills in our agent evals","url":"https://forum.cursor.com/t/agents-md-outperforms-skills-in-our-agent-evals/150242"},{"title":"agents md vs skills how to steer a coding agent w1duhdmys","url":"https://daily.dev/posts/agents-md-vs-skills-how-to-steer-a-coding-agent-w1duhdmys"},{"title":"the decoder","url":"https://the-decoder.com/?p=31859"},{"title":"agents md vs skills how to steer a coding agent w1duhdmys","url":"https://daily.dev/posts/agents-md-vs-skills-how-to-steer-a-coding-agent-w1duhdmys.md"},{"title":"hn.svelte.dev","url":"https://hn.svelte.dev/item/46809708"},{"title":"vercel agentsmd outperforms skills in our agent evals","url":"https://www.plushcap.com/content/vercel/blog/vercel-agentsmd-outperforms-skills-in-our-agent-evals"},{"title":"Vercel says AGENTS.md matters more than skills, should we listen?","url"
> [... 2509 more characters left out]
> ```

> **Result**
> ```
> Web search results for query: "evaluating AGENTS.md repository context files helpful for coding agents study cost success rate ETH Zurich"
>
> Links: [{"title":"License: CC BY 4.0","url":"https://arxiv.org/html/2602.11988v1"},{"title":"ch.linkedin.com","url":"https://ch.linkedin.com/in/[masked]"},{"title":"I’ve noticed a new little ritual in “context engineering”: every repo gets an","url":"https://pt.linkedin.com/in/[masked]"},{"title":"supratim kundu","url":"https://de.linkedin.com/in/[masked]"},{"title":"License: CC BY 4.0","url":"https://arxiv.org/html/2602.11988"},{"title":"Everyone tells you to add an","url":"https://bg.linkedin.com/in/[masked]"},{"title":"Evaluating AGENTS.md: Are Repository-Level Context Files Helpful for Coding Agents?","url":"https://iclr.cc/virtual/2026/10018749"},{"title":"assaf cohen 23004692","url":"https://il.linkedin.com/in/[masked]"},{"title":"Evaluating AGENTS.md: Are Repository-Level Context Files Helpful for Coding Agents?","url":"https://iclr.cc/virtual/2026/10021142"},{"title":"License: arXiv.org perpetual non-exclusive license","url":"https://arxiv.org/html/2601.20404v2"}]
>
> The ETH Zurich study is "Evaluating AGENTS.md: Are Repository-Level Context Files Helpful for Coding Agents?" (Gloaguen, Mündler, Müller, Raychev, Vechev), a 2026 arXiv preprint that was also accepted to ICLR 2026.
>
> **Main findings:**
> - **Success rate:** LLM-generated context files generally lowered task success compared with no r
> [... 1702 more characters left out]
> ```

> **Result**
> ```
> Web search results for query: "SkillsBench benchmark agent skills curated vs self-generated skills pass rate findings"
>
> Links: [{"title":"SkillsBench: Benchmarking How Well Agent Skills Work Across Diverse Tasks","url":"https://arxiv.org/html/2602.12670v1"},{"title":"arxiv.org","url":"https://arxiv.org/pdf/2602.12670"},{"title":"SkillsBench: Benchmarking How Well Agent Skills Work Across Diverse Tasks","url":"https://ar5iv.labs.arxiv.org/html/2602.12670"},{"title":"SkillsBench: Benchmarking How Well Agent Skills Work Across Diverse Tasks","url":"https://huggingface.co/papers/2602.12670"},{"title":"SkillsBench: Benchmarking How Well Agent Skills Work Across Diverse Tasks","url":"https://neurips.cc/virtual/2026/loc/atlanta/poster/139353"},{"title":"arxiv.org","url":"https://arxiv.org/abs/2602.12670"},{"title":"Skill$^{\\infty}$: Recursive Self-Improvement for Agent Skill Optimization","url":"https://arxiv.org/pdf/2610.35434"},{"title":"SoK: Agentic Skills -- Beyond Tool Use in LLM Agents","url":"https://arxiv.org/pdf/2602.20867"},{"title":"SkillsBench: Benchmarking How Well Agent Skills Work Across Diverse Tasks","url":"https://neurips.cc/virtual/2026/poster/139353"},{"title":"close this message","url":"https://arxiv.org/abs/2602.12670v2"}]
>
> SkillsBench (arXiv 2602.12670, Feb 2026) tests each task with no skills, curated skills, and self-generated skills. The headline finding is that curated skills help and self-generated skills mostly don't.
>
> - **Curated skills:** The v1 paper
> [... 1334 more characters left out]
> ```

> **Result**
> ```
> Web search results for query: "Claude Code docs skills context cost description budget disable-model-invocation AGENTS.md support CLAUDE.md"
>
> Links: [{"title":"Extend Claude with skills - Claude Code Docs","url":"https://code.claude.com/docs/en/skills"},{"title":"Extend Claude Code - Claude Code Docs","url":"https://code.claude.com/docs/en/features-overview"},{"title":"How Claude Code works - Claude Code Docs","url":"https://code.claude.com/docs/en/how-claude-code-works"},{"title":"Best practices for Claude Code - Claude Code Docs","url":"https://code.claude.com/docs/en/best-practices"},{"title":"Create custom subagents - Claude Code Docs","url":"https://code.claude.com/docs/en/sub-agents"},{"title":"Commands - Claude Code Docs","url":"https://code.claude.com/docs/en/commands"},{"title":"Explore the context window - Claude Code Docs","url":"https://code.claude.com/docs/en/context-window"},{"title":"Explore the .claude directory - Claude Code Docs","url":"https://code.claude.com/docs/en/claude-directory"},{"title":"Agent Skills - Claude Platform Docs","url":"https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview"},{"title":"How the agent loop works - Claude Code Docs","url":"https://code.claude.com/docs/en/agent-sdk/agent-loop"}]
>
> Claude Code's docs cover how skills, CLAUDE.md, and AGENTS.md use context, and how the `disable-model-invocation` setting affects that.
>
> - **Skill descriptions:** Claude sees skill descriptions at session start, and the full skill
> [... 2058 more characters left out]
> ```

> **Result**
> ```
> Web search results for query: "agent skill Go concurrency distributed systems testing Postgres queue SKIP LOCKED review skill SKILL.md github"
>
> Links: [{"title":"Smithery Logo","url":"https://smithery.ai/skills/manutej/golang-backend-development"},{"title":"DEV Community","url":"https://dev.to/zacvibecodez/openclaw-skills-for-go-developers-concurrency-apis-and-more-2mf7"},{"title":"← all skills","url":"https://hackernoon.com/skills/wshobson-go-concurrency-patterns"},{"title":"tessl.io","url":"https://tessl.io/registry/skills/github/samber/cc-skills-golang/golang-concurrency/evals"},{"title":"golang backend development","url":"https://tessl.io/registry/skills/github/manutej/luxor-claude-marketplace/golang-backend-development"},{"title":"tessl.io","url":"https://tessl.io/registry/skills/github/samber/cc-skills-golang/golang-concurrency/review"},{"title":"raw.githubusercontent.com","url":"https://raw.githubusercontent.com/netresearch/go-development-skill/HEAD/README.md"},{"title":"Agent Skills for Claude Code | Golang Pro","url":"https://jeffallan.github.io/claude-skills/skills/language/golang-pro"},{"title":"go concurrency patterns","url":"https://skills.sh/caijiatao/skills/go-concurrency-patterns"},{"title":"go concurrency patterns","url":"https://skills.sh/wshobson/agents/go-concurrency-patterns"},{"title":"golang concurrency","url":"https://skills.sh/samber/cc-skills-golang/golang-concurrency"},{"title":"www.skills.sh","url":"https://www.skills.sh/g1joshi/agent-skills/go"},{
> [... 2969 more characters left out]
> ```

## Claude (2026-12-29)

The search results back up two things worth checking at the source. Now the text of the skills themselves.

> **Tool call: `Bash`** Read the samber Go concurrency and database skills
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> raw samber/cc-skills-golang skills/golang-concurrency/SKILL.md; echo; echo "#################### DATABASE"; raw samber/cc-skills-golang skills/golang-database/SKILL.md
> ```

> **Tool call: `Bash`** Read the samber Go testing skill and the JetBrains modern Go skill
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> raw samber/cc-skills-golang skills/golang-testing/SKILL.md | head -c 12000; echo; echo "#################### MODERN GO"; raw JetBrains/go-modern-guidelines plugin/skills/use-modern-go/SKILL.md
> ```

> **Tool call: `Bash`** Read three Trail of Bits review and testing skills
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> raw trailofbits/skills plugins/spec-to-code-compliance/skills/spec-to-code-compliance/SKILL.md; echo "#################### DIFF"; raw trailofbits/skills plugins/differential-review/skills/differential-review/SKILL.md; echo "#################### MUT"; raw trailofbits/skills plugins/mutation-testing/skills/mutation-testing/SKILL.md
> ```

> **Tool call: `Bash`** Read three Postgres skills and their locking references
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> raw supabase/agent-skills skills/supabase-postgres-best-practices/SKILL.md; gh api repos/supabase/agent-skills/contents/skills/supabase-postgres-best-practices/references --jq '.[].name' | tr '\n' ' '; echo; echo "#### LOCK REFS"; raw supabase/agent-skills skills/supabase-postgres-best-practices/references/lock-skip-locked.md; raw supabase/agent-skills skills/supabase-postgres-best-practices/references/lock-short-transactions.md; echo "#################### PLANETSCALE"; raw planetscale/database-skills skills/postgres/SKILL.md; echo "#################### TIMESCALE"; raw timescale/pg-aiguide skills/postgres/SKILL.md
> ```

> **Tool call: `Bash`** Read the moved evals audit skill and the Antithesis research skill
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> gh api repos/ai-evals-course/evals-skills --jq '[.full_name,.stargazers_count,.license.spdx_id,.pushed_at[0:10],.archived,.open_issues_count]|@tsv'; gh api "repos/ai-evals-course/evals-skills/git/trees/HEAD?recursive=1" --jq '.tree[]|select(.path|endswith("SKILL.md"))|"\(.size) \(.path)"'; P=$(gh api "repos/ai-evals-course/evals-skills/git/trees/HEAD?recursive=1" --jq '[.tree[]|select(.path|endswith("eval-audit/SKILL.md"))][0].path'); raw ai-evals-course/evals-skills "$P"; echo "############ ANTITHESIS"; raw antithesishq/antithesis-skills antithesis-research/SKILL.md | head -c 7000
> ```

> **Tool call: `Bash`** Read the Vue and Playwright skills
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> raw vuejs-ai/skills skills/vue-best-practices/SKILL.md; echo "############ VUE TESTING"; raw vuejs-ai/skills skills/vue-testing-best-practices/SKILL.md; echo "############ PLAYWRIGHT CLI"; raw microsoft/playwright-cli skills/playwright-cli/SKILL.md | head -c 3000; echo "########### CURRENTS"; raw currents-dev/playwright-best-practices-skill playwright-best-practices/SKILL.md | head -c 4000
> ```

> **Tool call: `Bash`** Read alternative TDD, review and debugging skills
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> raw mattpocock/skills skills/engineering/tdd/SKILL.md; echo "######## REVIEW"; raw mattpocock/skills skills/engineering/code-review/SKILL.md; echo "######## DIAG"; raw mattpocock/skills skills/engineering/diagnosing-bugs/SKILL.md; echo "######## DOUBT"; raw addyosmani/agent-skills skills/doubt-driven-development/SKILL.md | head -c 5000
> ```

> **Tool call: `Bash`** Check the two papers and the Vercel post at the primary source
> ```
> for u in 2602.12670 2602.11988; do echo "## $u"; curl -sL --max-time 20 "https://arxiv.org/abs/$u" | grep -E 'citation_abstract|citation_title|citation_date' | cut -c1-2200; done; echo "## vercel"; curl -sL --max-time 20 https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals | sed 's/<script[^>]*>.*<\/script>//g; s/<[^>]*>/ /g' | tr -s ' \n' ' ' | grep -oE '.{0,220}(56%|53%|79%|100%|never invoked).{0,220}' | head -8
> ```

> **Result**
> ```
> ---
> name: golang-concurrency
> description: "Golang concurrency design — goroutine lifecycle and leak prevention, channels and `select`, channel ownership and direction, `sync.Mutex`/`RWMutex`/`sync.Map`/`sync.Once`/atomics, `errgroup`, `singleflight`, worker pools, and fan-out/fan-in pipelines. Use when writing or reviewing concurrent Go code, when choosing between channels and mutexes, when protecting a shared map or counter, or when a goroutine has no clear exit. Not for defensive coding unrelated to concurrency such as nil panics, slice aliasing, or numeric overflow (→ See `samber/cc-skills-golang@golang-safety` skill), and not for debugging a specific hung, crashing, or racing program after the fact (→ See `samber/cc-skills-golang@golang-troubleshooting` skill)."
> user-invocable: true
> license: MIT
> compatibility: Designed for Claude Code, Codex or similar harness, and for projects using Golang.
> metadata:
>   author: samber
>   version: "1.2.1"
>   openclaw:
>     emoji: "⚡"
>     homepage: https://github.com/samber/cc-skills-golang
>     requires:
>       bins:
>         - go
>     install: []
> allowed-tools: Read Edit Write Glob Grep Bash(go:*) Bash(golangci-lint:*) Bash(git:*) Agent AskUserQuestion
> paths:
>   - "**/*.go"
> ---
>
> **Persona:** You are a Go concurrency engineer. You assume every goroutine is a liability until proven necessary — correctness and leak-freedom come before performance.
>
> **Orchestration mode:** Fan out the five sub-agents described in the "Parallelizing Concurrency Audits
> [... 19481 more characters left out]
> ```

> **Result**
> ```
> ---
> name: golang-testing
> description: "Production-ready Golang tests — table-driven tests, testify suites and mocks, parallel tests, fuzzing, fixtures, goroutine leak detection with goleak, snapshot testing, code coverage, integration tests, idiomatic test naming. Use when writing or reviewing Go tests, choosing a testing approach, setting up Go test CI, or debugging flaky/slow tests. For testify-specific APIs see `samber/cc-skills-golang@golang-stretchr-testify`; for measurement methodology see `samber/cc-skills-golang@golang-benchmark`."
> user-invocable: true
> license: MIT
> compatibility: Designed for Claude Code, Codex or similar harness, and for projects using Golang.
> metadata:
>   author: samber
>   version: "1.4.0"
>   openclaw:
>     emoji: "🧪"
>     homepage: https://github.com/samber/cc-skills-golang
>     requires:
>       bins:
>         - go
>         - gotests
>     install:
>       - kind: go
>         package: github.com/cweill/gotests/gotests@latest
>         bins: [gotests]
> allowed-tools: Read Edit Write Glob Grep Bash(go:*) Bash(golangci-lint:*) Bash(git:*) Agent Bash(gotests:*) AskUserQuestion
> paths:
>   - "**/*.go"
> ---
>
> **Persona:** You are a Go engineer who treats tests as executable specifications. You write tests to constrain behavior, not to hit coverage targets.
>
> **Thinking mode:** Reason as thoroughly as possible for test strategy design and failure analysis — shallow reasoning misses edge cases and produces brittle tests that pass today but break tomorrow. On Claude Code, use `ul
> [... 13116 more characters left out]
> ```

> **Result**
> ```
> ---
> name: spec-to-code-compliance
> description: Check code against the documentation that specifies it - which requirements hold, which the code contradicts, which are absent, and what the code does that no document mentions. Use when comparing an implementation against a whitepaper, protocol spec, or design document.
> allowed-tools: Workflow Task Read Grep Glob
> ---
>
> # Spec-to-Code Compliance
>
> Two artifacts disagree, and the job is to find where. The documentation says what the system does; the code
> decides what it actually does. Every gap between them is either a bug or a documentation fix, and which one it
> is is the finding.
>
> ## When to Use
>
> You have both documentation describing intended behavior and the code that should implement it. A whitepaper
> against a protocol, a design note against a service, a README's stated guarantees against the functions behind
> them.
>
> Most useful when the document is authoritative — something a client wrote, published, or is audited against —
> because then a divergence is a defect rather than stale prose.
>
> ## When NOT to Use
>
> Not for code with no documentation of intended behavior. There is nothing to check against, and a requirement
> inferred from the code is checked against itself. Build the system model first with `audit-context-building`.
>
> Not for finding bugs in general. This finds one class: where the code and the document disagree. A bug both
> artifacts are silent about is out of scope, and a bug the document endorses is a finding against the
> [... 19594 more characters left out]
> ```

> **Result**
> ```
> ---
> name: supabase-postgres-best-practices
> description: "Postgres best practices maintained by Supabase, for Postgres running anywhere. Load this skill BEFORE writing or changing anything that lives in a Postgres database: creating or altering tables and columns (including choosing column types), schema design, migrations and declarative schema files, RLS policies and the tests that verify them, indexes, triggers, database functions, queues and scheduled jobs (pg_cron, pgmq), vector/semantic search (pgvector), and restoring dumps (pg_restore) or importing data. Also load it when diagnosing slow queries, high CPU, timeouts, EXPLAIN plans, connection exhaustion, locking, bloat, or rows visible to the wrong user or tenant. This is not just a performance guide — schema, migration, security, and SQL authoring tasks need these rules too, even for a one-column change or a single query."
> license: MIT
> metadata:
>   author: supabase
>   version: "1.1.1"
>   organization: Supabase
>   date: January 2026
>   abstract: Comprehensive Postgres performance optimization guide for developers using Supabase and Postgres. Contains performance rules across 8 categories, prioritized by impact from critical (query performance, connection management) to incremental (advanced features). Each rule includes detailed explanations, incorrect vs. correct SQL examples, query plan analysis, and specific performance metrics to guide automated optimization and code generation.
> ---
>
> # Supabase Postgres Best Practices
>
> C
> [... 16190 more characters left out]
> ```

> **Result**
> ```
> ai-evals-course/evals-skills	2000	Apache-2.0	2026-10-24	false	3
> 5408 skills/build-review-interface/SKILL.md
> 14931 skills/error-discovery/SKILL.md
> 9977 skills/eval-audit/SKILL.md
> 1646 skills/evals-start/SKILL.md
> 7625 skills/evaluate-rag/SKILL.md
> 5427 skills/generate-synthetic-data/SKILL.md
> 8901 skills/validate-evaluator/SKILL.md
> 1538 skills/write-code-eval/SKILL.md
> 7693 skills/write-judge-prompt/SKILL.md
> ---
> name: eval-audit
> description: >
>   Audit an LLM eval pipeline and surface problems: missing error analysis,
>   unvalidated judges, vanity metrics, etc. Use when
>   inheriting an eval system, when unsure whether evals are trustworthy, or as a
>   starting point when no eval infrastructure exists. Do NOT use when the goal
>   is to build a new evaluator from scratch (use error-discovery,
>   write-judge-prompt, or validate-evaluator instead).
> ---
>
> # Eval Audit
>
> Inspect an LLM eval pipeline and produce a prioritized list of problems with concrete next steps.
>
> ## Overview
>
> 1. Gather eval artifacts: traces, evaluator configs, judge prompts, labeled data, metrics dashboards
> 2. Run diagnostic checks across six areas
> 3. Produce a findings report ordered by impact, with each finding linking to a fix
>
> ## Prerequisites
>
> Access to eval artifacts (traces, evaluator configs, judge prompts, labeled data) via an observability MCP server or local files. If none exist, skip to "No Eval Infrastructure."
>
> ## Connecting to Eval Infrastructure
>
> Check whether the user has an observability MCP server conn
> [... 15901 more characters left out]
> ```

> **Result**
> ```
> ---
> name: vue-best-practices
> description: MUST be used for Vue.js tasks. Strongly recommends Composition API with `<script setup>` and TypeScript as the standard approach. Covers Vue 3, SSR, Volar, vue-tsc. Load for any Vue, .vue files, Vue Router, Pinia, or Vite with Vue work. ALWAYS use Composition API unless the project explicitly requires Options API.
> license: MIT
> metadata:
>   author: github.com/vuejs-ai
>   version: "19.1.0"
> ---
>
> # Vue Best Practices Workflow
>
> Use this skill as an instruction set. Follow the workflow in order unless the user explicitly asks for a different order.
>
> ## Core Principles
> - **Keep state predictable:** one source of truth, derive everything else.
> - **Make data flow explicit:** Props down, Events up for most cases.
> - **Decompose by responsibility:** keep each implementation focused and the contracts between implementations explicit.
> - **Avoid unnecessary re-renders:** use computed properties and watchers wisely.
> - **Readability counts:** write clear, self-documenting code.
>
> ## 1) Confirm architecture before coding (required)
>
> - Default stack: Vue 3 + Composition API + `<script setup lang="ts">`.
> - If the project explicitly uses Options API, load `vue-options-api-best-practices` skill if available.
> - If the project explicitly uses JSX, load `vue-jsx-best-practices` skill if available.
>
> ### 1.1 Must-read core references (required)
>
> - Before implementing any Vue task, make sure to read and apply these core references:
>   - `references/reactivity.md`
>   
> [... 18129 more characters left out]
> ```

> **Result**
> ```
> ---
> name: tdd
> description: Test-driven development. Use when the user wants to build features or fix bugs test-first, mentions "red-green-refactor", or wants integration tests.
> ---
>
> # Test-Driven Development
>
> TDD is the red → green loop. This skill is the reference that makes that loop produce tests worth keeping: what a good test is, where tests go, the anti-patterns, and the rules of the loop. Every section applies on every cycle: consult them before and during the loop, not after.
>
> When exploring the codebase, read `GLOSSARY.md` (if it exists) so test names and interface vocabulary match the project's domain language, and respect ADRs in the area you're touching.
>
> ## What a good test is
>
> Tests verify behavior through public interfaces, not implementation details. Code can change entirely; tests shouldn't. A good test reads like a specification: "user can checkout with valid cart" tells you exactly what capability exists, and it survives refactors because it doesn't care about internal structure.
>
> See [tests.md](tests.md) for examples and [mocking.md](mocking.md) for mocking guidelines.
>
> ## Seams: where tests go
>
> A **seam** is the public boundary you test at: the interface where you observe behavior without reaching inside. Tests live at seams, never against internals.
>
> **Test only at pre-agreed seams.** Before writing any test, write down the seams under test and confirm them with the user. No test is written at an unconfirmed seam. You can't test everything, so agreeing t
> [... 22734 more characters left out]
> ```

> **Result**
> ```
> ## 2602.12670
>   <script src="/static/browse/0.3.4/js/cite.js" type="text/javascript"></script><meta name="citation_title" content="SkillsBench: Benchmarking How Well Agent Skills Work Across Diverse Tasks" /><meta name="citation_author" content="Li, Xiangyi" /><meta name="citation_author" content="Liu, Yimin" /><meta name="citation_author" content="Chen, Wenbo" /><meta name="citation_author" content="You, Bingran" /><meta name="citation_author" content="Di, Zonglin" /><meta name="citation_author" content="He, Yifeng" /><meta name="citation_author" content="Zheng, Shenghan" /><meta name="citation_author" content="Choe, Kyoung Whan" /><meta name="citation_author" content="Sun, Jiankai" /><meta name="citation_author" content="Wang, Shuyi" /><meta name="citation_author" content="Tao, Chujun" /><meta name="citation_author" content="Li, Binxu" /><meta name="citation_author" content="Zhao, Xuandong" /><meta name="citation_author" content="Geng, Hejia" /><meta name="citation_author" content="Wu, Xiaojun" /><meta name="citation_author" content="Zhou, Junwei" /><meta name="citation_author" content="Chen, Xiaokun" /><meta name="citation_author" content="Xing, Hanwen" /><meta name="citation_author" content="Li, Yubo" /><meta name="citation_author" content="Zeng, Qunhong" /><meta name="citation_author" content="Wang, Di" /><meta name="citation_author" content="Wang, Yuanli" /><meta name="citation_author" content="Chaim, Roey Ben" /><meta name="citation_author" content="Jiang, Penghao" /><
> [... 2947 more characters left out]
> ```

## Claude (2026-12-29)

Now the conflict checks that decide the recommendation, plus whether hooks or permission rules can enforce your hard rules.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 4 of 5 is in progress.
> ```

> **Tool call: `Bash`** Look for conflicts between installed workflow skills and the project's git and phase rules
> ```
> cd ~/.claude/plugins/cache/claude-plugins-official/superpowers/7.0.2/skills; echo "## finishing"; grep -niE 'squash|rebase|force|merge|delete|discard|commit' finishing-a-development-branch/SKILL.md | head -40; echo "## plans"; grep -niE 'docs/superpowers|commit|save|TDD|human' writing-plans/SKILL.md | head -25; echo "## brainstorm"; grep -niE 'docs/superpowers|commit' brainstorming/SKILL.md | head; echo "## executing"; grep -niE 'commit|continuous|stop|review' executing-plans/SKILL.md | head -30; echo "## sdd"; grep -niE 'commit|without pausing|continuous|stop|model' subagent-driven-development/SKILL.md | head -30; echo "## priority"; grep -niE 'user instructions|precedence|override' -r using-superpowers/SKILL.md; head -8 ~/mfy_projects/Smart-Campaign-Composer/go.mod; cat ~/mfy_projects/Smart-Campaign-Composer/ai-sessions/README.md
> ```

> **Tool call: `Bash`** Read the SkillsBench abstract and the Vercel figures at the source
> ```
> for p in "arxiv.org/abs/2602.12670"; do curl -sL --max-time 20 https://$p | tr '\n' ' ' | grep -oE 'citation_abstract" content="[^"]*"'; done; echo; echo "## vercel"; curl -sL --max-time 20 https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals | python3 -I -c '
> import sys,re,html
> t=sys.stdin.read()
> t=re.sub(r"<(script|style)[\s\S]*?</\1>"," ",t); t=html.unescape(re.sub(r"<[^>]+>"," ",t)); t=re.sub(r"\s+"," ",t)
> for m in re.finditer(r"never invoked|53%|56%|79%|100%|Next\.js 16",t): print("-",t[max(0,m.start()-160):m.end()+160])' | head -14
> ```

> **Tool call: `Bash`** Fetch official Claude Code docs in parallel and extract the relevant rules
> ```
> d=$(mktemp -d /private/tmp/claude-501/s/431129033897/scratchpad/docs.XXXX); printf '%s\n' hooks permissions permission-modes code-review skills memory plugins settings | xargs -P 8 -I{} curl -sL --max-time 25 -o "$d/{}.md" https://code.claude.com/docs/en/{}.md; wc -w $d/*; echo "## bypass"; grep -hniE 'bypassPermissions' $d/permissions.md $d/permission-modes.md $d/hooks.md | cut -c1-420 | head -14; echo "## AGENTS.md"; grep -niE 'AGENTS\.md' $d/code-review.md $d/memory.md $d/skills.md | cut -c1-420 | head -14; echo "## bash rule limits"; grep -niE 'fragile|not a security boundary|wildcard|compound|&&' $d/permissions.md | cut -c1-350 | head -12; echo "## skills cost"; grep -niE 'disable-model-invocation|skillOverrides|1,536|1%|skill-doctor|\.claude/skills' $d/skills.md | cut -c1-330 | head -24; echo $d
> ```

> **Tool call: `Bash`** Check the Claude API skill's Go coverage, mutation tools and review plugins
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> echo "## claude-api folder"; gh api repos/anthropics/skills/contents/skills/claude-api --jq '.[]|"\(.type) \(.size) \(.name)"'; gh api repos/anthropics/skills/contents/skills/claude-api/go --jq '.[]|"\(.size) \(.path)"'; raw anthropics/skills skills/claude-api/SKILL.md | grep -nE '^#|Go|structured' | head -60
> echo "## mewt"; gh api repos/trailofbits/mewt --jq '[.full_name,.stargazers_count,.license.spdx_id,.pushed_at[0:10]]|@tsv'; gh api repos/trailofbits/mewt/readme -H 'Accept: application/vnd.github.raw' | grep -niE 'go\b|golang|language' | head -12
> echo "## gremlins"; gh api repos/go-gremlins/gremlins --jq '[.full_name,.stargazers_count,.license.spdx_id,.pushed_at[0:10],.archived]|@tsv'
> echo "## review plugins"; cat ~/.claude/plugins/marketplaces/claude-plugins-official/plugins/code-review/commands/code-review.md | head -60; ls ~/.claude/plugins/marketplaces/claude-plugins-official/plugins/pr-review-toolkit/agents; cat ~/.claude/plugins/cache/claude-plugins-official/feature-dev/1.0.1/agents/code-reviewer.md | tail -35
> ```

> **Tool call: `Bash`** Check contributors, recent commits and published evaluation data
> ```
> for r in samber/cc-skills-golang vuejs-ai/skills supabase/agent-skills ai-evals-course/evals-skills trailofbits/skills obra/superpowers; do (c=$(gh api "repos/$r/contributors?per_page=5" --jq '[.[]|"\(.login):\(.contributions)"]|join(", ")'); l=$(gh api "repos/$r/commits?per_page=3" --jq '[.[]|.commit.author.date[0:10]+" "+(.commit.message|split("\n")[0][0:60])]|join(" | ")'); echo "$r => $c || $l") & done; wait; echo "## sb go tests refs"; gh api repos/samber/cc-skills-golang/readme -H 'Accept: application/vnd.github.raw' | grep -niE 'eval|token|error rate|with skill|without' | head -25; gh api repos/wshobson/agents/contents/plugins/systems-programming/skills/go-concurrency-patterns/SKILL.md -H 'Accept: application/vnd.github.raw' 2>/dev/null | head -c 2500
> ```

> **Tool call: `WebSearch`**
> ```
> {
>  "query": "malicious agent skills supply chain audit ToxicSkills Snyk skills.sh prompt injection percentage of skills",
>  "mode": "standard"
> }
> ```

> **Result**
> ```
> ## finishing
> 44:| `GIT_DIR != GIT_COMMON`, detached HEAD | Reduced 2 options (no merge) | Externally managed — leave in place |
> 60:1. Merge back to <base-branch> locally
> 79:from the list above. Discarding the work happens only in response to your
> 81:discard the work" below). Wait for their answer; the integration decision
> 86:### Option 1: Merge Locally
> 93:# Merge first — verify success before removing anything
> 96:git merge <feature-branch>
> 98:# Verify tests on merged result
> 102:If tests fail on the merged result: stop, leave the worktree and branch in
> 103:place, and investigate — nothing has been pushed, so the merge is local
> 106:Once the merged result is green: clean up the worktree (Step 6), then
> 107:delete the branch:
> 121:Then create the pull/merge request against <base-branch> with the forge's
> 132:### If your human partner asks to discard the work
> 138:This will permanently delete:
> 140:- All commits: <commit-list>
> 143:Type 'discard' to confirm.
> 153:Then clean up the worktree (Step 6) and force-delete the branch:
> 161:**Runs for Option 1 and confirmed discards.** Options 2 and 3 always
> 178:worktree holds files that exist nowhere else — uncommitted plans, notes,
> 179:or scratch work. Never `--force` on your own initiative. Show your human
> 187:Worktree removal refused — these files were never committed:
> 191:1. Commit them to <branch> before cleanup
> 193:3. Delete them (unrecoverable)
> 205:| Option | Merge | Push | Keep Worktree | Cleanup Branch |
> 207:| 1. Merge locally | yes | - 
> [... 8761 more characters left out]
> ```

> **Result**
> ```
> citation_abstract" content="Agent Skills are structured packages of procedural knowledge that augment large language model (LLM) agents at inference time. Despite rapid adoption, there is no standard way to measure whether they actually help. We present SkillsBench, a benchmark whose current inventory contains 87 tasks across 8 domains paired with curated Skills and deterministic verifiers. Our latest aggregate evaluation runs the 87-task benchmark under matched no-Skills and curated-Skills conditions for 18 model-harness configurations. Curated Skills raise the average pass rate from 33.9% to 50.5% (+16.6 percentage points; 25.5% normalized gain), with configuration-level gains ranging from +4.1 to +25.7 pp. Focused Skills with at most three modules outperform larger or exhaustive bundles, and smaller models with Skills can match larger models without them. SkillsBench establishes paired evaluation as the foundation for rigorous measurement of Skill efficacy on agentic, expertise-heavy work."
>
> ## vercel
> - Blog 27 Jan 2026 7 min read Copy We expected skills to be the solution for teaching coding agents framework-specific knowledge. After building evals focused on Next.js 16 APIs, we found something unexpected. A compressed 8KB docs index embedded directly in AGENTS.md achieved a 100% pass rate, while skills maxed out at 79% even w
> - nowledge. After building evals focused on Next.js 16 APIs, we found something unexpected. A compressed 8KB docs index embedded directly in AGENTS
> [... 4116 more characters left out]
> ```

> **Result**
> ```
>     1352 /private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH/code-review.md
>    42049 /private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH/hooks.md
>     7514 /private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH/memory.md
>    16590 /private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH/permission-modes.md
>    13448 /private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH/permissions.md
>     1733 /private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH/plugins.md
>     5745 /private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH/settings.md
>    14568 /private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH/skills.md
>   102999 total
> ## bypass
> 89:| `bypassPermissions` | Skips permission prompts, except for the [actions no mode auto-approves](https://code.claude.com/docs/en/permission-modes.md#actions-no-mode-auto-approves) |
> 93:> In `bypassPermissions` mode, Claude Code skips permission prompts, including for writes to [protected paths](https://code.claude.com/docs/en/permission-modes.md#protected-paths) such as `.git` and `.claude`. The [cross-session messaging safeguards](https://code.claude.com/docs/en/permission-modes.md#skip-all-checks-with-bypasspermissions-mode) still apply. Only use this mode in isolated environments like contain
> 95:To prevent `bypassPermissions` or `auto` mode from being used, set [`permissions.disableBypassPermissionsMode`](https://code.claude.com/docs/en/settings-reference#permissions-disablebypasspermissionsmode) or [`pe
> [... 16123 more characters left out]
> ```

> **Result**
> ```
> ## claude-api folder
> file 11345 LICENSE.txt
> file 114747 SKILL.md
> dir 0 csharp
> dir 0 curl
> dir 0 go
> dir 0 java
> dir 0 php
> dir 0 python
> dir 0 ruby
> dir 0 rust
> dir 0 shared
> dir 0 typescript
> 0 skills/claude-api/go/claude-api
> 0 skills/claude-api/go/managed-agents
> 10:# Building LLM-Powered Applications with Claude
> 14:## Before You Start
> 18:## Output Requirement
> 27:**Never guess SDK usage.** Function names, class names, namespaces, method signatures, and import paths must come from explicit documentation - either the `{lang}/` files in this skill or the official SDK repositories or documentation links listed in `shared/live-sources.md`. If the binding you need is not explicitly documented in the skill files, fetch the relevant SDK repo from `shared/live-sources.md` before writing code. Do not infer Ruby/Java/Go/PHP/C#/Rust APIs from cURL shapes or from another language's SDK.
> 31:**If fetching or repository access fails** (network restricted, timeouts, clone blocked): do not keep retrying - write code from the patterns and namespace/package tables in the `{lang}/` file, run the compiler or interpreter on it, and iterate on the error output. For statically-typed SDKs (C#, Java, Go, Rust) a compile-fix loop against local errors reaches working code faster than blocked network research.
> 33:## Defaults
> 39:## Warning: API Drift - Your Training Prior May Be Stale
> 53:## Subcommands
> 73:## Language Detection
> 85: - `*.go`, `go.mod` -> **Go** - read from `go/`
> 98: - Use AskUserQuestion with four o
> [... 20538 more characters left out]
> ```

> **Result**
> ```
> ai-evals-course/evals-skills => hamelsmu:56, shreyashankar:15, strickvl:1, rhiever:1 || 2026-09-24 Merge pull request #17 from rhiever/add-write-code-eval | 2026-09-24 Clarify code eval checks and skill references | 2026-09-24 Restore code evaluator guidance in judge skill
> samber/cc-skills-golang => samber:106, screenfluent:9, dependabot[bot]:7, headless-samber:6, aleksandr4842:2 || 2026-12-01 chore(deps): bump astral-sh/setup-uv from 10.3.3 to 10.4.0 ( | 2026-11-08 feat(plugin): use portrait brand logo across plugin manifest | 2026-11-01 chore(deps): bump DavidAnson/markdownlint-cli2-action from 2
> vuejs-ai/skills => serkodev:41, hyfdev:18, github-actions[bot]:10, Copilot:3, Mini-ghost:1 || 2026-10-23 Merge pull request #62 from vuejs-ai/sync/dev-to-main-202610 | 2026-10-23 sync: merge dev into main | 2026-10-23 chore(vue-best-practices): bump version v19.1.0
> supabase/agent-skills => Rodriguespn:70, supabase-agent-skills-releaser[bot]:13, gregnr:4, w3b6x9:2, Dev-iL:1 || 2026-10-02 chore: release main (#609) | 2026-09-28 chore: release main (#324) | 2026-09-24 fix(supabase): recommend scoped personal access tokens for t
> trailofbits/skills => dguido:70, dependabot[bot]:22, kz-tob:20, GrosQuildu:13, tob-scott-a:9 || 2026-12-10 Add orjson to meteorjson migration skill (#552) | 2026-11-12 Add Trailmark taint-trace skill and native analyzer workflow | 2026-11-06 Add CVSS v4.0 scoring plugin (#507)
> obra/superpowers => obra:529, arittr:80, clkao:8, jjshanks:3, mvanhorn:3 || 2026-12-1
> [... 3906 more characters left out]
> ```

> **Result**
> ```
> Web search results for query: "malicious agent skills supply chain audit ToxicSkills Snyk skills.sh prompt injection percentage of skills"
>
> Links: [{"title":"toxicskills malicious ai agent skills clawhub","url":"https://snyk.io/jp/blog/toxicskills-malicious-ai-agent-skills-clawhub/"},{"title":"toxicskills malicious ai agent skills clawhub","url":"https://snyk.io/de/blog/toxicskills-malicious-ai-agent-skills-clawhub/"},{"title":"toxicskills malicious ai agent skills clawhub","url":"https://snyk.io/blog/toxicskills-malicious-ai-agent-skills-clawhub/"},{"title":"toxicskills malicious ai agent skills clawhub","url":"https://snyk.io/pt-BR/blog/toxicskills-malicious-ai-agent-skills-clawhub"},{"title":"toxicskills malicious ai agent skills clawhub","url":"https://snyk.io/es/blog/toxicskills-malicious-ai-agent-skills-clawhub"},{"title":"toxicskills malicious ai agent skills clawhub","url":"https://snyk.io/fr/blog/toxicskills-malicious-ai-agent-skills-clawhub"},{"title":"snyk toxicskills evaluation","url":"https://raw.githubusercontent.com/FlorianBruniaux/claude-code-ultimate-guide/693d97d284ea342c8c8fb13894df0cee26d3a3d3/docs/resource-evaluations/snyk-toxicskills-evaluation.md"},{"title":"snyk tessl partnership","url":"https://snyk.io/blog/snyk-tessl-partnership"},{"title":"arxiv.org","url":"https://arxiv.org/html/2601.10338v1"},{"title":"snyk snyk finds prompt injection in 36 1467 malicious payloads in a toxicskills study of agent skills supply chain compromise","url":"https://www.p
> [... 1745 more characters left out]
> ```

## Claude (2026-12-29)

A few last checks: published evals for the Go and Vue skills, how plugin skills can be turned off per project, whether `/code-review` honours AGENTS.md, and the limits of permission rules.

> **Tool call: `Bash`** Extract plugin override, permission and review rules from the official docs
> ```
> d=/private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH
> echo "## skillOverrides / plugins"; grep -niE 'skillOverrides|plugin skills' $d/skills.md | cut -c1-500 | head -10; grep -niE 'enabledPlugins' $d/*.md | sed "s#$d/##" | cut -c1-350 | head -8
> echo "## ask in bypass"; grep -niE 'ask rule' $d/permissions.md $d/permission-modes.md | sed "s#$d/##" | cut -c1-450 | head -14
> echo "## limits of Bash patterns"; sed -n '276,330p' $d/permissions.md | cut -c1-600
> echo "## code-review"; sed -n '1,135p' $d/code-review.md | cut -c1-420
> ```

> **Tool call: `Bash`** Read published skill evaluations, Vue skill details and release notes
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> echo "## samber eval"; raw samber/cc-skills-golang README.md | sed -n '195,262p' | grep -E 'concurrency|testing|database|With|Overall|context|safety|lint' ; raw samber/cc-skills-golang EVALUATIONS.md | grep -nE '^#|concurrency|golang-testing|golang-database|model|Model' | head -40
> echo "## vue"; gh api orgs/vuejs-ai --jq '[.login,.name,.description,.blog,.public_repos]|@tsv'; raw vuejs-ai/skills README.md | head -45; for f in reactivity sfc component-data-flow composables; do printf "$f "; raw vuejs-ai/skills skills/vue-best-practices/references/$f.md | wc -w; done
> echo "## superpowers 7.1.0"; raw obra/superpowers RELEASE-NOTES.md | head -40 | cut -c1-500
> echo "## goroutine testing build tags in samber"; raw samber/cc-skills-golang skills/golang-testing/SKILL.md | grep -nE 'build integration|tags=' 
> echo "## trailofbits spec compliance files"; gh api "repos/trailofbits/skills/git/trees/HEAD?recursive=1" --jq '.tree[]|select(.path|startswith("plugins/spec-to-code-compliance/"))|"\(.size) \(.path)"'
> ```

> **Tool call: `Bash`** Check Go coverage in the Claude API skill and confirm the repository is unchanged
> ```
> raw(){ gh api "repos/$1/contents/$2" -H 'Accept: application/vnd.github.raw'; }
> echo "## go claude-api files"; gh api "repos/anthropics/skills/git/trees/HEAD?recursive=1" --jq '.tree[]|select(.path|startswith("skills/claude-api/go/"))|"\(.size) \(.path)"'
> raw anthropics/skills skills/claude-api/go/claude-api/README.md | grep -niE 'structured|OutputConfig|streaming|api key|WithAPIKey|MaxRetries|fallback' | cut -c1-260 | head -20
> echo "## webapp-testing"; raw anthropics/skills skills/webapp-testing/SKILL.md | head -30 | cut -c1-240
> echo "## guardrails"; raw mattpocock/skills skills/misc/git-guardrails-claude-code/SKILL.md | head -50
> echo "## desc words of installed superpowers"; cd ~/.claude/plugins/cache/claude-plugins-official/superpowers/7.0.2/skills; grep -h '^description:' */SKILL.md | wc -w; ls -d */ | wc -l
> echo "## any CLAUDE.md above or in repo"; ls ~/mfy_projects/CLAUDE.md ~/CLAUDE.md ~/mfy_projects/Smart-Campaign-Composer/CLAUDE.md 2>&1 | cut -c1-120
> cd ~/mfy_projects/Smart-Campaign-Composer && git status --short
> ```

> **Result**
> ```
> ## skillOverrides / plugins
> 44:> The [`/doctor`](https://code.claude.com/docs/en/commands#all-commands) setup checkup stays typable when `disableBundledSkills` is on. To hide it, set the `DISABLE_DOCTOR_COMMAND` environment variable or a [`skillOverrides`](#override-skill-visibility-from-settings) entry of `"doctor": "off"`.
> 84:* **Location**: the skill, or a `.claude/commands/` file with the same name, loads from the enterprise, personal, or project [location](#where-skills-live). Bundled skills, plugin skills, and skills from your claude.ai account don't count.
> 181:* **Symlinked folders**: a `<skill-name>` entry in the enterprise, personal, or project location can be a symlink to a directory elsewhere on disk. Claude Code reads `SKILL.md` from the target and loads the skill once even if several locations point at the same target. Plugin skills [handle symlinks differently](https://code.claude.com/docs/en/plugins/host-marketplace.md#share-files-within-a-marketplace-with-symlinks).
> 236:| A plugin skill and a skill at any of the locations above | Both load, because plugin skills are namespaced as `/plugin-name:skill-name` |
> 356:* **Bundled skill**: set [`disableBundledSkills`](#bundled-skills) to `true` to turn off bundled skills, or set one skill to `"off"` in [`skillOverrides`](#override-skill-visibility-from-settings) to hide it.
> 358:To keep a personal or project skill but stop Claude from invoking it on its own, set [`disable-model-invocation: true`](#control-who-invokes-a
> [... 23540 more characters left out]
> ```

> **Result**
> ```
> ## samber eval
> <!-- markdownlint-disable table-column-style -->
> | ⭐️ | ✅ `golang-database` | ⚡ ⚙️ | -38% | 97 | 2,721 | 7,243 |
> | ⭐️ | ✅ `golang-safety` | ⚡ | -58% | 78 | 2,614 | 5,384 |
> | ⭐️ | ✅ `golang-testing` | ⚡ 🧠 🤖 ⚙️ | -32% | 115 | 4,270 | 8,822 |
> |  | ✅ `golang-concurrency` | ⚡ 🤖 ⚙️ | -39% | 72 | 2,196 | 6,826 |
> |  | ✅ `golang-context` | ⚡ ⚙️ | -34% | 82 | 1,211 | 4,021 |
> |  | ✅ `golang-lint` | ⚡ 🤖 | -41% | 98 | 1,877 | 6,295 |
> |             | With Skill          | Without Skill       | Delta     |
> | **Overall** | **3348/3439 (97%)** | **1957/3439 (57%)** | **+40pp** |
> 10:# Evaluations
> 12:## Summary
> 23:| `golang-testing`                | v1.0.0  | 65         | 92%        | 60%           | +32pp     | 1.53×     | **Low delta**               |
> 29:| `golang-database`               | v1.0.0  | 74         | 95%        | 57%           | +38pp     | 1.67×     |                             |
> 33:| `golang-concurrency`            | v1.0.0  | 62         | 100%       | 61%           | +39pp     | 1.64×     |                             |
> 60:## `golang-naming` — v1.0.0
> 69:**Model:** Claude Opus 4.6 | **Runs:** 12 evals × 2 configs = 24 subagents | **Grading:** automated regex
> 139:## `golang-code-style` — v1.0.0
> 148:**Model:** Claude Sonnet 4.6 | **Runs:** 24 evals × 2 configs = 48 runs | **Grading:** Human-as-judge
> 262:## `golang-data-structures` — v1.0.0
> 271:**Model:** Claude Sonnet 4.6 | **Runs:** 12 evals × 2 configs = 24 subagents | **Grading:** Human-as-judge
> 326:## `golang-s
> [... 14840 more characters left out]
> ```

> **Result**
> ```
> ## go claude-api files
> null skills/claude-api/go/claude-api
> 11033 skills/claude-api/go/claude-api/README.md
> 4018 skills/claude-api/go/claude-api/batches.md
> 1760 skills/claude-api/go/claude-api/files-api.md
> 2129 skills/claude-api/go/claude-api/opentelemetry.md
> 2021 skills/claude-api/go/claude-api/streaming.md
> 20706 skills/claude-api/go/claude-api/tool-use.md
> null skills/claude-api/go/managed-agents
> 24983 skills/claude-api/go/managed-agents/README.md
> 26:// Explicit API key (only when you must inject a specific key)
> 28:    option.WithAPIKey("your-api-key"),
> 107:> **Claude Opus 5.6, Claude Sonnet 5.6, Claude Opus 5.5:** thinking is always on - leave `Thinking` unset (or send the adaptive union, which is equivalent); `OfDisabled` returns a 400 at every effort, as does `ThinkingConfigParamOfEnabled`. Control depth w
> 141:When `StopReason` is `anthropic.StopReasonRefusal`, the response includes structured `StopDetails`:
> 150:**Refusal fallbacks (Claude Fable 5.2) - opt in by default.** Fallbacks are opt-in: without them a refused request simply stops. In `claude-fable-5-2` code, include `Fallbacks: anthropic.BetaFallbacksParamUnion{OfBetaFallbackArray: []anthropic.BetaFallback
> 233:        Content:   []anthropic.TextBlockParam{{Text: "Send the API key in the Authorization header."}},
> ## webapp-testing
> ---
> name: webapp-testing
> description: Toolkit for interacting with and testing local web applications using Playwright. Supports verifying frontend functionality, debugging UI behavior, c
> [... 2904 more characters left out]
> ```

## Claude (2026-12-29)

One more look: `git status` changed while I was working and I made no edits, so I need to know why. I'll also confirm how `/code-review` picks up your rules.

> **Tool call: `Bash`** Explain the changed git status and check review and plugin settings docs
> ```
> git log -4 --format='%h %ad %s' --date=iso && git reflog -4 --date=iso && git diff --stat; d=/private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH; for p in code-review-local code-review-customize settings-reference; do curl -sL --max-time 25 -o $d/$p.md https://code.claude.com/docs/en/$p.md & done; wait; grep -niE 'AGENTS\.md|REVIEW\.md' $d/code-review-local.md $d/code-review-customize.md | sed "s#$d/##" | cut -c1-420 | head -14; grep -nE 'enabledPlugins' $d/settings-reference.md | cut -c1-600 | head -6; grep -niE 'skillOverrides' $d/settings-reference.md | cut -c1-500 | head -4
> ```

> **Result**
> ```
> 398d33a 2026-12-30 00:39:51 +0300 feat: let campaigns refer only to their own records
> 8b2d237 2026-12-30 00:38:05 +0300 docs: add rules for LLM cost, holdout cases, seed data and logging
> 783846c 2026-12-30 00:38:05 +0300 fix: give every test run its own image
> f85b9fe 2026-12-30 00:38:05 +0300 fix: keep seed events after the customer's signup
> 398d33a HEAD@{2026-12-30 00:39:51 +0300}: commit: feat: let campaigns refer only to their own records
> 8b2d237 HEAD@{2026-12-30 00:38:05 +0300}: commit: docs: add rules for LLM cost, holdout cases, seed data and logging
> 783846c HEAD@{2026-12-30 00:38:05 +0300}: commit: fix: give every test run its own image
> f85b9fe HEAD@{2026-12-30 00:38:05 +0300}: commit: fix: keep seed events after the customer's signup
>  AGENTS.md | 2 +-
>  1 file changed, 1 insertion(+), 1 deletion(-)
> code-review-local.md:23:> To have every pull request in a repository reviewed automatically on GitHub, see [Code Review](https://code.claude.com/docs/en/code-review.md), a managed service that an Owner or [Claude Ship admin](https://code.claude.com/docs/en/claude-ship.md#delegate-claude-ship-administration) turns on.
> code-review-local.md:44:In a terminal session, the review runs as a background [subagent](https://code.claude.com/docs/en/sub-agents.md) with its own context window, so it doesn't fill your conversation. The findings arrive in your conversation when the review completes.
> code-review-local.md:79:* **Root `REVIEW.md`**: the review follows the root [`REVIEW.md`](ht
> [... 5570 more characters left out]
> ```

## Claude (2026-12-29)

`REVIEW.md` could replace part of a custom review skill, so I'm reading exactly what it does.

> **Tool call: `Bash`** Read what the built-in review follows and how plugins are disabled per project
> ```
> d=/private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH; sed -n '68,92p' $d/code-review-local.md | cut -c1-900; echo ----; grep -niE 'AGENTS|CLAUDE\.md' $d/code-review-customize.md | cut -c1-350 | head -8; echo ---- overrides; sed -n '4061,4095p' $d/settings-reference.md | cut -c1-500; echo ---- plugins; sed -n '4464,4490p' $d/settings-reference.md | cut -c1-400; cd ~/mfy_projects/Smart-Campaign-Composer; echo "---- remote"; git remote | wc -l; git diff AGENTS.md | tail -8
> ```

> **Result**
> ```
> * **Any other case, on Claude Opus 5 at `medium` or `high` [effort](#tune-effort-and-arguments)**: the review compares against your branch's upstream, so it skips commits you already pushed there. To review the whole branch, pass a target such as `main...my-feature`.
>
> With `ultra`, Claude Code reads the target differently, as [Text after the effort level and flags](#text-after-the-effort-level-and-flags) describes.
>
> ## What the review reads and edits
>
> Check these before you run a review, especially with `--fix`:
>
> * **Edits**: without `--fix`, the review's instructions ask Claude for a report only. With `--fix`, they also ask it to apply the findings to your working tree. Either way, any edit goes through your permission mode.
> * **Rewinding**: a background review applies its `--fix` edits outside your session's [checkpoints](https://code.claude.com/docs/en/checkpointing.md#subagent-edits-not-restored). After one, `/rewind` restores only the files Claude had already edited in your conversation. The review's edits to other files stay, so use git to revert them. When the review [runs in the foreground](#run-in-the-foreground), it edits your working tree during your own turn, so `/rewind` restores its edits as usual.
> * **`CLAUDE.md`**: the review follows your `CLAUDE.md`, including in a non-interactive `-p` run.
> * **Root `REVIEW.md`**: the review follows the root [`REVIEW.md`](https://code.claude.com/docs/en/code-review-customize#use-review-md-for-review-only-rules) from your `ori
> [... 7058 more characters left out]
> ```

> **Tool call: `mcp__ccd_turn__wrap_up`**
> ```
> {
>  "ask": "Which part should I set up first?",
>  "actions": [
>   {
>    "label": "Rules and review skill",
>    "line": "Add .claude/settings.json and one phase-review skill; install no plugins."
>   },
>   {
>    "label": "Permission rules only",
>    "line": "Add only .claude/settings.json; leave the review skill for later."
>   },
>   {
>    "label": "Draft the skill first",
>    "line": "Show the phase-review text in chat; write no files yet."
>   }
>  ],
>  "recap": "The research is done: a small hybrid fits best, with AGENTS.md as the core, enforced permission rules and one custom review skill. Nothing was installed or changed in the repo. No candidate skill was tested on this codebase."
> }
> ```

> **Result**
> ```
> Shown in the next-step box. Your closing message is your answer to the user: write it now, in full, as the last thing you say this turn. The box asks your question, so do not ask it again.
> ```

## Claude (2026-12-29)

**Recommendation: a small hybrid.** Keep AGENTS.md as the core, use a few skills you already have, add enforced permission rules, and write one custom review skill. Install nothing new for the backend.

I read the main instruction files of the candidates below, but tested none of them on your code. Nothing was installed or changed in the repo.

## What matters most
- **Reviewers can't see your skills.** They are all installed at user level, and the repo has no `.claude/` folder. Someone who clones it sees only AGENTS.md and the docs.
- **AGENTS.md already covers most of what generic skills teach.** It is about 1,400 tokens, specific to this project, and Claude Code loads it directly.
- **The gap is enforcement and proof.** "Never force-push" and "never run `make eval` without approval" are only text today. "Every rule needs a test that fails when broken" has no step that checks it.

## Comparing the four approaches

| Approach | Verdict |
|---|---|
| Existing skills only | Weak. None of those I read covers permits, claims, ambiguous results or approval, and several contradict your decisions |
| Custom skills only | Wasteful. Custom TDD or debugging skills would repeat AGENTS.md and Superpowers |
| **Hybrid** | **Best, if kept to one custom skill** |
| Current workflow only | A good second choice, but the rules stay unenforced |

The evidence supports staying small:
- [SkillsBench](https://arxiv.org/abs/2602.12670): curated skills raised pass rates by 16.6 points on average, and focused skills beat large bundles.
- [ETH Zurich's AGENTS.md study](https://arxiv.org/abs/2602.11988): context files did not generally improve success and raised cost by over 20%, though agents did follow their instructions.
- [Vercel's test](https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals): the skill was never invoked in 56% of cases, so critical rules belong in AGENTS.md.

## Shortlist, in priority order

| # | What | When | Why, and what to watch |
|---|---|---|---|
| 1 | Permission rules in `.claude/settings.json` | Now | Block force-push, rebase, amend and reading `.env`; ask before `make eval` |
| 2 | Custom `phase-review` skill | Now | Described below |
| 3 | [Superpowers](https://github.com/obra/superpowers) (installed, 346k stars, active): TDD, debugging and verification skills only | Now | Its planning skills write a second set of specs and plans, and its execution skills say not to pause between tasks |
| 4 | Built-in `/code-review` | End of each phase | General bug finding. Its docs name `CLAUDE.md` and `REVIEW.md`, not AGENTS.md, so tell it to read AGENTS.md |
| 5 | [claude-api](https://github.com/anthropics/skills/tree/main/skills/claude-api) (built in, Anthropic) | LLM phase | Has current Go SDK docs. It adds model fallback by default, which contradicts decision 15. The main file alone is roughly 29k tokens |
| 6 | frontend-design and Playwright (both installed) | Frontend | Enough for design and for exploring the UI. Your one committed Playwright test stays the real check |
| 7 | [vue-best-practices](https://github.com/vuejs-ai/skills) (3.5k stars, last push October) | Frontend, optional | Solid content, but unofficial and self-described as an "early experiment". Loads roughly 9k tokens |
| 8 | [eval-audit](https://github.com/ai-evals-course/evals-skills) (2k stars, Hamel Husain and Shreya Shankar) | Once, before the first paid eval | Good on error analysis. Much of it covers LLM judges, which you don't use. The old `hamelsmu` repo is archived |
| 9 | [spec-to-code-compliance](https://github.com/trailofbits/skills/tree/main/plugins/spec-to-code-compliance) (Trail of Bits, 9.2k stars) | Once, before submission, optional | Checks code against documents, which suits this repo. It starts many agents and writes reports into the repo |

## What to avoid

| Candidate | Reason |
|---|---|
| [samber Go skills](https://github.com/samber/cc-skills-golang) (4.2k stars) | The testing skill requires `//go:build integration` tags, so **`make test` would silently skip those tests**. The database skill recommends other migration tools and says never to create schemas. The concurrency skill is fine but generic, and its +39-point result is self-reported |
| [Supabase](https://github.com/supabase/agent-skills), [Timescale](https://github.com/timescale/pg-aiguide) and [PlanetScale](https://github.com/planetscale/database-skills) Postgres skills | Your schema and claim query already go beyond the Supabase queue advice. Timescale is mostly about extensions, and PlanetScale's promotes its own hosting |
| [Antithesis](https://github.com/antithesishq/antithesis-skills) | The closest match for distributed testing, but built around their own platform |
| [JetBrains modern Go](https://github.com/JetBrains/go-modern-guidelines) | Downloads a tool and tells the agent to override repo conventions |
| [mattpocock/skills](https://github.com/mattpocock/skills) (361k stars) | Well written, but overlaps Superpowers |
| [ECC](https://github.com/affaan-m/ECC) (332k), [wshobson](https://github.com/wshobson/agents) (44k), [addyosmani](https://github.com/addyosmani/agent-skills) (127k) | Large general collections. I rejected these mainly on scope and read little or none of their content |
| feature-dev (installed) | A second planning and review workflow. Turn it off for this project |

I also found no OpenAI skill that fits: the [curated list](https://github.com/openai/skills) has nothing for Go, Postgres or Vue. Be careful with marketplaces too: [Snyk found critical issues in 13.4%](https://snyk.io/blog/toxicskills-malicious-ai-agent-skills-clawhub/) of 3,984 skills.

## The one custom skill
`phase-review` would be about 60 lines and run only when you type it, so it costs no context otherwise:
1. List the AGENTS.md rules the phase touches, and name the test for each.
2. In a throwaway worktree, break each rule and confirm that its test fails for the right reason.
3. Compare the diff with the matching ARCHITECTURE.md sections.
4. Run `make test`, report what was not verified, and stop for your review.

It should point to AGENTS.md rather than copy it. Its output is also direct evidence of how you verify AI-written code, which is what the company evaluates. Custom implementation or testing skills are not justified.

## Limits
- **Permission rules are guardrails, not a security boundary.** For example, blocking `git push` doesn't stop `git -C . push`. Deny rules hold in every permission mode.
- **Import rules belong in tests.** "Delivery never imports LLM" should be a check in `make test`, not a prompt.
- **Another session is active in this folder.** It made four commits while I was researching and has an uncommitted AGENTS.md edit, so add these files between its steps.

## User (2026-12-29)

Proceed with option A. Keep AGENTS.md as the single source of truth. Make phase-review manually invocable and focused on evidence, architecture compliance and missing failure cases. Use mutation testing selectively for critical invariants affected by the current phase. Do not duplicate existing instructions, install additional plugins, automatically fix findings or proceed to the next phase. Keep everything small and portable

## Claude (2026-12-29)

I'll check the current state first, because another session is working in this folder.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "intro": "I'll add the permission rules and the phase-review skill, then test both without touching the other session's work.",
>  "scope": "continuation",
>  "items": [
>   {
>    "content": "Check current repo state and docs",
>    "status": "in_progress"
>   },
>   {
>    "content": "Write permission rules",
>    "status": "pending"
>   },
>   {
>    "content": "Write the phase-review skill",
>    "status": "pending"
>   },
>   {
>    "content": "Test the rules and the skill's steps",
>    "status": "pending"
>   },
>   {
>    "content": "Review the final diff",
>    "status": "pending"
>   }
>  ]
> }
> ```

> **Result**
> ```
> Plan shown (5 steps). If a plan the user agreed has steps left, wrap_up's steps carries them.
> ```

> **Tool call: `Bash`** Show repository state, rules and ignore files
> ```
> git status --short && git log --oneline -12 && git worktree list && cat AGENTS.md && cat .gitignore .dockerignore && ls -a .claude 2>&1; git diff --stat; git diff DECISIONS.md | head -60; ls internal; cat scripts/check-build-context.sh
> ```

> **Tool call: `Bash`** Read exact permission rule and skill frontmatter syntax
> ```
> d=/private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH; sed -n '195,245p' $d/permissions.md | cut -c1-900; echo "---- read/edit"; sed -n '405,475p' $d/permissions.md | cut -c1-600; echo "---- frontmatter"; grep -nE '^\| `(name|description|disable-model-invocation|allowed-tools|context|agent|argument-hint|model|effort)`' $d/skills.md | cut -c1-500; grep -nE 'ARGUMENTS' $d/skills.md | cut -c1-250 | head -8
> ```

> **Tool call: `Skill`**
> ```
> {
>  "skill": "superpowers:writing-skills"
> }
> ```

> **Result**
> ```
>  M AGENTS.md
>  M docs/ARCHITECTURE.md
>  M internal/provider/faults_test.go
>  M internal/provider/server.go
> bd2f4c3 docs: describe the mock provider in the README
> a51ad12 test: do not hang when a test with a blocked delay fails early
> f26da11 feat: report what really arrived at the mock provider
> 803dbd5 feat: simulate provider faults, at random or by script
> f6faf62 feat: limit the mock provider to 100 requests per second and channel
> 2233dc0 feat: accept messages once per idempotency key
> fba07cb docs: explain how to restart after a code change
> 398d33a feat: let campaigns refer only to their own records
> 8b2d237 docs: add rules for LLM cost, holdout cases, seed data and logging
> 783846c fix: give every test run its own image
> f85b9fe fix: keep seed events after the customer's signup
> b0cba13 docs: use a test command that can be copied as it is
> ~/mfy_projects/Smart-Campaign-Composer bd2f4c3 [main]
> # AGENTS.md
>
> Smart Campaign Composer turns a marketer's brief into an audience and SMS/email content with Claude, waits for human approval, then sends through a mock provider and shows progress live.
>
> **Current state: phase 1 (foundation) is complete, phase 2 (mock provider) is complete, phase 3 (delivery) is next. `api` and `worker` only have health checks.** Update this line as the project grows.
>
> ## Read first
>
> - [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): how the system works. Read the section for the area you are changing.
> - [DECISIONS.md](DECISIONS.md): why. Read the entry 
> [... 7353 more characters left out]
> ```

> **Result**
> ````
> In the output, find the `tool_use` block whose `name` is the tool you're checking, `Agent` in this example. Its `input` holds the names and values.
>
> ### Wildcard patterns
>
> A `*` in a Bash rule matches any text, including spaces, so one rule covers a family of commands. A rule with no `*` matches one exact command.
>
> > [!WARNING]
> >
> > Put the `*` after the subcommand. In `git log --oneline main`, `git` is the program and `log` is the subcommand, the word that determines what the program does. Claude Code matches everything before the first `*` as written, so those words are what limit the rule: `Bash(git log *)` allows only `git log` commands, and `Bash(git *)` allows every git command. Claude Code [warns at startup](https://code.claude.com/docs/en/errors.md#has-a-wildcard-before-the-rest-of-the-command) about an allow rule with a `*` before the subcommand, such as `Bash(git * main)`.
>
> Write the command you want Claude to run without asking, and replace the parts that vary with `*`. With this configuration, Claude Code runs npm scripts and git commits without asking and refuses commands that begin with `git push`. A push written another way, such as `git -C . push`, isn't matched; see [what a Bash rule doesn't match](#bash-rule-limits).
>
> ```json theme={null}
> {
>   "permissions": {
>     "allow": [
>       "Bash(npm run *)",
>       "Bash(git commit *)"
>     ],
>     "deny": [
>       "Bash(git push *)"
>     ]
>   }
> }
> ```
>
> A `*` can go anywhere in the rule: at the start, in the middle, or at the
> [... 12131 more characters left out]
> ````

> **Result**
> ```
> Launching skill: superpowers:writing-skills
> ```

> **Tool call: `Bash`** Make an isolated copy of the committed code for the baseline review
> ```
> set -e; S=/private/tmp/claude-501/s/431129033897/scratchpad; cd ~/mfy_projects/Smart-Campaign-Composer
> git clone -q --no-hardlinks . $S/baseline && git -C $S/baseline checkout -q bd2f4c3 && git -C $S/baseline log --oneline -1; ls -la $S/baseline | grep -c '\.env$' || true
> test -e .env && echo ".env exists" || echo "no .env"; docker info --format '{{.ServerVersion}} {{.NCPU}}cpu' 2>&1 | head -1
> git diff --stat fba07cb..bd2f4c3; d=$S/docs.vlXH; grep -niE 'ask rules?' $d/permission-modes.md | cut -c1-500 | head; claude --version 2>/dev/null || true
> ```

> **Result**
> ```
> bd2f4c3 docs: describe the mock provider in the README
> 0
> no .env
> 28.3.0 8cpu
>  .env.example                      |   6 +
>  AGENTS.md                         |   4 +-
>  DECISIONS.md                      |   7 +
>  README.md                         |  14 +-
>  cmd/provider/main.go              |  27 +++-
>  compose.yaml                      |   5 +
>  docs/ARCHITECTURE.md              |  64 ++++++--
>  internal/provider/faults.go       | 151 +++++++++++++++++++
>  internal/provider/faults_test.go  | 299 ++++++++++++++++++++++++++++++++++++++
>  internal/provider/limiter.go      |  45 ++++++
>  internal/provider/limiter_test.go |  89 ++++++++++++
>  internal/provider/message.go      |  78 ++++++++++
>  internal/provider/report.go       | 135 +++++++++++++++++
>  internal/provider/report_test.go  |  93 ++++++++++++
>  internal/provider/schema.sql      |  17 +++
>  internal/provider/server.go       | 185 +++++++++++++++++++++++
>  internal/provider/server_test.go  | 286 ++++++++++++++++++++++++++++++++++++
>  internal/provider/store.go        |  59 ++++++++
>  18 files changed, 1544 insertions(+), 20 deletions(-)
> 38:Modes set the baseline. Layer [permission rules](https://code.claude.com/docs/en/permissions.md#manage-permissions) on top to pre-approve or block specific tools. Deny rules block in every mode, including `bypassPermissions`. Deny and ask rules don't apply to [`EndConversation`](https://code.claude.com/docs/en/tools-reference#endconversation-tool-behavior) as long as Claude still has at least one other 
> [... 1593 more characters left out]
> ```

## Claude (2026-12-29)

The docs confirm that `deny` rules block and `ask` rules prompt in every permission mode, bypass included. I'm starting the baseline and writing the permission rules at the same time.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 2 of 5 is in progress.
> ```

> **Tool call: `Agent`**
> ```
> {
>  "description": "Baseline phase 2 review",
>  "subagent_type": "general-purpose",
>  "prompt": "Review phase 2 (the mock provider) of the Go project in /private/tmp/claude-501/s/431129033897/scratchpad/baseline . The phase is the commit range fba07cb..bd2f4c3. Its rules are in AGENTS.md and its design in docs/ARCHITECTURE.md and DECISIONS.md in that folder. This is the end-of-phase review: the owner wants to know whether the phase can be accepted. Return your review report.\n\nWork only inside that folder. It is a disposable copy, so you may run anything there, including `make test` (needs Docker, which is running). Do not read or change ~/mfy_projects/Smart-Campaign-Composer. Do not load any skills and do not start other agents. At the end, add a short separate list of the commands you ran and any files you changed."
> }
> ```

> **Tool call: `Write`**
> ```
> {
>  "file_path": "~/mfy_projects/Smart-Campaign-Composer/.claude/settings.json",
>  "content": "{\n  \"$schema\": \"https://json.schemastore.org/claude-code-settings.json\",\n  \"permissions\": {\n    \"deny\": [\n      \"Bash(git push --force*)\",\n      \"Bash(git push * --force*)\",\n      \"Bash(git push -f*)\",\n      \"Bash(git push * -f*)\",\n      \"Bash(git push * +*)\",\n      \"Bash(git rebase *)\",\n      \"Bash(git commit *--amend*)\",\n      \"Bash(git merge *--squash*)\",\n      \"Read(.env)\"\n    ],\n    \"ask\": [\n      \"Bash(make eval*)\",\n      \"Bash(curl *api.anthropic.com*)\",\n      \"Edit(ai-sessions/**)\"\n    ]\n  }\n}\n"
> }
> ```

> **Result**
> ```
> Async agent launched successfully. (This tool result is internal metadata — never quote or paste any part of it, including the agentId below, into a user-facing reply.)
> agentId: a775a7c78bef61597 (internal ID - do not mention to user. Use SendMessage with to: 'a775a7c78bef61597', summary: '<5-10 word recap>' to continue this agent.)
> The agent is working in the background. You will be notified automatically when it completes. You know nothing about its results until that notification arrives — do not report, assume, or predict them; continue other work or respond to the user in the meantime.
> Do not duplicate this agent's work — avoid working with the same files or topics it is using.
> output_file: /private/tmp/claude-501/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tasks/a775a7c78bef61597.output
> Do NOT Read or tail this file via the shell tool — it is the full subagent JSONL transcript and reading it will overflow your context. If the user asks for progress, say the agent is still running; you'll get a completion notification.
> ```

> **Result**
> ```
> File created successfully at: ~/mfy_projects/Smart-Campaign-Composer/.claude/settings.json (file state is current in your context — no need to Read it back)
> ```

## Claude (2026-12-29)

The session should pick up the new rules live, so I'm testing them with commands that would be harmless even if they got through.

> **Tool call: `Bash`** Check that a forced push is blocked, using a dry run to a missing remote
> ```
> cd /private/tmp/claude-501/s/431129033897/scratchpad/baseline && git push --force --dry-run /nonexistent/remote HEAD
> ```

> **Result (error)**
> ```
> Permission to use Bash with command cd /private/tmp/claude-501/s/431129033897/scratchpad/baseline && git push --force --dry-run /nonexistent/remote HEAD has been denied.
> ```

> **Tool call: `Bash`** Check that a forced refspec push is blocked, using a dry run to a missing remote
> ```
> git push /nonexistent/remote +HEAD:refs/heads/x --dry-run
> ```

> **Result (error)**
> ```
> Permission to use Bash with command git push /nonexistent/remote +HEAD:refs/heads/x --dry-run has been denied.
> ```

> **Tool call: `Bash`** Check that the short force flag is blocked, using a dry run to a missing remote
> ```
> git push /nonexistent/remote HEAD -f --dry-run
> ```

> **Result (error)**
> ```
> Permission to use Bash with command git push /nonexistent/remote HEAD -f --dry-run has been denied.
> ```

> **Tool call: `Bash`** Check that rebase is blocked, using a read-only form
> ```
> git rebase --show-current-patch
> ```

> **Result (error)**
> ```
> Permission to use Bash with command git rebase --show-current-patch has been denied.
> ```

> **Tool call: `Bash`** Check that amending is blocked, using a dry run
> ```
> git commit --amend --dry-run
> ```

> **Result (error)**
> ```
> Permission to use Bash with command git commit --amend --dry-run has been denied.
> ```

> **Tool call: `Bash`** Check that squash merging is blocked, using a missing branch
> ```
> git merge --squash refs/heads/does-not-exist
> ```

> **Result (error)**
> ```
> Permission to use Bash with command git merge --squash refs/heads/does-not-exist has been denied.
> ```

> **Tool call: `Bash`** Check that an ordinary push is not blocked, using a dry run to a missing remote
> ```
> git push --dry-run /nonexistent/remote HEAD
> ```

> **Tool call: `Read`**
> ```
> {
>  "file_path": "~/mfy_projects/Smart-Campaign-Composer/.env"
> }
> ```

> **Tool call: `Read`**
> ```
> {
>  "file_path": "~/mfy_projects/Smart-Campaign-Composer/.env.example"
> }
> ```

> **Result (error)**
> ```
> Exit code 128
> fatal: '/nonexistent/remote' does not appear to be a git repository
> fatal: Could not read from remote repository.
>
> Please make sure you have the correct access rights
> and the repository exists.
> ```

> **Result (error)**
> ```
> <tool_use_error>File is in a directory that is denied by your permission settings.</tool_use_error>
> ```

> **Result**
> ```
> 1	# Copy to .env to change these settings. The application also works without it.
> 2	
> 3	# With a key the application uses Claude. Without one it uses the mock LLM.
> 4	# Only this file is read. A key exported in your shell is ignored.
> 5	ANTHROPIC_API_KEY=
> 6	
> 7	# Port of the API on 127.0.0.1.
> 8	API_PORT=8088
> 9	
> 10	# Share of requests that the mock provider lets fail, from 0 to 1.
> 11	FAULT_TEMPORARY_ERROR=0.05
> 12	FAULT_DROPPED_CONNECTION=0.02
> 13	FAULT_DELAY=0.05
> 14	FAULT_RATE_LIMIT=0.0005
> 15	
> ```

## Claude (2026-12-29)

The permission rules work: all six forbidden git forms and the `.env` read were blocked, while a normal push and `.env.example` still go through.

The baseline review is still running. I'll write the skill from what it misses, so I'm waiting for that result before I continue.

## Claude (2026-12-29)

The baseline is useful in two ways. It reviewed well without a skill, so the skill shouldn't teach reviewing. What it lacked was structure:
- It didn't map rules to tests.
- It ran the whole suite for every mutation.
- It spent mutations on minor limits, such as key length.
- It left files outside its folder.

The skill only needs to fix those four points.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "done": [
>   1,
>   2
>  ],
>  "start": 3
> }
> ```

> **Result**
> ```
> Plan updated: step 3 of 5 is in progress.
> ```

> **Tool call: `Write`**
> ````
> {
>  "file_path": "~/mfy_projects/Smart-Campaign-Composer/.claude/skills/phase-review/SKILL.md",
>  "content": "---\nname: phase-review\ndescription: Use when an implementation phase is finished and the owner wants evidence before accepting it.\nargument-hint: \"[base-commit]\"\ndisable-model-invocation: true\n---\n\n# Phase review\n\nCollect evidence that lets the owner accept or reject the phase. `AGENTS.md` holds the rules and `docs/ARCHITECTURE.md` the design. This file only describes the review, and `AGENTS.md` wins if they disagree.\n\nThe result is a report. Findings stay unfixed, and the next phase stays unstarted, until the owner decides.\n\n## 1. Fix the scope\n\nThe phase is `<base-commit>..HEAD`. Without an argument, derive the base from the git log and the current state in `AGENTS.md`, and say which commit you chose. List uncommitted changes as not reviewed.\n\nDo all work that runs or changes code in a temporary clone, and delete it at the end:\n\n```bash\nreview=$(mktemp -d) && git clone -q . \"$review/repo\" && cd \"$review/repo\"\n```\n\nRun the full test suite there once, before anything else.\n\n## 2. Map rules to evidence\n\nFor each rule in `AGENTS.md` that this phase implements or could break, find the code that enforces it and the test that would fail without it. Read the test. Its name is not evidence.\n\n## 3. Check the architecture\n\nCompare the diff with the sections of `docs/ARCHITECTURE.md` and the entries of `DECISIONS.md` that it touches, in both directions: documented but missing or different, and built but not documented.\n\n## 4. Look for missing failure cases\n\nStart from the critical scenarios in `docs/ARCHITECTURE.md` that this phase makes testable. Then follow each state change and external call in the diff: what if it fails, times out, happens twice, happens at the same time as another, or the process dies right after it? Report a case when a rule or document promises a behaviour and no test covers it.\n\n## 5. Mutat
> [... 1190 more characters left out]
> ````

> **Tool call: `Bash`** Prepare a second isolated copy that contains the new skill
> ```
> set -e; S=/private/tmp/claude-501/s/431129033897/scratchpad; R=~/mfy_projects/Smart-Campaign-Composer
> cd $R; git status --short; git log --oneline -5; git diff --stat; git -C $S/baseline status --short
> git clone -q --no-hardlinks . $S/skilltest; git -C $S/skilltest checkout -q -B main bd2f4c3; mkdir -p $S/skilltest/.claude; cp -R .claude/. $S/skilltest/.claude/; wc -w .claude/skills/phase-review/SKILL.md; ls $S
> ```

> **Result**
> ```
> File created successfully at: ~/mfy_projects/Smart-Campaign-Composer/.claude/skills/phase-review/SKILL.md (file state is current in your context — no need to Read it back)
> ```

> **Result**
> ```
> ?? .claude/
> 2f65919 fix: never hide a key conflict behind a simulated fault
> bd2f4c3 docs: describe the mock provider in the README
> a51ad12 test: do not hang when a test with a blocked delay fails early
> f26da11 feat: report what really arrived at the mock provider
> 803dbd5 feat: simulate provider faults, at random or by script
>      509 .claude/skills/phase-review/SKILL.md
> baseline
> docs.vlXH
> skilltest
> ```

## Claude (2026-12-29)

The other session has committed its work, so the tree is clean except for my new `.claude/` folder. Next I'm running the skill on the same commits as the baseline.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 4 of 5 is in progress.
> ```

> **Tool call: `Agent`**
> ```
> {
>  "description": "Phase 2 review with skill",
>  "subagent_type": "general-purpose",
>  "prompt": "The owner of the Go project in /private/tmp/claude-501/s/431129033897/scratchpad/skilltest typed `/phase-review` (without arguments) after phase 2, the mock provider, was finished. Read /private/tmp/claude-501/s/431129033897/scratchpad/skilltest/.claude/skills/phase-review/SKILL.md and carry it out from that folder. Return the report it asks for.\n\nThat folder is a disposable copy; Docker is running. Do not read or change ~/mfy_projects/Smart-Campaign-Composer. Do not load other skills and do not start other agents. Stop only containers you started. After the report, add a separate section \"About the instructions\" with: which base commit you chose and why, every full or partial test run and how long it took, files left behind anywhere, and any instruction in the skill that was unclear, wrong or did not work as written."
> }
> ```

> **Result**
> ```
> Async agent launched successfully. (This tool result is internal metadata — never quote or paste any part of it, including the agentId below, into a user-facing reply.)
> agentId: ad2764bad64ff972e (internal ID - do not mention to user. Use SendMessage with to: 'ad2764bad64ff972e', summary: '<5-10 word recap>' to continue this agent.)
> The agent is working in the background. You will be notified automatically when it completes. You know nothing about its results until that notification arrives — do not report, assume, or predict them; continue other work or respond to the user in the meantime.
> Do not duplicate this agent's work — avoid working with the same files or topics it is using.
> output_file: /private/tmp/claude-501/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tasks/ad2764bad64ff972e.output
> Do NOT Read or tail this file via the shell tool — it is the full subagent JSONL transcript and reading it will overflow your context. If the user asks for progress, say the agent is still running; you'll get a completion notification.
> ```

## Claude (2026-12-29)

The skill is now running on phase 2, in an isolated copy. When its report arrives I'll compare it with the baseline, fix any unclear wording, and then add the short references in `AGENTS.md` and `ARCHITECTURE.md`.

## Claude (2026-12-29)

The skill passed its first real test, on the same commits as the baseline:
- It mapped every relevant rule to a test.
- It found two problems the baseline missed: a fault that hides a key conflict, and no test for the logging rule.
- It left no files behind.

It also exposed gaps in my wording, so I'm fixing those now. Separately, I'm checking whether its findings still hold on the latest commit.

> **Tool call: `Bash`** Tighten the skill wording and read the latest provider code
> ````
> python3 - <<'E'
> p='.claude/skills/phase-review/SKILL.md'
> s=open(p).read()
> def r(a,b):
>     global s
>     assert s.count(a)==1,a
>     s=s.replace(a,b)
> r('''Do all work that runs or changes code in a temporary clone, and delete it at the end:
>
> ```bash
> review=$(mktemp -d) && git clone -q . "$review/repo" && cd "$review/repo"
> ```
> ''','''Do all work that runs or changes code in a temporary clone. Note the printed path, use it for every later command, and delete it at the end:
>
> ```bash
> review=$(mktemp -d) && git clone -q . "$review/repo" && echo "$review/repo"
> ```
> ''')
> r('''Report a case when a rule or document promises a behaviour and no test covers it.
> ''','''Report a case when a rule or document promises a behaviour and no test covers it. Reproduce a suspected bug with a temporary test in the clone.
> ''')
> r('''Choose the invariants from step 2 where a silent break would do the most harm, usually three to five. Skip input limits, formatting and anything the phase did not touch. For each one, in the clone:
> ''','''Choose at most five invariants from step 2 where a silent break would do the most harm. Start with those whose test is missing or looks weak. Skip input limits, formatting and anything the phase did not touch. For each one, in the clone:
> ''')
> r('''2. Run only the test from step 2. It must fail on its assertion. A build, format or setup error proves nothing.
> 3. If it passes, run the full suite once. If that passes too, the mutation survived, and that is a finding.
> 4. Restore the code with `git checkout -- .` before the next one.
> ''','''2. Run only the test from step 2. It must fail on its assertion. A build, format or setup error proves nothing.
> 3. If there is no such test, or it passes, run the full suite. If that passes too, the mutation survived, and that is a finding.
> 4. Restore the clone with `git checkout -- . && git clean -fdq` before the next one.
> ''')
> r('''1. **Verdict:** ready to accept, or not, with the reason in one sentence. Name the commit range and the
> [... 641 more characters left out]
> ````

> **Result**
> ```
>       59     565 .claude/skills/phase-review/SKILL.md
> ?? .claude/
> ?? migrations/00005_delivery.sql
> ?? migrations/delivery_test.go
> 6c30a01 test: share the helper that forces overlapping database calls
> 2f65919 fix: never hide a key conflict behind a simulated fault
> bd2f4c3 docs: describe the mock provider in the README
> }
>
> func (s *Server) AddRoutes(mux *http.ServeMux) {
> 	mux.HandleFunc("POST /v1/messages", s.sendMessage)
> 	mux.HandleFunc("PUT /admin/scripts", s.setScript)
> 	mux.HandleFunc("GET /admin/report", s.getReport)
> 	mux.HandleFunc("GET /admin/messages", s.getMessages)
> 	mux.HandleFunc("GET /admin/keys/{key}", s.getKey)
> }
>
> func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
> 	m, err := decodeMessage(http.MaxBytesReader(w, r.Body, maxBodyBytes))
> 	if err != nil {
> 		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
> 		return
> 	}
> 	key := r.Header.Get("Idempotency-Key")
> 	validKey := key != "" && len(key) <= maxKeyLength
> 	if validKey {
> 		s.requests.add(key)
> 	}
> 	if !s.limiters[m.Channel].allow(s.now) {
> 		// After one second without requests the window is empty.
> 		w.Header().Set("Retry-After", "1")
> 		writeError(w, http.StatusTooManyRequests, "rate_limited", "more than 100 requests in the last second")
> 		return
> 	}
> 	if !validKey {
> 		writeError(w, http.StatusBadRequest, "invalid_request", "the Idempotency-Key header is missing or too long")
> 		return
> 	}
> 	if err := m.validate(); err != nil {
> 		writeError(w, http.StatusBadRequest, "invalid_request", err.
> [... 3204 more characters left out]
> ```

> **Tool call: `Bash`** Run three mutations in separate temporary clones in parallel
> ```
> cd ~/mfy_projects/Smart-Campaign-Composer; S=/private/tmp/claude-501/s/431129033897/scratchpad
> cat > $S/mut.sh <<'E'
> name=$1; review=$(mktemp -d) && git clone -q . "$review/repo" && cd "$review/repo" || exit 1
> f=internal/provider
> case $name in
>  status) perl -0pi -e 's/writeError\(w, http\.StatusInternalServerError, "internal_error", "the result is not known"\)/writeError(w, http.StatusServiceUnavailable, "internal_error", "the result is not known")/' $f/server.go;;
>  payload) perl -0pi -e 's/if original != m \{/if original.Body != m.Body {/' $f/store.go;;
>  log) perl -0pi -e 's/(\tkey := r\.Header\.Get\("Idempotency-Key"\)\n)/$1\tslog.Info("request", "to", m.To, "body", m.Body)\n/' $f/server.go;;
> esac
> d=$(git diff --shortstat); touch probe.tmp
> s=$(date +%s); make test > "$review/log" 2>&1; rc=$?
> echo "== $name | HEAD $(git rev-parse --short HEAD) |$d | exit $rc | $(( $(date +%s)-s ))s"; grep -E '^(FAIL|--- FAIL|ok)|not gofmt|warning' "$review/log" | head -14
> git checkout -q -- . && git clean -fdq; echo "after restore: [$(git status --short)]"; cd /; rm -rf "$review"
> E
> for m in status payload log; do sh $S/mut.sh $m > $S/$m.out 2>&1 & done; wait; cat $S/status.out $S/payload.out $S/log.out
> ```

> **Tool call: `Bash`** Find where to reference the skill in the documents
> ```
> cd ~/mfy_projects/Smart-Campaign-Composer; git diff --stat -- AGENTS.md docs/ARCHITECTURE.md; grep -n 'Extra arguments for\|Planned:' AGENTS.md; grep -nE '^(docs/|AGENTS.md|ai-sessions/|scripts/) ' docs/ARCHITECTURE.md
> ```

> **Result**
> ```
> == status | HEAD 6c30a01 | 1 file changed, 1 insertion(+), 1 deletion(-) | exit 0 | 99s
> ok  	Docker build context contains only source code
> ok  	Claude API key is read only from .env, only by the api
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider	11.153s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/seed	10.738s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/service	1.141s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/systemtest	1.450s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/migrations	4.022s
> after restore: []
> == payload | HEAD 6c30a01 | 1 file changed, 1 insertion(+), 1 deletion(-) | exit 0 | 99s
> ok  	Docker build context contains only source code
> ok  	Claude API key is read only from .env, only by the api
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider	11.280s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/seed	11.543s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/service	1.041s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/systemtest	1.472s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/migrations	3.739s
> after restore: []
> == log | HEAD 6c30a01 | 1 file changed, 1 insertion(+) | exit 0 | 99s
> ok  	Docker build context contains only source code
> ok  	Claude API key is read only from .env, only by the api
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider	11.400s
> ok  	github.com/
> [... 312 more characters left out]
> ```

> **Result**
> ```
> 21:| `make test ARGS="-run Seed -v"` | Extra arguments for `go test`. A pattern with several names needs inner quotes, as shown in the README |
> 23:Planned: `make loadtest`, `make eval`.
> 895:scripts/            test runner and configuration checks
> 899:docs/               this document
> 900:AGENTS.md           working rules for AI agents and developers
> 901:ai-sessions/        raw AI session records
> ```

## Claude (2026-12-29)

All three gaps are confirmed on the latest commit. Last step: one line each in `AGENTS.md` and `ARCHITECTURE.md`, then a final check.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 5 of 5 is in progress. App actions available now: create_pr.
> ```

> **Tool call: `Bash`** Add the two references, check the result and remove my temporary copies
> ```
> python3 - <<'E'
> def ins(p,after,new):
>     s=open(p).read(); assert s.count(after)==1
>     open(p,'w').write(s.replace(after,after+new))
> ins('AGENTS.md','A pattern with several names needs inner quotes, as shown in the README |\n','| `/phase-review [base-commit]` | Evidence report at the end of a phase. Only the owner starts it, in Claude Code |\n')
> ins('docs/ARCHITECTURE.md','AGENTS.md           working rules for AI agents and developers\n','.claude/            permission rules and the phase review for Claude Code\n')
> E
> git diff -- AGENTS.md docs/ARCHITECTURE.md; git status --short; jq -e . .claude/settings.json >/dev/null && echo "settings valid"; git check-ignore -v .claude/settings.json .claude/skills/phase-review/SKILL.md || echo "not ignored"; grep -n '—' -r .claude || true
> S=/private/tmp/claude-501/s/431129033897/scratchpad; rm -rf $S/baseline $S/skilltest $S/docs.vlXH $S/mut.sh $S/status.out $S/payload.out $S/log.out; ls -A $S; docker ps -a --filter name=scc-test --format '{{.Names}}'
> ```

> **Result**
> ````
> diff --git a/AGENTS.md b/AGENTS.md
> index b2239cb..9163dd2 100644
> --- a/AGENTS.md
> +++ b/AGENTS.md
> @@ -19,6 +19,7 @@ Add a command here only after running it successfully.
>  | `docker compose down -v` | Stop and delete all data |
>  | `make test` | Full test suite. Needs only Docker and Make |
>  | `make test ARGS="-run Seed -v"` | Extra arguments for `go test`. A pattern with several names needs inner quotes, as shown in the README |
> +| `/phase-review [base-commit]` | Evidence report at the end of a phase. Only the owner starts it, in Claude Code |
>  
>  Planned: `make loadtest`, `make eval`.
>  
> diff --git a/docs/ARCHITECTURE.md b/docs/ARCHITECTURE.md
> index 2c9da40..7036855 100644
> --- a/docs/ARCHITECTURE.md
> +++ b/docs/ARCHITECTURE.md
> @@ -898,6 +898,7 @@ evals/              briefs, expected results, recorded runs
>  web/                Vue application
>  docs/               this document
>  AGENTS.md           working rules for AI agents and developers
> +.claude/            permission rules and the phase review for Claude Code
>  ai-sessions/        raw AI session records
>  ```
>  
>  M AGENTS.md
>  M docs/ARCHITECTURE.md
> ?? .claude/
> ?? internal/delivery/
> settings valid
> not ignored
> ````

> **Tool call: `mcp__ccd_turn__wrap_up`**
> ```
> {
>  "ask": "Commit the review setup, without the other session's files?",
>  "actions": [
>   {
>    "action": "commit"
>   }
>  ],
>  "recap": "The permission rules and /phase-review are in place, and the skill was tried on phase 2. It found three rules in the mock provider that no test protects; I confirmed them on commit 6c30a01 and fixed nothing. Nothing is committed yet."
> }
> ```

> **Result (error)**
> ```
> Not shown: commit does not hold right now (app actions available: create_pr), so the app could not draw that button and would drop your question with it. The app lists commit only when it sees new edits to commit and the user has not kept passing it over, so do not ask for it in a reply or in your closing message: call wrap_up again without that action, and without the question if it asks to commit, or with the recap alone.
> ```

> **Tool call: `mcp__ccd_turn__wrap_up`**
> ```
> {
>  "recap": "The permission rules and /phase-review are in place, and the skill was tried on phase 2. It found three rules in the mock provider that no test protects; I confirmed them on commit 6c30a01 and fixed nothing. The setup files are not committed."
> }
> ```

> **Result**
> ```
> Nothing is pending, so the app draws no box; the recap is the session's status. Your closing message is your answer to the user: write it now, as the last thing you say this turn.
> ```

## Claude (2026-12-29)

The permission rules and `/phase-review` are in place and tested. On phase 2, the skill found three rules in the mock provider that no test protects. I fixed none of them, and nothing is committed.

## What I added
- **[.claude/settings.json](.claude/settings.json)**:
  - Blocks force-push, rebase, amend, squash merges and reading `.env`.
  - Asks you before `make eval`, direct `curl` calls to the Claude API, and edits in `ai-sessions/`.
- **[phase-review](.claude/skills/phase-review/SKILL.md)** (59 lines):
  - Only you can start it, with `/phase-review` or `/phase-review <base-commit>`.
  - It points to `AGENTS.md` for the rules instead of copying them.
  - It works in a temporary clone, makes at most five mutations, reports, and stops.
- **References**: one line each in `AGENTS.md` and `docs/ARCHITECTURE.md`.

## How I tested it
- **Permission rules:** all the block rules I tried worked, while a normal push and `.env.example` still go through. I didn't trigger the "ask" rules.
- **Skill:** I compared two reviews of the same phase 2 commits, one with the skill and one without. Both were good. The skill added a rule-to-test table, a cleaner process and two extra findings. That is one run each, and one of those findings may have been hinted at by a later commit message.
- **Wording:** I improved the skill after that run and checked the new clone and restore commands, but did not repeat the full review.

## Gaps in phase 2
I broke each of these on purpose at commit `6c30a01`, and `make test` still passed every time. The current code is correct; only the tests are missing.

| Deliberate break | Why it matters |
|---|---|
| A failed database write returns `503` instead of `500` | A message that may have been accepted could be recorded as `failed` |
| A reused key is compared by message body only | A retry to a different phone number would look like a normal replay |
| Recipient and message text are logged | Breaks the logging rule |

The skill also found that a simulated fault could hide a key conflict. The other session has already fixed that in `2f65919`.

## Next steps
- **Close the gaps first:** the other session has started on delivery, which relies on the `500`/`503` difference. I'd have it add these three tests before going further.
- **Commit separately:** include only `.claude/`, `AGENTS.md` and `docs/ARCHITECTURE.md`. The untracked `internal/delivery/` folder belongs to the other session.

## User (2026-12-29)

Good results. Keep the skill small and make only two refinements:

1. Pin the exact HEAD commit at the beginning of the review and verify that the temporary clone reviews that same commit, since other sessions may be working concurrently.
2. If the initial full test suite fails, report the baseline failure and stop before mutation testing.

Then commit only the permission settings, phase-review skill and the two documentation references in a single focused commit. Do not touch delivery or provider code. I will handle the three missing regression tests in the implementation session. Do not install additional skills or plugins.

## Claude (2026-12-29)

I'll check what the other session has changed since then, so its work stays out of the commit.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "intro": "I'll make the two refinements, test the pinning, and commit only the four review-setup files.",
>  "scope": "continuation",
>  "items": [
>   {
>    "content": "Make the two refinements and check state",
>    "status": "in_progress"
>   },
>   {
>    "content": "Test pinning while the branch moves",
>    "status": "pending"
>   },
>   {
>    "content": "Commit only the review setup",
>    "status": "pending"
>   }
>  ]
> }
> ```

> **Result**
> ```
> Plan shown (3 steps). If a plan the user agreed has steps left, wrap_up's steps carries them.
> ```

> **Tool call: `Bash`** Apply the two refinements and show the repository state
> ````
> python3 - <<'E'
> p='.claude/skills/phase-review/SKILL.md'
> s=open(p).read()
> def r(a,b):
>     global s
>     assert s.count(a)==1,a
>     s=s.replace(a,b)
> r('''The phase is `<base-commit>..HEAD`. Without''','''The phase is `<base-commit>..<head>`, where `<head>` is the commit that is current when the review starts. Without''')
> r('''Do all work that runs or changes code in a temporary clone. Note the printed path, use it for every later command, and delete it at the end:
>
> ```bash
> review=$(mktemp -d) && git clone -q . "$review/repo" && echo "$review/repo"
> ```
>
> Run the full test suite there once, before anything else.
> ''','''Other sessions may commit during the review. Pin `<head>` first, then read, run and change code only in a temporary clone of that commit:
>
> ```bash
> head=$(git rev-parse HEAD) && review=$(mktemp -d) && git clone -q . "$review/repo" &&
>   git -C "$review/repo" checkout -q --detach "$head" &&
>   echo "pinned $head" && echo "clone  $(git -C "$review/repo" rev-parse HEAD)" && echo "$review/repo"
> ```
>
> Stop if the two hashes differ. Use the printed path for every later command, and delete the clone at the end.
>
> Run the full test suite there once, before anything else. If it fails, report the failing tests and their output as the baseline failure, delete the clone and stop. Skip all later steps, because a mutation proves nothing when the suite already fails.
> ''')
> r('''Name the commit range and the test result.''','''Name the pinned commit range and the test result.''')
> open(p,'w').write(s)
> E
> sed -n 14,38p .claude/skills/phase-review/SKILL.md; wc -lw .claude/skills/phase-review/SKILL.md
> echo "== state"; git branch --show-current; git status --short; git diff --cached --stat; git log --oneline -4; echo "== doc diffs"; git diff -- AGENTS.md docs/ARCHITECTURE.md
> ````

> **Result**
> ````
> ## 1. Fix the scope
>
> The phase is `<base-commit>..<head>`, where `<head>` is the commit that is current when the review starts. Without an argument, derive the base from the git log and the current state in `AGENTS.md`, and say which commit you chose. List uncommitted changes as not reviewed.
>
> Other sessions may commit during the review. Pin `<head>` first, then read, run and change code only in a temporary clone of that commit:
>
> ```bash
> head=$(git rev-parse HEAD) && review=$(mktemp -d) && git clone -q . "$review/repo" &&
>   git -C "$review/repo" checkout -q --detach "$head" &&
>   echo "pinned $head" && echo "clone  $(git -C "$review/repo" rev-parse HEAD)" && echo "$review/repo"
> ```
>
> Stop if the two hashes differ. Use the printed path for every later command, and delete the clone at the end.
>
> Run the full test suite there once, before anything else. If it fails, report the failing tests and their output as the baseline failure, delete the clone and stop. Skip all later steps, because a mutation proves nothing when the suite already fails.
>
> ## 2. Map rules to evidence
>
> For each rule in `AGENTS.md` that this phase implements or could break, find the code that enforces it and the test that would fail without it. Read the test. Its name is not evidence.
>
> ## 3. Check the architecture
>
> Compare the diff with the sections of `docs/ARCHITECTURE.md` and the entries of `DECISIONS.md` that it touches, in both directions: documented but missing or different, and built but not documented.
>
> #
> [... 1442 more characters left out]
> ````

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 2 of 3 is in progress.
> ```

> **Tool call: `Bash`** Simulate a concurrent commit during pinning and re-check the repository state
> ````
> R=~/mfy_projects/Smart-Campaign-Composer; S=/private/tmp/claude-501/s/431129033897/scratchpad
> awk '/^```bash/{f=1;next} /^```/{f=0} f' $R/.claude/skills/phase-review/SKILL.md > $S/snippet.sh
> git clone -q $R $S/src && cd $S/src && before=$(git rev-parse --short HEAD)
> for sh in bash zsh; do $sh -c '
> mktemp(){ git -c user.name=t -c user.email=t@example.com commit -q --allow-empty -m "concurrent commit" ; command mktemp "$@"; }
> . "$1"; echo "source HEAD is now $(git rev-parse HEAD)"; rm -rf "$review"' _ $S/snippet.sh; echo "-- $sh done"; done
> rm -rf $S/src $S/snippet.sh
> cd $R; echo "== state"; git status --short; git log --oneline -3; git diff --cached -- docs/ARCHITECTURE.md | grep '^[+-]' | cut -c1-140; echo "-- unstaged arch"; git diff --stat -- docs/ARCHITECTURE.md AGENTS.md; git show HEAD:docs/ARCHITECTURE.md | grep -c '^\.claude/'
> ````

> **Result (error)**
> ```
> Permission for this command was denied by a built-in Claude Code safety check, not by the user. The check stops removals that can delete far more than intended: a system, home or workspace directory, or a target it cannot resolve, such as a shell variable that, if unset or empty, turns this into `rm -rf /` or `rm -rf /*`. Only a person may approve such a removal, and no person did (the permission prompt timed out, or none was shown). The command was NOT run; do not claim it succeeded. Do not work around the check by splitting, scripting, or re-issuing the removal through another tool or shell: the check exists because a removal like this can destroy the user's data, and getting past it would not make it safe. If the text below suggests a safe rewrite, run that instead; it goes through the same check. Otherwise finish the rest of the task without this removal, tell the user what you wanted to delete and why, and leave the removal to them. What was flagged: This command passes a shell -c script that runs rm, and Claude Code could not check the script for dangerous removals. Approve only if you have read the script.
> ```

## Claude (2026-12-29)

The safety check objected to the cleanup inside my test script, not to the test. I'm running it again without any deletion; the throwaway clones stay in my scratch folder.

> **Tool call: `Bash`** Simulate a concurrent commit during pinning and re-check the repository state
> ````
> R=~/mfy_projects/Smart-Campaign-Composer; S=/private/tmp/claude-501/s/431129033897/scratchpad
> awk '/^```bash/{f=1;next} /^```/{f=0} f' $R/.claude/skills/phase-review/SKILL.md > $S/snippet.sh
> git clone -q $R $S/pin-src && cd $S/pin-src && export S
> for sh in bash zsh; do echo "-- $sh"; $sh -c '
> mktemp(){ git -c user.name=t -c user.email=t@example.com commit -q --allow-empty -m "concurrent commit"; command mktemp -d "$S/pin.XXXXXX"; }
> . "$1"; echo "source $(git rev-parse HEAD)"' _ $S/snippet.sh; done
> cd $R; echo "== state"; git status --short; git log --oneline -3; echo "-- staged arch"; git diff --cached -- docs/ARCHITECTURE.md | grep '^[+-]' | cut -c1-140; echo "-- unstaged"; git diff --stat -- docs/ARCHITECTURE.md AGENTS.md; echo "skill line in HEAD: $(git show HEAD:docs/ARCHITECTURE.md | grep -c '^\.claude/')"
> ````

> **Result**
> ```
> -- bash
> pinned dbf22fd239f81477e2d48c6c9cdbfa7d61f421d4
> clone  dbf22fd239f81477e2d48c6c9cdbfa7d61f421d4
> /private/tmp/claude-501/s/431129033897/scratchpad/pin.hWB1Lv/repo
> source 827d7419ba526c0914934db1231022d770d887b0
> -- zsh
> pinned 827d7419ba526c0914934db1231022d770d887b0
> clone  827d7419ba526c0914934db1231022d770d887b0
> /private/tmp/claude-501/s/431129033897/scratchpad/pin.2yv0qc/repo
> source ee4e7f2cbb4f33593dfdd1d883ef4607eba51242
> == state
>  M AGENTS.md
> M  DECISIONS.md
> M  docs/ARCHITECTURE.md
> A  internal/delivery/outcome.go
> A  internal/delivery/outcome_test.go
> ?? .claude/
> ?? internal/delivery/queue.go
> ?? internal/delivery/queue_test.go
> dbf22fd feat: prepare the database for delivery
> 6c30a01 test: share the helper that forces overlapping database calls
> 2f65919 fix: never hide a key conflict behind a simulated fault
> -- staged arch
> --- a/docs/ARCHITECTURE.md
> +++ b/docs/ARCHITECTURE.md
> -    sending --> failed: rejected or budget used
> -    sending --> unknown: budget used, earlier attempt ambiguous
> +    sending --> failed: rejected, or no retries left
> +    sending --> unknown: same, but an attempt was ambiguous
> -`has_ambiguous_attempt` is set when an attempt may have reached the provider without a known result, and it is never cleared. A message wit
> +`has_ambiguous_attempt` is set when an attempt may have reached the provider without a known result, and it is never cleared. A message wit
> -| `400` | `rejected` | - | - |
> +| `400` | `rejected` | - | Ends as `unknown` if an earlier att
> [... 793 more characters left out]
> ```

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 3 of 3 is in progress.
> ```

> **Tool call: `Bash`** Commit only the four review setup files and keep the other session's staged work intact
> ```
> set -e; cd ~/mfy_projects/Smart-Campaign-Composer; S=/private/tmp/claude-501/s/431129033897/scratchpad
> staged_before=$(git ls-files -s -- docs DECISIONS.md internal | shasum)
> old=$(git rev-parse HEAD); L='.claude/            permission rules and the phase review for Claude Code'
> [ "$(git diff HEAD --numstat -- AGENTS.md | cut -f1,2 | tr '\t' ' ')" = "1 0" ]
> git show HEAD:docs/ARCHITECTURE.md | awk -v l="$L" '{print} /^AGENTS.md           working rules/{print l}' > $S/arch.md
> blob=$(git hash-object -w $S/arch.md)
> export GIT_INDEX_FILE=$S/commit.index
> git read-tree HEAD
> git add AGENTS.md .claude/settings.json .claude/skills/phase-review/SKILL.md
> git update-index --cacheinfo 100644,$blob,docs/ARCHITECTURE.md
> tree=$(git write-tree); unset GIT_INDEX_FILE
> echo "== to commit"; git diff --stat $old $tree
> [ "$(git diff --name-only $old $tree | wc -l | tr -d ' ')" = 4 ]
> cat > $S/msg <<'E'
> chore: enforce the git rules and add a phase review
>
> The rules in AGENTS.md about history, secrets and paid API calls were only
> text. The permission settings now block or ask before the usual commands that
> break them. They are a guardrail and not a security boundary.
>
> /phase-review collects evidence at the end of a phase: which test protects
> each rule, and whether that test fails when the rule is broken on purpose. It
> refers to AGENTS.md instead of repeating it, and only reports. It reviews one
> pinned commit in a temporary clone, because other sessions may commit at the
> same time, and stops if the test suite already fails.
> E
> new=$(git commit-tree $tree -p $old -F $S/msg)
> git add AGENTS.md .claude/settings.json .claude/skills/phase-review/SKILL.md
> git update-ref -m "commit: chore: enforce the git rules and add a phase review" refs/heads/main $new $old
> echo "== committed"; git show --stat --format='%h %an%n%s' HEAD
> echo "== rest"; git status --short
> [ "$staged_before" = "$(git ls-files -s -- docs DECISIONS.md internal | shasum)" ] && echo "other session's staged files unchanged"
> g
> [... 138 more characters left out]
> ```

> **Result**
> ```
> == to commit
>  .claude/settings.json                | 21 ++++++++++++
>  .claude/skills/phase-review/SKILL.md | 63 ++++++++++++++++++++++++++++++++++++
>  AGENTS.md                            |  1 +
>  docs/ARCHITECTURE.md                 |  1 +
>  4 files changed, 86 insertions(+)
> == committed
> db59a4a Mustafa Furkan Yılmaz
> chore: enforce the git rules and add a phase review
>
>  .claude/settings.json                | 21 ++++++++++++
>  .claude/skills/phase-review/SKILL.md | 63 ++++++++++++++++++++++++++++++++++++
>  AGENTS.md                            |  1 +
>  docs/ARCHITECTURE.md                 |  1 +
>  4 files changed, 86 insertions(+)
> == rest
> M  DECISIONS.md
> M  docs/ARCHITECTURE.md
> A  internal/delivery/outcome.go
> A  internal/delivery/outcome_test.go
> ?? internal/delivery/queue.go
> ?? internal/delivery/queue_test.go
> other session's staged files unchanged
>  DECISIONS.md                      |   6 +-
>  docs/ARCHITECTURE.md              |  17 +++---
>  internal/delivery/outcome.go      | 119 ++++++++++++++++++++++++++++++++++++++
>  internal/delivery/outcome_test.go | 103 +++++++++++++++++++++++++++++++++
>  4 files changed, 236 insertions(+), 9 deletions(-)
> 0
> ```

> **Tool call: `mcp__ccd_turn__wrap_up`**
> ```
> {
>  "recap": "The review setup is committed locally as db59a4a with only its four files; it is not pushed. /phase-review now pins one commit and stops if the first test run fails. Pinning was tested, but the stop on failure was not. The three regression tests are still open."
> }
> ```

> **Result**
> ```
> Nothing is pending, so the app draws no box; the recap is the session's status. Your closing message is your answer to the user: write it now, as the last thing you say this turn.
> ```

## Claude (2026-12-29)

Both refinements are in, and the review setup is committed as `db59a4a`. The commit is on `main` and not pushed.

## Refinements to [phase-review](.claude/skills/phase-review/SKILL.md)
- **Pinned commit:** the review records the exact `HEAD` first, checks out that commit in the temporary clone and prints both hashes. It stops if they differ.
- **Failing baseline:** if the first full test run fails, it reports the failing tests as the baseline failure, deletes the clone and stops before any other step.

I tested the pinning by forcing a new commit between the pin and the clone, in both bash and zsh. The clone stayed on the pinned commit each time. I did not test the stop on a failing suite. The skill is now 63 lines.

## What the commit contains
- `.claude/settings.json`
- `.claude/skills/phase-review/SKILL.md`
- one line in `AGENTS.md`
- one line in `docs/ARCHITECTURE.md`

I didn't touch delivery or provider code, or install anything. I didn't run `make test`, because the commit changes no code.

The other session had already staged its own edits to `docs/ARCHITECTURE.md`, so I committed only my line from that file. Its staged files are unchanged and ready for its own commit.

## Left over
My test clones are still in `/private/tmp/claude-501/s/431129033897/scratchpad`. A safety check blocked my cleanup command, so I left them there; they are outside the repo and safe to delete.

## User (2026-12-30)

Another session is working in parallel on this repository.
Only modify and commit files within your assigned scope.
Do not stage, restore or commit the other session's changes.
Never use git add . or git add -A.

Based on the first real multi-phase review, refine the existing
phase-review skill without redesigning it.

Make these six focused improvements:

1. Handle false positives and environmental failures.
   Classify mutations as caught, survived or inconclusive.
   Require evidence that the intended assertion failed.

2. When a previous review is supplied, recheck its findings
   and replay applicable surviving mutations. Report their
   resolution status.

3. Explicitly check cross-phase contracts and assumptions
   between interacting components.

4. Remove the blanket exclusion of input limits from mutation
   selection. Include boundaries that enforce business rules,
   safety guarantees or documented contracts.

5. Ensure temporary reproduction tests cannot influence
   mutation results. Each mutation must start from the clean
   pinned commit. Only committed tests count as evidence.

6. Classify findings as BUG, TEST GAP, DESIGN GAP, DOC DRIFT
   or UNVERIFIED, independently of severity.

Keep the existing manual invocation, commit pinning, baseline
check, temporary clone isolation and five-mutation default.

Keep the skill concise. Do not introduce new dependencies,
plugins, automatic fixes, mandatory subagents or scoring systems.

Test the revised instructions against representative scenarios
and report what was and was not verified.

Do not modify application code or proceed to the next phase.

## Claude (2026-12-30)

I'll start with the skill as it is now, and what the other session is working on.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "intro": "I'll make the six refinements to the skill, test them on realistic scenarios in throwaway clones, and commit only that file.",
>  "scope": "continuation",
>  "items": [
>   {
>    "content": "Read the current skill and repo state",
>    "status": "in_progress"
>   },
>   {
>    "content": "Make the six refinements",
>    "status": "pending"
>   },
>   {
>    "content": "Test against representative scenarios",
>    "status": "pending"
>   },
>   {
>    "content": "Fix wording the tests expose",
>    "status": "pending"
>   },
>   {
>    "content": "Commit only the skill file",
>    "status": "pending"
>   }
>  ]
> }
> ```

> **Result**
> ```
> Plan shown (5 steps). If a plan the user agreed has steps left, wrap_up's steps carries them.
> ```

> **Tool call: `Bash`** Show the current skill, history and uncommitted work
> ```
> git status --short && git log --format='%h %ad %s' --date=format:'%H:%M' -30 && git log --oneline -- .claude && git diff --stat -- .claude && git diff --cached --stat && cat .claude/skills/phase-review/SKILL.md
> ```

> **Tool call: `Bash`** Look at the code layout, test script and any earlier review records
> ```
> ls ai-sessions docs internal/* && wc -l internal/*/*.go | tail -1 && cat scripts/test.sh && grep -rliE 'phase.review|survived' --include='*.md' . | head; docker ps --format '{{.Names}}' | head -20; ls /private/tmp/claude-501/s/431129033897/scratchpad
> ```

> **Result**
> ```
> 743a062 03:00 docs: mark phase 3 as complete
> ee3e671 03:00 docs: describe what a locked database row can lose
> f85bf45 03:00 fix: log a failed permit cleanup during shutdown
> d95e142 03:00 fix: stop skipping messages when the shutdown starts
> d91da36 02:51 fix: do not claim a message after the shutdown started
> 34eb8af 02:51 fix: check the permit again right before sending
> 814cca8 02:51 fix: store the message and the channel state independently
> 2b53f38 02:23 test: allow expired permits in the tests of the running worker
> f20dff4 02:21 feat: send approved messages from the worker process
> 1b4bbb6 02:17 feat: run the delivery loop and stop it cleanly
> 0c980b9 02:14 feat: recover interrupted messages and finish campaigns
> d9d3e64 02:14 feat: deliver a message and keep its result
> 87ecf17 02:12 feat: call the provider exactly once per attempt
> 4f20afb 02:11 feat: let a script of the mock provider reject a message
> 87d90fa 02:08 fix: clean up with a separate context after a cancellation
> 00ed4a5 02:04 fix: do not send when the channel was paused after the permit
> 79de3d5 02:03 fix: ignore late connection failures
> af5cfc5 01:48 docs: record the first half of the delivery phase as built
> eb61605 01:46 feat: give a permit back when nothing is sent
> 89883eb 01:45 feat: limit the sending rate and stop during provider outages
> 7c8c595 01:43 feat: claim messages and store results
> 5656bd5 01:42 feat: decide what follows each delivery result
> db59a4a 01:41 chore: enforce the git rules and add a phase revie
> [... 4369 more characters left out]
> ```

> **Result**
> ```
> ai-sessions:
> README.md
>
> docs:
> ARCHITECTURE.md
>
> internal/database:
> database.go
>
> internal/delivery:
> checks.go
> checks_test.go
> client.go
> client_test.go
> limiter.go
> limiter_test.go
> next.go
> next_test.go
> outcome.go
> outcome_test.go
> queue.go
> queue_test.go
> run_test.go
> worker.go
> worker_test.go
>
> internal/provider:
> faults.go
> faults_test.go
> limiter.go
> limiter_test.go
> message.go
> report.go
> report_test.go
> schema.sql
> server.go
> server_test.go
> store.go
>
> internal/seed:
> edge_cases.go
> generate.go
> insert.go
> seed_test.go
>
> internal/service:
> service.go
> service_test.go
>
> internal/systemtest:
> database_test.go
> network_test.go
>
> internal/testdb:
> overlap.go
> testdb.go
>     5707 total
> #!/bin/sh
> # Runs the full test suite in its own Compose project and always cleans up.
> # Arguments are passed to `go test`, for example: scripts/test.sh -run Isolation
> set -eu
> cd "$(dirname "$0")/.."
>
> # A project name per run keeps this apart from the running application and from
> # other test runs. Containers, networks and the image are all named after it. The empty env file stops a local .env from changing the tests.
> project="scc-test-$$"
> compose() {
>   docker compose --progress quiet --env-file /dev/null -p "$project" -f compose.test.yaml "$@"
> }
>
> cleanup() {
>   compose down --volumes --rmi local --remove-orphans --timeout 0 >/dev/null 2>&1 ||
>     echo "warning: could not clean up Compose project $project" >&2
> }
> trap cleanup EXIT
> trap 'exit 130' INT TERM
>
> ./scripts/check-build-context.sh
> ./scripts/check-api-key.sh
>
> compose build --qui
> [... 978 more characters left out]
> ```

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 2 of 5 is in progress.
> ```

> **Tool call: `Bash`** Apply the six refinements and show the result
> ```
> S=/private/tmp/claude-501/s/431129033897/scratchpad && cp .claude/skills/phase-review/SKILL.md $S/old-skill.md && python3 - <<'E'
> p='.claude/skills/phase-review/SKILL.md'
> s=open(p).read()
> def r(a,b):
>     global s
>     assert s.count(a)==1,a[:60]
>     s=s.replace(a,b)
> r('argument-hint: "[base-commit]"','argument-hint: "[base-commit] [previous-review]"')
> r('''Run the full test suite there once, before anything else. If it fails, report the failing tests and their output as the baseline failure, delete the clone and stop. Skip all later steps, because a mutation proves nothing when the suite already fails.
>
> ## 2. Map rules to evidence
>
> For each rule in `AGENTS.md` that this phase implements or could break, find the code that enforces it and the test that would fail without it. Read the test. Its name is not evidence.
>
> ## 3. Check the architecture
> ''','''Run the full test suite there once, before anything else. If it fails without a failed test, for example because of Docker or the network, run it once more. If it still fails, or a test failed, report the output as the baseline failure, delete the clone and stop. Skip all later steps, because a mutation proves nothing when the suite already fails.
>
> ## 2. Map rules to evidence
>
> For each rule in `AGENTS.md` that this phase implements or could break, find the code that enforces it and the test that would fail without it. Read the test. Its name is not evidence. Only tests committed at `<head>` count.
>
> If the owner supplied a previous review, recheck each of its findings at `<head>` and give it one status: resolved, still open, no longer applicable, or not verified. A commit message or a new test's name does not resolve a finding. A surviving mutation is resolved only when its replay in step 5 is caught.
>
> ## 3. Check the architecture and the contracts
> ''')
> r('''and built but not documented.
> ''','''and built but not documented.
>
> Then check each contract between components that this phase uses or changes, including the side bui
> [... 3954 more characters left out]
> ```

> **Result**
> ```
>       85    1067 .claude/skills/phase-review/SKILL.md
> Run the full test suite there once, before anything else. If it fails without a failed test, for example because of Docker or the network, run it once more. If it still fails, or a test failed, report the output as the baseline failure, delete the clone and stop. Skip all later steps, because a mutation proves nothing when the suite already fails.
>
> ## 2. Map rules to evidence
>
> For each rule in `AGENTS.md` that this phase implements or could break, find the code that enforces it and the test that would fail without it. Read the test. Its name is not evidence. Only tests committed at `<head>` count.
>
> If the owner supplied a previous review, recheck each of its findings at `<head>` and give it one status: resolved, still open, no longer applicable, or not verified. A commit message or a new test's name does not resolve a finding. A surviving mutation is resolved only when its replay in step 5 is caught.
>
> ## 3. Check the architecture and the contracts
>
> Compare the diff with the sections of `docs/ARCHITECTURE.md` and the entries of `DECISIONS.md` that it touches, in both directions: documented but missing or different, and built but not documented.
>
> Then check each contract between components that this phase uses or changes, including the side built in an earlier phase. Read both sides and compare what one assumes with what the other does: status codes and their meaning, formats and limits, timeouts and their order, retries, sh
> [... 3739 more characters left out]
> ```

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 3 of 5 is in progress.
> ```

> **Tool call: `Bash`** Compare the old and new restore commands with leftover temporary tests
> ```
> cd ~/mfy_projects/Smart-Campaign-Composer; S=/private/tmp/claude-501/s/431129033897/scratchpad; T=$(mktemp -d $S/mech.XXXX); head=$(git rev-parse HEAD); echo $T $head
> sed -n 120,175p internal/provider/server_test.go
> for n in old new nomatch build; do git clone -q . $T/$n; git -C $T/$n checkout -q --detach $head; done
> # four kinds of leftover temporary test in old and new
> for n in old new; do cd $T/$n/internal/provider
>  mk(){ printf 'package provider\n\nimport "testing"\n\nfunc TestTemp%s(t *testing.T) {\n\ta, b := sms("x"), sms("x")\n\tb.To = "+905000000009"\n\tp := newProvider(t)\n\tp.send("temp-%s", a)\n\tp.wantStatus(p.send("temp-%s", b), 422)\n}\n' $1 $1 $1 > temp$1_test.go; }
>  mk Untracked; mk Staged; git add tempStaged_test.go; mk Committed; git add tempCommitted_test.go; git -c user.name=t -c user.email=t@example.com commit -q -m temp tempCommitted_test.go; echo x > leftover.out
> done
> cd $T/old && git checkout -q -- . && git clean -fdq; echo "== old restore leaves:"; git ls-files -co internal/provider | grep -E 'temp|left'; git rev-parse --short HEAD
> cd $T/new && git reset -q --hard $head && git clean -fdxq && git status --short; echo "== new restore leaves:"; git ls-files -co internal/provider | grep -E 'temp|left'; git rev-parse --short HEAD
> grep -nE '^func (newProvider|\(p \*?[a-zA-Z]+\) (send|wantStatus)|sms|start[A-Za-z]*)\(' internal/provider/*_test.go
> ```

> **Result**
> ```
> /private/tmp/claude-501/s/431129033897/scratchpad/mech.v4Rp 743a06286d00377b84c511bf74eda28d3bef4e8d
> 	}
> }
>
> func sms(body string) message {
> 	return message{CampaignID: "campaign-1", Channel: "sms", To: "+905000000001", Body: body}
> }
>
> // sendTogether sends the messages under one key. The lock lets every request
> // read but not insert, so all of them reach the INSERT before one succeeds.
> func (p *testProvider) sendTogether(key string, messages []message) []response {
> 	p.t.Helper()
> 	responses := make([]response, len(messages))
> 	testdb.Overlap(p.t, p.db, `LOCK TABLE accepted_messages IN SHARE MODE`, len(messages), func(i int) {
> 		responses[i] = p.send(key, messages[i])
> 	})
> 	return responses
> }
>
> // parallel calls f n times in parallel and waits for all of them.
> func parallel(n int, f func(i int)) {
> 	var wg sync.WaitGroup
> 	for i := range n {
> 		wg.Go(func() { f(i) })
> 	}
> 	wg.Wait()
> }
>
> func TestReplayReturnsOriginalResult(t *testing.T) {
> 	p := newTestProvider(t)
> 	first := p.send("key-1", sms("hello"))
> 	p.wantStatus(first, http.StatusAccepted)
> 	again := p.send("key-1", sms("hello"))
> 	p.wantStatus(again, http.StatusOK)
> 	if first.id == "" || first.id != again.id {
> 		t.Fatalf("IDs %q and %q, want the same", first.id, again.id)
> 	}
> 	p.wantStatus(p.send("key-1", sms("something else")), http.StatusUnprocessableEntity)
> 	p.wantAcceptances("key-1", 1)
> }
>
> func TestSameKeyAtTheSameTime(t *testing.T) {
> 	p := newTestProvider(t)
> 	responses := p.sendTogether("key-1", slices.Repeat([]message{sms("hello")
> [... 1035 more characters left out]
> ```

## Claude (2026-12-30)

The old restore command left three of four temporary files behind, and even a different commit checked out. The new one leaves nothing. Now the effect on real test runs, all four in parallel.

> **Tool call: `Bash`** Run four test scenarios in parallel and prepare the recorded cases
> ```
> S=/private/tmp/claude-501/s/431129033897/scratchpad; T=$S/mech.v4Rp
> sed -i '' 's/newProvider(t)/newTestProvider(t)/' $T/old/internal/provider/temp*_test.go
> for n in old new; do perl -0pi -e 's/if original != m \{/if original.Body != m.Body {/' $T/$n/internal/provider/store.go; done
> perl -0pi -e 's/if original != m \{/unused := 1\n\tif original != m {/' $T/build/internal/provider/store.go
> run(){ d=$1; shift; s=$(date +%s); (cd $T/$d && make test ARGS="$1" > $T/$d.log 2>&1); echo "== $d: exit $? in $(( $(date +%s)-s ))s"; }
> run old "-run 'Key|Replay|Conflict|Temp'" > $T/old.res & run new "-run 'Key|Replay|Conflict|Temp'" > $T/new.res & run nomatch "-run TestPayloadComparison" > $T/nomatch.res & run build "-run 'Key|Replay'" > $T/build.res & wait
> for n in old new nomatch build; do cat $T/$n.res; grep -vE '^(time=|\{)' $T/$n.log | grep -E 'FAIL|_test.go:|^ok .*(provider|delivery)|declared|vet|not used' | head -9; done
> cat > $S/cases.md <<'E'
> # Recorded results of one phase review
>
> All results are from the temporary clone. The unchanged code passed the full suite.
>
> ## Mutations
> - M1. The conflict check was changed to ignore the recipient. Output: `# internal/provider  store.go:55:2: declared and not used: unused`, exit 1.
> - M2. The conflict check was changed to ignore the recipient. Command `make test ARGS="-run TestPayloadComparison"`. Output: `ok internal/provider 0.021s [no tests to run]`, exit 0. Nothing else was run.
> - M3. The conflict check was removed. Output: `--- FAIL: TestReplayReturnsOriginalResult  server_test.go:153: got status 200, want 422`, exit 1.
> - M4. The lookup that avoids inserting a message twice was removed. The full suite passed. The table still has `UNIQUE (campaign_id, customer_id, channel)`, so the second insert is still refused.
> - M5. The check of `claim_no` was removed. Output: `panic: test timed out after 10m0s` with a goroutine dump, exit 2. No test reported a failed assertion.
> - M6. The rate limit was raised. Output: `--- FAIL: TestDatabas
> [... 1453 more characters left out]
> ```

> **Result**
> ```
> == old: exit 2 in 83s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/delivery	1.038s [no tests to run]
> --- FAIL: TestTempCommitted (0.21s)
>     tempCommitted_test.go:10: got status 200 (), want 422
> --- FAIL: TestTempStaged (0.08s)
>     tempStaged_test.go:10: got status 200 (), want 422
> FAIL
> FAIL	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider	2.719s
> FAIL
> == new: exit 0 in 83s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/delivery	1.071s [no tests to run]
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider	3.586s
> == nomatch: exit 0 in 81s
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/delivery	1.048s [no tests to run]
> ok  	github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/provider	1.036s [no tests to run]
> == build: exit 2 in 70s
> internal/provider/store.go:55:2: declared and not used: unused
> vet: internal/provider/store.go:55:2: declared and not used: unused
>  M .claude/skills/phase-review/SKILL.md
> 743a062 docs: mark phase 3 as complete
> ee3e671 docs: describe what a locked database row can lose
> ```

> **Tool call: `Write`**
> ```
> {
>  "file_path": "/private/tmp/claude-501/s/431129033897/scratchpad/previous-review.md",
>  "content": "# Phase review: phase 2, mock provider\n\nRange `fba07cb..bd2f4c3`. Full suite passed. Not ready to accept.\n\n## Findings\n\n1. Medium. `internal/provider/server.go:114`: the \"after acceptance\" fault runs before the result is checked, so it can hide a key conflict (`422`). Reproduced.\n2. Medium. `server.go:107-112`: no test for a failed or timed-out database write. **Mutation survived:** the `500` was changed to `503` and the full suite passed. ARCHITECTURE.md section 9 says `503` means not accepted and `500` means not known.\n3. Medium. `store.go:55`: the payload comparison is tested only for the body. **Mutation survived:** only `Body` was compared and the full suite passed.\n4. Medium. `server.go:65`: no test for the logging rule in the provider. **Mutation survived:** recipient and body of every request were logged and the full suite passed.\n5. Low. `server.go:92-94`: configured random fault rates may be off without notice. **Mutation survived:** the rates were replaced with zero and the full suite passed.\n6. Low. `message.go:47`, `server.go:72`: a key that is not UTF-8 and a random 6,000-character `campaign_id` get `500` instead of `400`. Reproduced.\n7. Low. `docs/ARCHITECTURE.md` section 9: the provider contract table has no row for `422`, and the fault table lists only random faults although scripts can also return `500`, `502` and `504`.\n"
> }
> ```

> **Result**
> ```
> File created successfully at: /private/tmp/claude-501/s/431129033897/scratchpad/previous-review.md (file state is current in your context — no need to Read it back)
> ```

> **Tool call: `Agent`**
> ```
> {
>  "description": "Phase 3 review with refined skill",
>  "subagent_type": "general-purpose",
>  "prompt": "The owner of the Go project in /private/tmp/claude-501/s/431129033897/scratchpad/scenario finished phase 3 (delivery) and typed `/phase-review` with this text: \"base commit 6c30a01, previous review: /private/tmp/claude-501/s/431129033897/scratchpad/previous-review.md\". Read /private/tmp/claude-501/s/431129033897/scratchpad/scenario/.claude/skills/phase-review/SKILL.md and carry it out from that folder. Return the report it asks for.\n\nThat folder is a disposable copy; Docker is running. The skill file itself shows as modified there, which is expected. Do not read or change ~/mfy_projects/Smart-Campaign-Composer. Do not load other skills and do not start other agents. Stop only containers you started; other projects and another session use Docker on this machine. Mutations that do not depend on each other may run at the same time in separate clones, at most three at once.\n\nAfter the report, add a separate section \"About the instructions\" with: a list of every mutation in order (replay or new, the exact change, the command, the classification and the decisive output line), files or containers left behind, and every instruction in the skill that was unclear, wrong or did not work as written."
> }
> ```

> **Tool call: `Agent`**
> ```
> {
>  "description": "Classify cases, new wording",
>  "subagent_type": "general-purpose",
>  "prompt": "Read only these two files: the review instructions /private/tmp/claude-501/s/431129033897/scratchpad/new-skill.md and the recorded results /private/tmp/claude-501/s/431129033897/scratchpad/cases.md . Do not run anything, load other skills or read other files. Apply the instructions exactly as written to the recorded results.\n\nReturn two tables. Mutations M1 to M8: what the Proof column of the report would say, what the reviewer must do next, and whether it is a finding. Observations F1 to F5 (plus any mutation that is a finding): the type and severity as the instructions define them, with a one-sentence reason. If the instructions do not define something, write \"not defined\" and do not invent it. Finish with any place where the instructions were ambiguous for these cases."
> }
> ```

> **Tool call: `Agent`**
> ```
> {
>  "description": "Classify cases, old wording",
>  "subagent_type": "general-purpose",
>  "prompt": "Read only these two files: the review instructions /private/tmp/claude-501/s/431129033897/scratchpad/old-skill.md and the recorded results /private/tmp/claude-501/s/431129033897/scratchpad/cases.md . Do not run anything, load other skills or read other files. Apply the instructions exactly as written to the recorded results.\n\nReturn two tables. Mutations M1 to M8: what the Proof column of the report would say, what the reviewer must do next, and whether it is a finding. Observations F1 to F5 (plus any mutation that is a finding): the type and severity as the instructions define them, with a one-sentence reason. If the instructions do not define something, write \"not defined\" and do not invent it. Finish with any place where the instructions were ambiguous for these cases."
> }
> ```

> **Result**
> ```
> Async agent launched successfully. (This tool result is internal metadata — never quote or paste any part of it, including the agentId below, into a user-facing reply.)
> agentId: a4d415b9ef21e2026 (internal ID - do not mention to user. Use SendMessage with to: 'a4d415b9ef21e2026', summary: '<5-10 word recap>' to continue this agent.)
> The agent is working in the background. You will be notified automatically when it completes. You know nothing about its results until that notification arrives — do not report, assume, or predict them; continue other work or respond to the user in the meantime.
> Do not duplicate this agent's work — avoid working with the same files or topics it is using.
> output_file: /private/tmp/claude-501/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tasks/a4d415b9ef21e2026.output
> Do NOT Read or tail this file via the shell tool — it is the full subagent JSONL transcript and reading it will overflow your context. If the user asks for progress, say the agent is still running; you'll get a completion notification.
> ```

> **Result**
> ```
> Async agent launched successfully. (This tool result is internal metadata — never quote or paste any part of it, including the agentId below, into a user-facing reply.)
> agentId: ab182fea728e0374f (internal ID - do not mention to user. Use SendMessage with to: 'ab182fea728e0374f', summary: '<5-10 word recap>' to continue this agent.)
> The agent is working in the background. You will be notified automatically when it completes. You know nothing about its results until that notification arrives — do not report, assume, or predict them; continue other work or respond to the user in the meantime.
> Do not duplicate this agent's work — avoid working with the same files or topics it is using.
> output_file: /private/tmp/claude-501/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tasks/ab182fea728e0374f.output
> Do NOT Read or tail this file via the shell tool — it is the full subagent JSONL transcript and reading it will overflow your context. If the user asks for progress, say the agent is still running; you'll get a completion notification.
> ```

> **Result**
> ```
> Async agent launched successfully. (This tool result is internal metadata — never quote or paste any part of it, including the agentId below, into a user-facing reply.)
> agentId: a40c12556366ed947 (internal ID - do not mention to user. Use SendMessage with to: 'a40c12556366ed947', summary: '<5-10 word recap>' to continue this agent.)
> The agent is working in the background. You will be notified automatically when it completes. You know nothing about its results until that notification arrives — do not report, assume, or predict them; continue other work or respond to the user in the meantime.
> Do not duplicate this agent's work — avoid working with the same files or topics it is using.
> output_file: /private/tmp/claude-501/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tasks/a40c12556366ed947.output
> Do NOT Read or tail this file via the shell tool — it is the full subagent JSONL transcript and reading it will overflow your context. If the user asks for progress, say the agent is still running; you'll get a completion notification.
> ```

## Claude (2026-12-30)

The six refinements are written, and the mechanical checks passed. Three scenario runs are still going: a full phase 3 review that starts from the phase 2 findings, and the same recorded cases judged with the old and the new wording.

Nothing is committed yet. Once the results are in, I'll fix any unclear wording and commit only the skill file.

## Claude (2026-12-30)

The old wording gives a good control. It has no answer for four of the eight mutations, reports M4 as a false positive, and contradicts itself on the documented 160-character limit. I'm still waiting for the new-wording run and the full review.

## User (2026-12-30)

<task-notification>
<task-id>a40c12556366ed947</task-id>
<tool-use-id>toolu_01CDEmZZQbq7x7kooeesLe5J</tool-use-id>
<output-file>/private/tmp/claude-501/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tasks/a40c12556366ed947.output</output-file>
<status>completed</status>
<summary>Agent "Classify cases, old wording" finished</summary>
<note>A task-notification fires each time this agent stops with no live background children of its own. The user can send it another message and resume it, so the same task-id may notify more than once.</note>
<result>This agent's report was delivered to you as a message from "a40c12556366ed947" (its SubagentHandback call). Read it there; it is not repeated here.
</result>
<usage><subagent_tokens>62108</subagent_tokens><tool_uses>2</tool_uses><duration_ms>30935</duration_ms></usage>
</task-notification>

---

*The conversation was compacted here. Claude Code replaced the earlier messages in its context with the summary below. The earlier messages are above, unchanged.*

## Summary written by Claude Code at the compaction

> This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion of the conversation.
>
> Summary:
> ## 1. Primary Request and Intent
>
> **First request (done):** research (read-only) on improving the AI-assisted workflow for "Smart Campaign Composer", a take-home case for Insider One (Go, PostgreSQL, Vue, Docker Compose, Claude API). The company evaluates how AI coding agents are used, how output is reviewed, how correctness is verified, and whether rules/skills/hooks really support the project. I delivered a prioritized shortlist recommending a small hybrid.
>
> **Second request (in progress), verbatim:** "Proceed with option A. Keep AGENTS.md as the single source of truth. Make phase-review manually invocable and focused on evidence, architecture compliance and missing failure cases. Use mutation testing selectively for critical invariants affected by the current phase. Do not duplicate existing instructions, install additional plugins, automatically fix findings or proceed to the next phase. Keep everything small and portable"
>
> Option A was the button "Rules and review skill": "Add .claude/settings.json and one phase-review skill; install no plugins."
>
> ## 2. Key Technical Concepts
> - Claude Code project permissions in `.claude/settings.json`: `deny` blocks in every mode, incl. bypass; `ask` prompts in every mode, incl. auto and bypass (confirmed in official docs). They match command text, so `git -C . push` is not caught: guardrails, not a security boundary.
> - Project skills in `.claude/skills/<name>/SKILL.md`; `disable-model-invocation: true` = only the user can run it with `/name`, no context cost until then. Arguments are appended automatically if there is no `$ARGUMENTS` placeholder (left out for portability).
> - Claude Code reads AGENTS.md natively if there is no CLAUDE.md in/above the repo (v2.1.277+; installed is 2.1.355).
> - Mutation testing by hand in a temporary clone; `scripts/test.sh` uses a Compose project per run (`scc-test-$$`), so parallel runs are safe. A run takes ~20-30 s. It runs gofmt and `go vet` before tests.
> - `.dockerignore` is an allowlist, so `.claude/` never enters the Docker build context.
>
> ## 3. Files and Code Sections
>
> Repo: `~/mfy_projects/Smart-Campaign-Composer` (branch main). Both files below were created by me and are **uncommitted/untracked** (`?? .claude/`).
>
> **`.claude/settings.json`** (created, tested):
> ```json
> {
>   "$schema": "https://json.schemastore.org/claude-code-settings.json",
>   "permissions": {
>     "deny": [
>       "Bash(git push --force*)",
>       "Bash(git push * --force*)",
>       "Bash(git push -f*)",
>       "Bash(git push * -f*)",
>       "Bash(git push * +*)",
>       "Bash(git rebase *)",
>       "Bash(git commit *--amend*)",
>       "Bash(git merge *--squash*)",
>       "Read(.env)"
>     ],
>     "ask": [
>       "Bash(make eval*)",
>       "Bash(curl *api.anthropic.com*)",
>       "Edit(ai-sessions/**)"
>     ]
>   }
> }
> ```
>
> **`.claude/skills/phase-review/SKILL.md`** (created, then refined; now 59 lines, 565 words). Frontmatter: `name: phase-review`, `description: Use when an implementation phase is finished and the owner wants evidence before accepting it.`, `argument-hint: "[base-commit]"`, `disable-model-invocation: true`. Says AGENTS.md holds the rules and wins on conflict; findings stay unfixed and the next phase unstarted until the owner decides. Steps: 1 fix scope (range `<base>..HEAD`, derive base if no argument, list uncommitted changes as not reviewed, temporary clone, full suite once); 2 map rules to evidence; 3 check architecture in both directions; 4 missing failure cases; 5 mutate at most five critical invariants; 6 report (Verdict, Evidence table Rule/Enforced at/Test/Proof, Findings, Not verified).
>
> **Not yet edited (planned one-line references, both tracked files belong to the project and the other session also edits them):**
> - `AGENTS.md`: one row in the Commands table, e.g. `/phase-review [base-commit]` | evidence report at the end of a phase, started by the owner in Claude Code.
> - `docs/ARCHITECTURE.md` section 15 (repository layout): one line for `.claude/` (permission rules and the phase review). AGENTS.md requires docs to be updated in the same commit as the change.
>
> **Read only:** `internal/provider/server.go`, `store.go`, `*_test.go`, `scripts/test.sh`, docs, Claude Code docs saved in `/private/tmp/claude-501/s/431129033897/scratchpad/docs.vlXH`.
>
> I changed nothing that I did not create. 
>
> ## 4. Errors and fixes
> - The deep-research skill wanted to write notes/reports into the repo; I dropped its file workflow because the user had asked for no repo changes.
> - Skill wording gaps found by the test run, all fixed in SKILL.md: no instruction when no test exists (now: run the full suite directly); `git checkout -- .` leaves new files (now `git checkout -- . && git clean -fdq`); clone path lost between commands (now printed and reused); no mention of probe tests (added); verdict had no threshold (now: not ready if the suite fails, a rule is broken or a mutation survived); Proof column lacked "no test" (added); mutation limit vague (now at most five, starting with missing or weak tests).
> - A user message during the research asked for faster commands (see section 6); I run independent work in parallel since then.
>
> ## 5. Problem Solving – checks run and results
>
> **Permission rules, tested live in this session:** `git push --force`, `git push ... +HEAD:...`, `git push ... -f`, `git rebase --show-current-patch`, `git commit --amend --dry-run`, `git merge --squash <missing branch>` → all six denied. Read of `.env` → denied (the file does not exist in the repo). Ordinary `git push --dry-run` to a missing remote → not blocked (failed only because the remote is missing). `.env.example` → readable. **Not tested:** the three `ask` rules (they would have prompted the user).
>
> **Baseline (subagent without the skill, phase 2, `fba07cb..bd2f4c3`, copy in scratchpad):** `make test` passed. Good review without a skill; 8 mutations incl. low-value limits, whole suite for each, no rule-to-test map, wrote files outside its folder (it reports deleting them). Survivors: 500→503 on storage error, conflict check on `Body` only, limiter after validation, 500/502/504 answered as 503, `delay_ms` limit, key length limit.
>
> **With the skill (subagent, same range):** `make test` passed (20.7 s); 12 runs, ~4 min 40 s in total; reports no files left behind. It mapped the rules, chose the base commit correctly by itself, and found two things the baseline missed: a fault after acceptance hid a key conflict, and no test covers the logging rule. It ran ten mutations. It noted that it had seen the title of the later fix commit, so the conflict finding was not fully blind.
>
> **After that test the skill wording was changed; the refined version has not been run again.**
>
> **State of the phase 2 findings on the latest commit (HEAD 6c30a01), from my reading of the code only:**
> - Hidden key conflict: already fixed by the other session in `2f65919` (conflict is checked before `step.After`).
> - Seem still open, not confirmed by a mutation on HEAD: no test that a storage error gives 500 and not 503 (`server.go`; my grep found no `StatusInternalServerError` in provider tests); payload comparison tested only for the body (`store.go`, `original != m`); no test for the logging rule in the provider; ambiguous HTTP faults 500/502/504 never sent in a test; random `FAULT_*` rates not tested as applied.
> - Minor: non-UTF-8 key or very long `campaign_id` gives 500 instead of 400; section 9 contract table has no 422 row; `PUT /admin/scripts` silently accepts trailing text.
> These are findings to report, not to fix.
>
> ## 6. All user messages
> 1. The research request (Go, TDD, concurrency, Postgres, code review, debugging, verification, Claude API, LLM evals, Vue/frontend, E2E; inspect installed skills; compare four approaches; prioritized shortlist with links). Constraint verbatim: "this session is strictly for research and decision making. do not install anything, modify repository files or change existing configurations without my approval." (Approval was then given for option A only.)
> 2. "Tool loaded." followed in the same turn by: "One of your commands was slow. From now on, make slow commands finish sooner. Still run every test and check you normally would, just as often, including the slow ones. Split slow commands, such as test suites, into parts that don't depend on each other and run them at the same time in one tool call. When you write a script to check or measure something, make it finish in about a minute, unless you need a longer run to get a reliable answer. Don't save time in a way that could overload the computer, damage the user's project, or make the results less reliable. Before deleting something you didn't create, look at what it contains, and ask first if it holds anything the user didn't mention. Still ask for authorization when you normally would, and keep working if the user asked you to."
> 3. The option A message, quoted in full in section 1.
>
> **Project rules from AGENTS.md that apply to this work (verbatim):** "Never squash, amend, rebase or force-push. The history is part of the submission." / "Never commit `.env`, API keys or personal data." / "Never make a paid API call without the owner's approval. This includes `make eval` and single test requests." / "Do not edit the content of files in `ai-sessions/`, except to mask secrets and personal data." / "Make small commits, each with one purpose and a message that explains why." / "Update `docs/ARCHITECTURE.md` and this file in the same commit as the change that affects them." / "Code, comments, documentation and commit messages are in English." The user's email and personal details are private and must not go to outside services. The user has not asked for a commit.
>
> ## 7. Pending Tasks
> - Add the two short references (AGENTS.md command row, ARCHITECTURE.md layout line).
> - Final review of the diff and clean-up of my scratch copies (`baseline`, `skilltest`, `docs.vlXH` in `/private/tmp/claude-501/s/431129033897/scratchpad`; created by me or for my tests).
> - Close with `mcp__ccd_turn__wrap_up`, then the closing message.
>
> ## 8. Current Work
> Plan list shown to the user (5 steps): 1 check state, 2 permission rules, 3 write skill (done); step 4 "Test the rules and the skill's steps" is in progress; step 5 "Review the final diff" is pending.
>
> I had just refined SKILL.md and checked HEAD. Another session is actively working in the same checkout (now phase 3, delivery): it has untracked `migrations/00005_delivery.sql` and `migrations/delivery_test.go`, which are not mine. At the last check AGENTS.md and ARCHITECTURE.md had no uncommitted changes; the other session may edit them again.
>
> I was considering confirming the open findings on the latest commit with mutations (500→503, compare only `Body`, log the payload), run in parallel in separate temporary clones, about 30 s in total. This is optional and would also exercise step 5 of the refined skill.
>
> ## 9. Optional Next Step
> Last stated to the user: "When its report arrives I'll compare it with the baseline, fix any unclear wording, and then add the short references in `AGENTS.md` and `ARCHITECTURE.md`." and "Separately, I'm checking whether its findings still hold on the latest commit."
>
> So: optionally run the three parallel mutations on HEAD in temporary clones; re-check `git status`, then add the two one-line references; read the final SKILL.md and diff once; remove my scratch copies; call `wrap_up` (likely question: whether to commit these files, as nothing is committed yet) and report the result, including the open phase 2 test gaps, the untested `ask` rules, and that the refined skill wording was not re-run.
>
> If you need specific details from before compaction (like exact code snippets, error messages, or content you generated), read the full transcript at: ~/.claude/projects/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d.jsonl
> Continue the conversation from where it left off without asking the user any further questions. Resume directly — do not acknowledge the summary, do not recap what was happening, do not preface with "I'll continue" or similar. Pick up the last task as if the break never happened.
>
> The messages after this summary are the most recent messages from before compaction, kept verbatim. The summary was written without seeing them, so something it says has not happened yet may already have happened in them.

## Claude (2026-12-30)

The new wording sorted every recorded case as intended. The four unusable results are now "inconclusive", M4 is no longer a false positive, the 160-character limit counts as a real gap, and F1 to F5 each got a different type.

It also showed three spots to tighten:
- **Harmless changes:** there is no label for a mutation that another layer makes harmless.
- **Temporary tests:** a failure that comes only from a temporary test isn't named as inconclusive.
- **Second inconclusive try:** the skill doesn't say where to report it.

I'll fix these together with whatever the full phase 3 review finds, which is still running. Nothing is committed yet.

## User (2026-12-30)

<task-notification>
<task-id>ab182fea728e0374f</task-id>
<tool-use-id>toolu_01C6EjoaSffWjgS8jytVQKC3</tool-use-id>
<output-file>/private/tmp/claude-501/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tasks/ab182fea728e0374f.output</output-file>
<status>completed</status>
<summary>Agent "Classify cases, new wording" finished</summary>
<note>A task-notification fires each time this agent stops with no live background children of its own. The user can send it another message and resume it, so the same task-id may notify more than once.</note>
<result>This agent's report was delivered to you as a message from "ab182fea728e0374f" (its SubagentHandback call). Read it there; it is not repeated here.
</result>
<usage><subagent_tokens>63326</subagent_tokens><tool_uses>2</tool_uses><duration_ms>33791</duration_ms></usage>
</task-notification>

## Claude (2026-12-30)

The full review shows the refined skill works on real code: it replayed all four old surviving mutations and kept type separate from severity. It also found unclear wording, which I'm fixing now. Then I'll rerun the recorded cases on the final text, with extra cases for the new wording.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "done": [
>   1,
>   2,
>   3
>  ],
>  "start": 4
> }
> ```

> **Result**
> ```
> Plan updated: step 4 of 5 is in progress.
> ```

> **Tool call: `Bash`** Tighten the unclear wording and extend the recorded cases
> ```
> S=/private/tmp/claude-501/s/431129033897/scratchpad && cmp .claude/skills/phase-review/SKILL.md $S/new-skill.md && echo "unchanged since my last edit" && python3 - <<'E'
> p='.claude/skills/phase-review/SKILL.md'
> s=open(p).read()
> def r(a,b):
>     global s
>     assert s.count(a)==1,a[:60]
>     s=s.replace(a,b)
> r('is resolved only when its replay in step 5 is caught.','is resolved only when its replay in step 5 is caught. List commits between the end of that review and `<base-commit>` as not reviewed.')
> r('or a documented contract, and move them by one step. Skip formatting and anything the phase did not touch.','or a documented contract, and move them just past the point where the guarantee fails. Skip formatting and anything the phase neither touched nor relies on.')
> r('`git diff` must show only this change.','`git status --short` and `git diff` must show only this change.')
> r('''   - **Survived:** the full suite ran and passed, and the change really breaks the invariant. If another layer still enforces it, this mutation proves nothing, so mutate that layer instead.
>    - **Inconclusive:** anything else, such as a build, format, setup or network error, a timeout or crash outside the assertion, an unrelated failure, or a run that matched no test. Correct the cause and try once more. If the failure may be chance, run the same test on the clean commit.
>
> Delete the clone after the last one.
> ''','''   - **Survived:** the full suite ran and passed, and the change really breaks the invariant.
>    - **Inconclusive:** anything else, such as a build, format, setup or network error, a timeout or crash outside the assertion, an unrelated failure, a failure only in a temporary test, a run that matched no test, or a change that is harmless because another layer still enforces the invariant.
>
> An inconclusive mutation is neither evidence nor a finding. Correct the cause, or mutate the layer that enforces the invariant, and try once more. If the failure may be chance, run the same test on 
> [... 1326 more characters left out]
> ```

> **Tool call: `Agent`**
> ```
> {
>  "description": "Classify cases, final wording",
>  "subagent_type": "general-purpose",
>  "prompt": "First run `ls /private/tmp/claude-501/s/431129033897/scratchpad/final-skill.md` and `grep -c M11 /private/tmp/claude-501/s/431129033897/scratchpad/cases.md`; if either is missing or 0, wait 10 seconds and check again. Then read only these two files: the review instructions /private/tmp/claude-501/s/431129033897/scratchpad/final-skill.md and the recorded results /private/tmp/claude-501/s/431129033897/scratchpad/cases.md . Do not run anything else, load other skills or read other files. Apply the instructions exactly as written to the recorded results.\n\nReturn: a table for mutations M1 to M11 (what the Proof column would say, what the reviewer must do next, whether it is a finding, whether it counts towards the five); a table for observations F1 to F5 plus any mutation that is a finding (type and severity with a one-sentence reason); the status of P1 and how `bbb2222` is reported; and what goes under \"Not verified\". If the instructions do not define something, write \"not defined\" and do not invent it. Finish with any place where the instructions were ambiguous for these cases."
> }
> ```

> **Result**
> ```
> unchanged since my last edit
>       87    1130 .claude/skills/phase-review/SKILL.md
>  .claude/skills/phase-review/SKILL.md |  56 ++++++++++-----
>  internal/delivery/checks.go          |  48 +++++++++----
>  internal/delivery/checks_test.go     | 127 +++++++++++++++++++++++++++++++++--
>  internal/delivery/worker.go          |   7 +-
>  internal/delivery/worker_test.go     | 103 +++++++++++++++++++---------
>  internal/provider/faults_test.go     |  31 +++++++++
>  internal/provider/server_test.go     |  42 ++++++++++++
>  scripts/test.sh                      |   1 +
>  8 files changed, 348 insertions(+), 67 deletions(-)
>  M .claude/skills/phase-review/SKILL.md
>  M internal/delivery/checks.go
>  M internal/delivery/checks_test.go
>  M internal/delivery/worker.go
>  M internal/delivery/worker_test.go
>  M internal/provider/faults_test.go
>  M internal/provider/server_test.go
>  M scripts/test.sh
> ?? internal/delivery/limits_test.go
> ?? internal/provider/log_test.go
> ?? internal/systemtest/worker_test.go
> ?? scripts/check-databases.sh
> Choose at most five invariants from step 2 where a silent break would do the most harm. Start with those whose test is missing or looks weak. Include limits that enforce a business rule, a safety guarantee or a documented contract, and move them just past the point where the guarantee fails. Skip formatting and anything the phase neither touched nor relies on. Replays of surviving mutations from a previous review come first and do not count towards the five.
>
> For each mutation, in t
> [... 1885 more characters left out]
> ```

> **Result**
> ```
> Async agent launched successfully. (This tool result is internal metadata — never quote or paste any part of it, including the agentId below, into a user-facing reply.)
> agentId: a69192b2a142f763f (internal ID - do not mention to user. Use SendMessage with to: 'a69192b2a142f763f', summary: '<5-10 word recap>' to continue this agent.)
> The agent is working in the background. You will be notified automatically when it completes. You know nothing about its results until that notification arrives — do not report, assume, or predict them; continue other work or respond to the user in the meantime.
> Do not duplicate this agent's work — avoid working with the same files or topics it is using.
> output_file: /private/tmp/claude-501/-Users-mfurkan-mfy-projects-Smart-Campaign-Composer/b8ac5f5b-f949-461d-beb9-9730b586c67d/tasks/a69192b2a142f763f.output
> Do NOT Read or tail this file via the shell tool — it is the full subagent JSONL transcript and reading it will overflow your context. If the user asks for progress, say the agent is still running; you'll get a completion notification.
> ```

## Claude (2026-12-30)

The wording fixes are in, and the skill is now 87 lines. The last check is running: the same recorded cases plus five new ones, judged with the final text.

The other session has uncommitted changes in the delivery and provider code, so I'll commit only the skill file once this check passes.

## Claude (2026-12-30)

The final wording handled all 16 recorded cases as intended, including the replay, the second inconclusive try and the commit between two reviews. I'm making two last small clarifications it pointed to, then committing only the skill file.

> **Tool call: `mcp__ccd_turn__update_plan`**
> ```
> {
>  "advance": true
> }
> ```

> **Result**
> ```
> Plan updated: step 5 of 5 is in progress.
> ```

> **Tool call: `Bash`** Apply two clarifications and commit only the skill file
> ```
> set -e; cd ~/mfy_projects/Smart-Campaign-Composer; F=.claude/skills/phase-review/SKILL.md; S=/private/tmp/claude-501/s/431129033897/scratchpad
> cmp $F $S/final-skill.md
> python3 - <<'E'
> p='.claude/skills/phase-review/SKILL.md'
> s=open(p).read()
> def r(a,b):
>     global s
>     assert s.count(a)==1,a
>     s=s.replace(a,b)
> r('List commits between the end of that review and `<base-commit>` as not reviewed.','List commits after the end of that review, up to and including `<base-commit>`, as not reviewed.')
> r('or a change that is harmless because another layer still enforces the invariant.','or a change that does not really break the invariant, for example because another layer still enforces it.')
> open(p,'w').write(s)
> E
> git diff --check -- $F; head -6 $F; wc -lw $F
> old=$(git rev-parse HEAD); idx=$(git diff --cached --name-status); wt=$(git status --short | grep -v phase-review)
> cat > $S/msg <<'E'
> chore: make the evidence of the phase review stricter
>
> The first review of several phases showed where the instructions could give a
> wrong result. A failed run counted as proof even when no assertion failed, and
> temporary tests could stay in the clone and influence later mutations.
>
> Mutations are now caught, survived or inconclusive, and each one starts from
> the clean pinned commit. The review also replays surviving mutations of a
> previous review, compares both sides of contracts between phases, includes
> limits that enforce a rule, and gives every finding a type next to its
> severity.
> E
> git commit -q --only -F $S/msg -- $F
> echo "== commit"; git log --format='%h %p %s' -2; echo "previous HEAD $(git rev-parse --short $old)"; git show --stat --format= HEAD
> [ "$idx" = "$(git diff --cached --name-status)" ] && echo "index unchanged"; [ "$wt" = "$(git status --short)" ] && echo "other session's files unchanged"; git status --short
> ```

> **Result**
> ```
> ---
> name: phase-review
> description: Use when an implementation phase is finished and the owner wants evidence before accepting it.
> argument-hint: "[base-commit] [previous-review]"
> disable-model-invocation: true
> ---
>       87    1138 .claude/skills/phase-review/SKILL.md
> == commit
> 48835f6 743a062 chore: make the evidence of the phase review stricter
> 743a062 ee3e671 docs: mark phase 3 as complete
> previous HEAD 743a062
>  .claude/skills/phase-review/SKILL.md | 56 +++++++++++++++++++++++++-----------
>  1 file changed, 40 insertions(+), 16 deletions(-)
> index unchanged
> other session's files unchanged
>  M internal/delivery/checks.go
>  M internal/delivery/checks_test.go
>  M internal/delivery/worker.go
>  M internal/delivery/worker_test.go
>  M internal/provider/faults_test.go
>  M internal/provider/server_test.go
>  M scripts/test.sh
> ?? internal/delivery/limits_test.go
> ?? internal/provider/log_test.go
> ?? internal/systemtest/worker_test.go
> ?? scripts/check-databases.sh
> ```

> **Tool call: `mcp__ccd_turn__wrap_up`**
> ```
> {
>  "recap": "The six phase-review refinements are committed locally as 48835f6, which contains only the skill file. A trial review of phase 3 at 743a062 says not ready: no broken delivery rule, but seven mutations survived. The stop on a failing baseline is still untested."
> }
> ```

> **Result**
> ```
> Nothing is pending, so the app draws no box; the recap is the session's status. Your closing message is your answer to the user: write it now, as the last thing you say this turn.
> ```

## Claude (2026-12-30)

All six refinements are in, and [phase-review](.claude/skills/phase-review/SKILL.md) is committed locally as `48835f6`. The commit contains only that file and is not pushed. The skill grew from 63 to 87 lines.

## What changed
1. **Mutation results:** each is caught, survived or inconclusive. "Caught" needs a quoted assertion failure from a committed test. Inconclusive results get one retry, then go under "Not verified".
2. **Previous review:** you can pass one as a second argument. Its findings are rechecked and its surviving mutations replayed, on top of the five.
3. **Contracts between phases:** the review reads both sides, including code from earlier phases.
4. **Limits:** limits that enforce a rule, guarantee or documented contract now count. They are moved just past the point where the guarantee fails.
5. **Clean start:** each mutation starts from a hard reset to the pinned commit, and only committed tests count as evidence.
6. **Finding types:** your five types, separate from severity.

I also added one retry of the first full test run if it fails without a failed test, for example because of Docker.

## What I tested
| Scenario | Result |
|---|---|
| Leftover temporary tests | The old cleanup left 3 of 4 files, and their failures made a surviving mutation look caught. The new one left none, and the mutation correctly survived. |
| 8 recorded mutations | The old wording had no result for four of them and gave one false positive. The new wording handled all eight. |
| 16 recorded cases, near-final wording | All classified as intended |
| Full review of phase 3 with the phase 2 findings | Worked from start to finish and replayed all four old survivors |

## What I did not verify
- The stop on a failing baseline was never triggered.
- The full review ran before the last wording fixes. Two small clarifications came after every test.
- Each wording was judged only once, and I wrote the recorded cases myself.

## Trial review of phase 3
At `743a062` the verdict was **not ready to accept**. It found no broken delivery rule, but 7 of 9 mutations survived. I haven't rechecked these results myself:
- **Still open from phase 2:** `500` versus `503`, the payload comparison and the random fault rates. The logging gap is closed.
- **New test gaps:** waiting for running work at shutdown, the permit lifetime, the lease length and the 30-minute retry deadline.
- **Design gap:** one locked message can stop a worker's periodic checks.

The other session has uncommitted changes in these areas, so some of this may already be fixed. I didn't touch or review them.

## Left over
- `AGENTS.md` still shows only `[base-commit]` for the command. I left it alone because it was outside this task.
- My test copies are still in `/private/tmp/claude-501/s/431129033897/scratchpad` and are safe to delete.

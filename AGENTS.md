# AGENTS.md

Smart Campaign Composer turns a marketer's brief into an audience and SMS/email content with Claude, waits for human approval, then sends through a mock provider and shows progress live.

**Current state: backend and frontend are merged and frozen. The live text and the demo tools are not built. A campaign goes from the brief to the last message in the browser, with the mock or with Claude. The automated tests use a local server instead of Claude (`internal/testclaude`). By hand, three briefs were run twice with the real Claude Haiku 5.5, and the API accepted our schemas.** Update this line as the project grows.

## Read first

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): how the system works. Read the section for the area you are changing.
- [DECISIONS.md](DECISIONS.md): why. Read the entry before proposing an alternative to something already decided.

## Commands

Add a command here only after running it successfully.

| Command | Purpose |
|---|---|
| `docker compose up --build` | Run everything. The application is on <http://localhost:8088>, the API under `/api` |
| `docker compose down -v` | Stop and delete all data |
| `make test` | Full test suite. Needs only Docker and Make |
| `make test ARGS="-run Seed -v"` | Extra arguments for `go test`. A pattern with several names needs inner quotes, as shown in the README |
| `npm test` in `web/`, after `npm ci` | Tests of the web application. `make test` does not include them |
| `npm run types` in `web/` | Generates the types of the frontend. Needed after every change of `api/openapi.yaml`, also of a description, or `npm test` fails |
| `/phase-review [base-commit]` | Evidence report at the end of a phase. Only the owner starts it, in Claude Code |

`make loadtest` and `make eval` were cut. See "Not done" in the architecture.

## Rules that must not be broken

Breaking one of these is a bug even if all tests pass.

**LLM**
- LLM output is untrusted. Parse it strictly, reject unknown fields, and never build SQL from it.
- Consent and `ALL_CUSTOMERS` never appear in an LLM schema.
- Customer records are never sent to the LLM.
- A Claude error never falls back to the mock.

**Approval**
- Only the approval endpoint creates messages, in the same transaction that approves the campaign.
- Approval compares the full submitted payload with the stored state, not only the version.

**Delivery**
- Every HTTP request to the provider needs a rate limit permit, including retries.
- The attempt row is committed before the request is sent.
- Consent and destination are checked on every claim.
- The message ID is the idempotency key and never changes. Neither does the payload.
- An unknown result is never recorded as `failed` or `skipped`. A later `503` or `429` does not make an ambiguous message unambiguous.
- A result is written only if `claim_no` still matches.
- A result changes the circuit breaker only if `circuit_no` still matches. A test permit that is not used is given back.
- `internal/delivery` never imports `internal/llm`. `internal/provider` imports no other internal package.

**Logging**
- Never log sensitive payloads or customer data: names, phone numbers, emails, message text, briefs, LLM prompts and responses, or API keys. Log identifiers, counts and error codes instead.

## LLM use and cost

- Always use the mock LLM during development and in automated tests.
- Never make a paid API call without the owner's approval. This includes `make eval` and single test requests.
- Keep the holdout cases separate. Never use them for prompt tuning or model selection, only for the final report on the chosen configuration.

## Easy mistakes in this project

- `len(s)` counts bytes in Go. Normalize to NFC and count code points.
- Go's HTTP client can silently resend requests that carry an `Idempotency-Key`. This must stay disabled in the provider client.
- Do not use SQL `now()` in segment queries. Pass the reference time. Limiter and lease queries do use the database clock.
- `segment.Rule{}` is not "all customers". A rule that cannot be turned into SQL is an error. Never leave a condition out, because that makes the audience larger.
- LLM output is read with `segment.ParseSegment` or `ParseParts`. `segment.Parse` and `ParseJSON` can return "all customers" and must not appear in `internal/llm`.
- Only text the marketer typed is evidence for an offer. The label of a clicked option was written by the LLM.
- `jsonb` changes the order of fields and the spaces. Never compare stored JSON as text. Parse it, and compare conditions with `segment.SameConditions`, rules with `Rule.Equal`. A test about stored data must go through real Postgres: writing and reading JSON in Go changes nothing and hides the bug.
- An analysis after the first round never decides alone. Pass it through `Decisions.protect`, or a condition that the LLM forgot makes the audience larger.
- `delivery` must not import `campaign`, because that package imports `llm`.
- Money is whole kuruş in Go and `numeric` in Postgres, never a float.
- SQL `now()` is the start of the transaction, also after waiting for a lock. Take the reference time of a snapshot with `locked.now`, after the lock.
- Change a campaign only through `Service.change`, which locks it. Check status and version before anything else, and for a result of the LLM the ID with `waitsFor`.
- Two statements in one transaction can see different data. Counts and members of a snapshot must come from one statement.
- Count and send the result of `content.Personalize`, never a text that was put together in another way. The lengths would differ.
- "yüzden" is not "yüzde", "%30 indirim yarına kadar" is not an upper limit, and "%30 - 3 gün" is not a range. Add an example to `TestPercentages` before changing how percentages are found.
- Numbers in words ("yüzde elliye") are only read for suggestions, never as proof. The list is short on purpose. If a number is not certain, there is no suggestion: "yüzde elli bir üründe" is 51, or 50 on one product.
- Store the basis of a text from the start of its generation, together with the text. The basis at the end can be another one.
- Do not hold a database connection or transaction while waiting or during an HTTP call.
- Do not put the permit query and the claim in one transaction.
- A cancelled context also cancels the cleanup. Store results and give permits back with `cleanUp`, which has its own time limit. Steps that share one time limit must run at the same time, or a blocked one uses up the time of the others.
- A worker that is frozen in a transaction keeps its row locks until Postgres ends the idle transaction after 5 seconds. A query that works through many rows must use `SKIP LOCKED`.
- `WriteTimeout` and nginx buffering break SSE.
- Whatever changes a campaign must call `notify` after the commit, or nobody who watches it sees the change. `Service.change` does this.
- The answer to a request and an event both come from `Service.View`. Do not read a part of a campaign in another way: `read_at` would not fit.
- A test that counts the queries waiting for a lock must first wait for the texts, because storing one takes the same lock.
- `docker compose up --build` can silently keep old containers, and then a new migration does not run. Run `docker compose down` first.
- Pass the API key to the Anthropic SDK explicitly, together with `WithoutEnvironmentDefaults`. Otherwise it looks for other credentials, and with a key it still reads `ANTHROPIC_BASE_URL`, which could send the key to another address.
- Read an answer of Claude only if it stopped with `end_turn`. A refused or cut off one can look like valid JSON.
- The output of Claude follows the order of the properties in the schema. A Go map loses it, so the schemas are written as text.
- Check the current SDK documentation before writing Claude API code. Do not rely on memory.

## How to work

- Work in small steps that can be reviewed. Before a step, say briefly what will change.
- Work in the agreed implementation phases. At the end of each phase, stop for the owner's review and do not start the next one without approval.
- If a decision looks wrong or a requirement is unclear, say so before writing code around it.
- Do not add dependencies, services or features that are not in the architecture without asking.
- Prefer simple Go: standard library, explicit SQL and small functions. Add an interface only for a concrete reason, such as a second implementation, a test boundary or a dependency we expect to replace.

## Tests

- Every rule above needs a test that fails when the rule is broken.
- Write the failure case, not only the success case.
- For critical rules, write the failing test first and check that it fails for the expected reason.
- At the end of each phase, run the full test suite, not only the new tests. That is `make test` and `npm test` in `web/`.
- Tests use real Postgres, never the internet, and wait for conditions instead of sleeping.
- Keep the seed data deterministic and internally consistent. For example, no customer has an event from before their signup. A new kind of data needs a test for its consistency.
- Never weaken, skip or delete a failing test to make the suite pass. Find the cause.
- Report results as they are. Say what was not run or not verified.

## Git and documentation

- Make small commits, each with one purpose and a message that explains why.
- Never squash, amend, rebase or force-push. The history is part of the submission.
- Never commit `.env`, API keys or personal data.
- Update `docs/ARCHITECTURE.md` and this file in the same commit as the change that affects them.
- When a decision changes, update its entry in `DECISIONS.md` and keep the earlier choice under "What changed".
- Do not edit the content of files in `ai-sessions/`, except to mask secrets and personal data.
- Code, comments, documentation and commit messages are in English.

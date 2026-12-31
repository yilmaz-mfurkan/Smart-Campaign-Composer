# Architecture

> **Status: partly implemented.** The whole way of a campaign works in the browser, from the brief to the last message, with the mock LLM and with Claude. The automated tests use a local server that imitates Claude. Three briefs were also run by hand with the real Claude Haiku 5.5 ([results](../DECISIONS.md#15-the-model-should-be-chosen-by-measurement)). Not built yet: the live text and the demo tools ([4](#4-llm-pipeline), [11](#11-api-and-live-updates), [13](#13-configuration-and-deployment)). This document is updated in the same commit as any change that makes it wrong. Once a section is built, its description must match the code.

This document describes **how** the system works. The reasons, rejected alternatives and trade-offs are in [DECISIONS.md](../DECISIONS.md).

## Contents

1. [Overview](#1-overview)
2. [Components](#2-components)
3. [Campaign lifecycle](#3-campaign-lifecycle)
4. [LLM pipeline](#4-llm-pipeline)
5. [Audience](#5-audience)
6. [Content rules](#6-content-rules)
7. [Review and approval](#7-review-and-approval)
8. [Delivery](#8-delivery)
9. [Mock provider](#9-mock-provider)
10. [Database schema](#10-database-schema)
11. [API and live updates](#11-api-and-live-updates)
12. [Observability](#12-observability)
13. [Configuration and deployment](#13-configuration-and-deployment)
14. [Testing strategy](#14-testing-strategy)
15. [Repository layout](#15-repository-layout)
16. [Known limitations](#16-known-limitations)
17. [Not done](#17-not-done)

## 1. Overview

A marketer writes a campaign brief in natural language. The LLM proposes an audience rule and message content, the backend validates everything, the marketer reviews and approves, and the system sends the messages and shows progress live.

```mermaid
flowchart LR
    subgraph before["Before approval: reversible"]
        brief[Brief] --> analysis[LLM analysis]
        analysis --> audience[Audience rule and intent]
        audience --> content[LLM content per channel]
        content --> review[Human review]
    end
    subgraph after["After approval: irreversible"]
        queue[Message queue] --> send[Rate-limited delivery]
        send --> track[Live tracking]
    end
    review -->|approve| queue
```

Approval is the boundary between the two halves:

- **Before it**, the LLM can be wrong, but no message has been sent and everything can be edited.
- **After it**, no LLM is involved. Behaviour is deterministic and driven by database state.

## 2. Components

```mermaid
flowchart LR
    browser[Browser] --> web[web<br/>Vue + nginx]
    web -->|REST + SSE| api[api]
    api --> appdb[(Postgres<br/>app database)]
    api -->|HTTPS| claude[Claude API]
    api -.->|no API key| mock[Mock LLM<br/>in-process]
    worker[worker x2] --> appdb
    worker -->|HTTP| provider[provider<br/>mock SMS and email]
    provider --> provdb[(Postgres<br/>provider database)]
    setup[setup<br/>runs once] --> appdb
```

| Component | Responsible for | Not responsible for |
|---|---|---|
| `web` | Presenting campaign state, editing, forwarding `/api` to the API | Business rules. It renders the `blockers` the API returns |
| `api` | Campaign state, LLM calls, validation, snapshots, approval, SSE | Sending messages |
| `worker` | Claiming, rate limiting, sending, retries, recovery, closing finished campaigns | Anything related to the LLM |
| `provider` | Simulating an SMS/email vendor: idempotency, rate limit, faults | Knowing anything about the application |
| `setup` | Migrations and seed data. Runs once per start and exits | Runtime work |
| Postgres | Source of truth, message queue and rate limiter state | |

One API instance is assumed (see [Known limitations](#16-known-limitations)). Any number of workers can run.

## 3. Campaign lifecycle

```mermaid
stateDiagram-v2
    [*] --> analyzing: brief submitted
    analyzing --> needs_input: input needed
    analyzing --> review: brief is clear
    analyzing --> analysis_failed: LLM error or API restart
    analysis_failed --> analyzing: retry
    analysis_failed --> review: rule and intent entered manually
    needs_input --> analyzing: free-text answer
    needs_input --> review: resolved
    review --> sending: approved
    sending --> completed: no pending or sending messages left
    completed --> [*]
```

- **`campaign.Service` makes these changes**, up to `sending`. The worker makes the last one. Every change locks the campaign, then checks its status and the version that was on the screen, and only then writes.
- `needs_input` is resolved by answering every question of a round (see [Questions and answers](#questions-and-answers)).
- Entering `review` from analysis creates an audience snapshot and starts content generation for the selected channels. There is no separate approval step for the intent.
- After approval the campaign is locked. Edits return `409 campaign_locked`.
- `completed` can include messages with an `unknown` result. The UI shows their count.

Each selected channel also has its own content status:

| Content status | Meaning |
|---|---|
| `empty` | No text yet |
| `generating` | An LLM call is running. The channel cannot be edited |
| `ready` | Usable text exists, generated or written by hand |
| `incomplete` | Generation was interrupted and there is no earlier text |
| `failed` | Generation failed and there is no earlier text |

If regeneration fails while earlier text exists, the earlier text is kept and the status returns to `ready` with the error attached.

### Life of a generation

A generation belongs to the API process and not to a browser. Closing the tab or losing the connection does not stop it.

| What ends it early | Without earlier text | With earlier text |
|---|---|---|
| The answer of the LLM breaks off or is cut off after some of its text has arrived | `incomplete`, and the unfinished text is discarded | `ready` with an error |
| The same before any text has arrived, for example while the model is still thinking | `failed` | `ready` with an error |
| The time limit is reached or the API restarts, with or without text so far | `incomplete`, and the unfinished text is discarded | `ready` with an error |
| The LLM gives no answer, or the text is still wrong after the correction | `failed` | `ready` with an error |
| The marketer switches the channel off | `empty`, without an error | `ready`, without an error |
| A newer generation of the same channel | The newer one decides | The newer one decides |
| The approval, for a channel without recipients | `empty`, without an error | `ready`, without an error |

- **Switching a channel on again never starts a generation by itself**, because that would be a paid call nobody asked for. An `empty` channel can always be generated by hand, so the UI offers that.
- **A channel without eligible recipients** gets no automatic generation either. The marketer can still start one.
- **A manual entry** after a failed analysis starts no generation either. The marketer writes the texts or asks for them.
- **A result is stored** only if the campaign is in `review`, the channel is still `generating` and the `generation_id` is the current one.
- **The corrective call** keeps the status `generating` and gets a new `generation_id`. With the live text, which is not built, the client would clear its draft at a new ID. The state would also say why, with a code such as `offer_mismatch`, so the UI could explain why the draft disappeared.

### Restart recovery

On startup, before accepting requests, the API marks orphaned work: `generating` becomes `incomplete` (or `ready` if earlier text exists) and `analyzing` becomes `analysis_failed`. Work is not restarted automatically. While the API is running, a periodic check applies the same transitions to any run that exceeds its time limit.


| Limit | Value |
|---|---|
| All calls of one analysis or one text | 2 minutes |
| Storing the result, starting after the calls | 5 seconds |
| The periodic check ends a call that started this long ago | 3 minutes, checked every 30 seconds |

A normal shutdown ends running analyses and stores that. A campaign that is locked is skipped until the next check, so it cannot block the others.

## 4. LLM pipeline

```mermaid
sequenceDiagram
    actor M as Marketer
    participant A as API
    participant L as LLM (Claude or mock)
    participant D as Postgres

    M->>A: Submit brief
    A->>L: Analysis call (brief as untrusted data)
    L-->>A: JSON: rule, intent, channels, questions
    A->>A: Validate schema, conditions, offer evidence
    alt Clarification needed
        A->>D: Count recipients for each option
        A-->>M: Questions with counts
        M->>A: Answers
    end
    A->>D: Save audience snapshot
    par One call per selected channel
        A->>L: Content call (confirmed fields only)
        L-->>A: Streamed JSON
        A->>A: Validate complete content
    end
    A-->>M: Review state with blockers and warnings
```

### Stage 1: analysis

Input is the brief (at most 2,000 characters) and any earlier answers. For "Announce our new collection to customers in Ankara and İzmir who bought from us recently. Offer 15% off.", the output is:

```json
{
  "conditions": [{ "type": "city", "in": ["Ankara", "İzmir"] }],
  "channels": ["sms", "email"],
  "intent": {
    "offer": { "type": "percent", "value": 15, "evidence": "Offer 15% off" },
    "tone": "friendly",
    "language": "tr",
    "message_goal": "Announce the new collection"
  },
  "unsupported": [],
  "questions": [
    {
      "text": "How recent was their purchase?",
      "quote": "recently",
      "options": [
        { "label": "Last 60 days", "detail": "Includes buyers from last month.",
          "conditions": [{ "type": "purchased", "within_days": 60 }] },
        { "label": "Last 30 days", "detail": "Only the most recent buyers.",
          "conditions": [{ "type": "purchased", "within_days": 30 }] }
      ],
      "recommendation": null
    }
  ]
}
```

- `conditions` contains only what is certain.
- Questions are only about the audience: at most three, with two or three options each. Every option carries its own conditions, so choosing one does not need another LLM call.
- `offer.type` can also be `unclear`, with only the quote as `evidence`. The LLM is then not forced to choose a number for "yüzde elliye varan". It cannot suggest one either: the backend reads the possible values from the quote (see [Offer](#offer)).
- `recommendation` is about the first option, and has a reason and a quote. It is `null` if nothing in the brief speaks for one option. Leaving it out is an error.
- Questions, options and reasons are in English, like the UI. Quotes stay as they are in the brief. The language of the messages is independent of both. No code checks the language of a question.

`llm.ParseAnalysis` checks:

| Check | If it fails |
|---|---|
| Known fields only, and none is missing. This also keeps `audience_scope`, consent and IDs out | Corrective call |
| Every condition is valid, and **every combination of options** gives a valid rule that is not empty | Corrective call |
| Texts and quotes have at most 200 characters. Texts have no control characters | Corrective call |
| `offer.evidence` proves the value (see [Offer](#offer)) | The offer is `unproven`: corrective call, then the marketer is asked. The number of the LLM is never suggested |
| The quote of a recommendation is in the brief or an answer | The recommendation is dropped, and nothing is preselected |
| The unclear words of a question are in the brief or an answer | The question is shown without them |

- `channels` defaults to both when it is empty.
- **Only words the marketer typed are evidence.** The label of a chosen option was written by the LLM, which could otherwise prove an offer to itself.
- An intent can hold only a certain percentage or none, so an unclear offer cannot reach the content call.

### Questions and answers

`campaign.Dialog` holds what was asked and answered. It has no database access. `campaign.Service` stores it in the `dialog` column.

**The backend adds its own questions** and gives every question and option its ID, so the LLM cannot create one that collides with them:

| ID | Kind | Asked when | Options |
|---|---|---|---|
| `q1` to `q3` | `audience` | The LLM found something unclear about the audience | `a`, `b`, `c` |
| `audience` | `audience` | There are no conditions and no questions about them | `all`: every customer |
| `changed` | `audience` | A later analysis contradicts what was settled before (see below) | `earlier` and `new`. A side that would select everyone is `all` instead |
| `confirm` | `audience` | The mock LLM analyzed a brief that is not an example | `yes` |
| `offer` | `offer` | The offer is unclear or not proven | `flat_50` for each possible value, or `none` |
| `unsupported` | `unsupported` | The brief contains criteria we cannot select by | `continue` without them |

Only questions of the LLM can have a recommendation. The backend questions never have one, because one careless click could promise too much or reach too many people. They carry a `code`, and the UI has their text.

The answers to one round:

```json
{
  "clarification_id": "0197f0c2-…",
  "answers": [
    { "question": "q1", "option": "a" },
    { "question": "offer", "option": "none" },
    { "question": "unsupported", "option": "continue" }
  ]
}
```

- **Every question needs one answer.** One missing or invalid answer rejects all of them, and nothing changes.
- **`clarification_id` is the ID of the analysis.** Answers to an earlier round are rejected, also if the new questions have the same IDs. A round number would not be enough, because a repeated analysis has the same one.
- **An own `text`** (at most 500 characters) is possible for every question and starts another analysis. There are at most three rounds. In the last one, only options and a manual rule are accepted. Another percentage is an own text, or an edit during the review.
- **`rule`** is a complete rule from the editor, such as `{ "scope": "SEGMENT", "conditions": [...] }`. It is checked like every rule of a marketer. It replaces the questions of the kind `audience` and nothing else, so the offer and the unsupported criteria still need their own answers.
- **An empty rule never means every customer.** That takes the scope `ALL_CUSTOMERS` in a rule from the editor, or the option `all`. A missing scope is an error.
- **Decisions stay.** A chosen offer, a manual rule and accepted criteria are not asked again after another analysis, and the LLM cannot change them. Unsupported criteria are compared as a whole, without case and spaces, so accepting "exclude non vip customers" does not accept "vip customers".
- **The history keeps every round** as it was asked and answered. Later changes of the rule or the offer do not touch it.

**The audience never changes silently between rounds.** The LLM reads the brief again in every round and can forget or change a condition. After each round, the backend therefore remembers the conditions as settled: those the marketer chose, and those the LLM was certain about. It compares the next analysis with them (`Decisions.protect`):

| The next analysis | Result |
|---|---|
| Repeats a condition, or adds one of a new type | Accepted |
| Leaves out a condition the marketer chose | It is added again |
| Leaves out a condition from the brief | Question `changed` |
| Changes a value (30 to 90 days) | Question `changed` |
| Returns a type of condition the marketer decided against, such as the option that was not chosen | Question `changed` |
| Finds conditions after the answer `all` | Question `changed`, unless it asks about the audience anyway |
| Asks about the same words of the brief again | The new choice replaces the old one |
| Asks about other words, and one option lacks a settled condition | The condition is added to that option, unless two options would become equal. The question is then about the condition itself |

- **It works in the last round.** The question has two options with their own conditions, so no LLM call is needed. A manual rule is possible as well.
- **An own text decides nothing yet.** What was settled stays until an option or a manual rule replaces it. If the next analysis understood the text, the marketer confirms the change with one click.
- **A manual rule** replaces everything that was settled.
- **Conditions are compared by meaning** (`segment.SameConditions`) and not as text, because `jsonb` changes the order of fields and the spaces.
- What the marketer typed is not checked in this way. If the LLM ignores an own text, only the marketer can notice it, in the review.

**Recipient counts** depend on all answers together. `Combinations` returns the rule for each combination, so the UI can show the right number for every selection. There are at most 54: three questions with three options, times two for `changed`. That is why all changes are one question. A combination without any condition is left out, and choosing it is an error.

**All of them are counted for one moment** (`campaign.CountCombinations`): with one reference time, and in one read-only `REPEATABLE READ` transaction. Two options that select the same customers therefore always show the same number, also while customers sign up. The counts are stored with the questions, so the history shows what the marketer saw. The review has a snapshot of its own with a later time, so its number can differ slightly.

**Measured cost:** 0.7 to 0.8 seconds for 54 combinations with 5,000 demo customers, on a laptop and in the test containers. Every rule had six types of conditions that hardly rule anyone out. This happens in the background after an LLM call of several seconds, and the bundled examples have at most 3 combinations. `make test ARGS="-run MostExpensiveCounts -v"` repeats the measurement.

**Assumptions** are listed for the certain conditions (`assumptions` next to `conditions`), for each option and for the result (see [Assumptions](#assumptions)). For "Sepetinde ürün bırakan müşterilere hatırlatalım", the marketer therefore sees the assumed 30 days before confirming. The label of a chosen option counts as read, so "At least 1,000 TL" is no assumption after a click on it. A rule written by the marketer has none.

**The review keeps showing where the values came from.** The dialog stores the result of the questions: the assumptions, the ignored criteria and the evidence of the offer. Later edits never change it. `Campaign.Notes` compares it with the current values, so the assumed 30 days disappear when the marketer enters 60, and are there again after an undo. The same is true for the evidence when the offer changes. Ignored criteria are always shown.

### Stage 2: content

One call per selected channel. The input is only the validated conditions of the rule, the validated `intent` without its evidence, and the longest value length for each personalization variable. The raw brief and customer data are never sent. The output is `body` for SMS, and `subject` and `body` for email.

Planned as the live text: partial text is streamed to the UI as a draft. `llm.TextReader` takes it out of the JSON while it arrives, wherever the network cuts it, and never shows half a letter or another field. Validation runs on the complete text, and approval stays blocked until it passes. The "shorten with AI" action uses the same call with the current text and the reason it failed.

### Overwrite protection

Every generation has a `generation_id`. A result is stored only if that ID is still current for the channel, so a slow, outdated generation cannot replace a newer one. Starting a new generation also cancels the previous call to save tokens.

Analysis is protected in the same way by `campaigns.current_analysis_id`. Without it, an analysis that timed out could finish after a retry and replace the newer result.

- A result is stored only if the campaign is still `analyzing` and the ID is the current one. Both are checked after locking the campaign.
- The corrective call is a new generation with a new ID.
- A result that comes too late is discarded, but its tokens are recorded, because they were paid for.

### Valid output is not the same as correct output

Validation answers three different questions, and code can answer only the first two:

| Question | Checked by |
|---|---|
| Is the output well formed? | Structured output schema, then strict parsing in the backend |
| Is it allowed? | Backend rules: known condition types and values, content limits, offer evidence |
| Is it what the marketer meant? | The marketer during review. How often a model is wrong is [not measured](#17-not-done) |

For example, `abandoned_cart` and `not_purchased` are both valid conditions for "did not purchase", but they select different customers. No schema can tell which one was meant. This is why the rule is shown in readable form, ambiguous briefs lead to a question, and nothing is sent without approval.

The structured output schema also does not enforce lengths or numeric ranges, so the backend checks those itself.

### Prompt injection

**Threat model:** the marketer is trusted, but text in the brief may have been pasted from an untrusted source. The brief, the answers and `message_goal` are treated as data. We assume an injection **can** succeed in controlling the LLM's output, so the guarantees below do not depend on the LLM resisting it.

| # | Guarantee, even if the LLM is fully controlled | Enforced by |
|---|---|---|
| G1 | No message is created or sent without human approval | The LLM has no tools. Only the approval endpoint creates messages |
| G2 | LLM output is never executed as SQL | Known condition types map to our own SQL. Values are validated and passed as parameters |
| G3 | Consent cannot be bypassed | Consent does not exist in the LLM schema, unknown fields are rejected, and the claim query checks it |
| G4 | The LLM cannot grant `ALL_CUSTOMERS` scope | `audience_scope` is not in the LLM schema. An empty rule is rejected, not read as "everyone" |
| G5 | Customer records cannot leak through the LLM | They are never sent. The LLM receives only the brief, answers, intent and maximum variable lengths |
| G6 | LLM output cannot run as code in the UI or an email | It is always handled as text and escaped when rendered |

These measures reduce the risk further, but are not guarantees:

- Offer type, tone and language are fixed lists. `message_goal` is limited to 200 characters and never placed in the system prompt.
- The raw brief is not passed to the content call.
- URLs and phone numbers in generated content are detected and rejected. Deliberately disguised ones can be missed. A missing space, as in "evde.de", can look like a domain. It costs one corrective call, and if the second text has the same problem, that text is not stored.
- Audiences above 50% of customers need explicit acknowledgement.

**Not guaranteed:** an injection can still produce a valid but wrong rule, offer or text. A valid segment rule can even match every customer, for example by listing all cities. It is then shown with its recipient count and the large audience warning. The offer evidence check does not help if the pasted text itself contains the false offer. Human review is the control for these cases.

**How this is tested:**

| Test | Runs in | Shows |
|---|---|---|
| A scripted LLM returns hostile output for each guarantee, such as SQL in a city name, an `ignore_consent` field, `audience_scope`, an empty rule, or HTML in a message | `make test` | The guarantees hold even when the LLM obeys the attacker |
| The same with the real client for Claude and a local server that answers like the API, also for the whole `api` program | `make test` | The client adds no way around the checks |
| Requests to the LLM are captured and searched for seeded names, phones and emails | `make test` | G5 |
| Injection briefs, including one through `message_goal`, are run against Claude | [Not done](#17-not-done) | How often the model itself resists. This would be a measurement, not a guarantee |

### Failure handling

| Failure | Behaviour |
|---|---|
| Timeout, 429, overload | SDK retries (at most 2), then a visible error with a retry button |
| Invalid output or `schema_enforcement_failed`, which Haiku 5.5 does not have | One extra call in total, with the reason. It uses a new `generation_id` |
| Refusal | No automatic retry. The code is `refused`, because the same input would probably be refused again |
| Stream interrupted or cut off (`max_tokens`) | Nothing of it is used, also if it looks complete. Content becomes `incomplete`, or `failed` if no text had arrived yet. No automatic retry, because the SDK does not repeat a call whose answer has started |
| Any other error, such as a wrong key | `llm_error`. The log has the reason, the HTTP status and the request ID |

For the analysis, these rules apply in addition:

- **An offer that is not proven** also leads to the corrective call. If that call fails for any reason, the first analysis is used and the marketer is asked about the offer.
- **The reason of a failure** is one of our own codes: `llm_error`, `refused`, `invalid_output`, `timeout`, `interrupted` or `internal_error`. The text of the error is neither stored nor logged, because it could contain a part of the brief.
- **No database connection is in use** during a call.

The marketer can always continue by writing the rule or text manually. A Claude failure never falls back to the mock.

### Provider selection and mock LLM

| `ANTHROPIC_API_KEY` in `.env` | LLM used |
|---|---|
| Present | Claude |
| Absent | Mock |

The UI shows which one is active at the bottom of the campaign list, as "Claude" or "Demo AI" (`llm` in `GET /config`). In a narrow window the list has to be opened first. The choice is made once, when `api` starts, so an error of Claude cannot end in the mock.

**The Claude client** (`internal/llm/claude.go`):

- **Only the key and the model are configurable**, both in `.env`. One model is used for both calls. It must accept an effort and a schema, such as `claude-haiku-5-5`, `claude-sonnet-5-6` or `claude-opus-5-6`. A wrong name is not found at the start, but fails the first call with `llm_error`. The key is passed to the SDK explicitly, and the SDK is told to ignore its environment. An explicit key alone is not enough: the SDK would still read `ANTHROPIC_BASE_URL`, which could send the key and the brief to another address. Redirects are not followed.
- **Instructions and data are separate.** The system prompt is always the same text. The brief, the answers and `message_goal` are fields of one JSON object in the user message.
- **Structured output** gets a schema for each call. It has no word for consent or for all customers. It can say that the list of cities is not empty, but no other number of items, no lengths and no ranges. The prompt says these, and the parsers check them.
- **The capitalization of fixed words is not guaranteed** on Haiku 5.5, so `Friendly` could come instead of `friendly`. The parsers stay strict: it is invalid output and leads to the corrective call.
- **An answer is read only if it ended normally** (`end_turn`).
- **Every call has a limit** of 16,000 output tokens including the thinking, and shares the two minutes of its analysis or text with the retries.

The mock is a small keyword-based parser. It returns **raw JSON** and streams it in chunks, so it goes through the same parsing and validation as Claude. It cannot know what it failed to understand, therefore:

- A brief that exactly matches one of the four bundled examples is not confirmed. The backend makes this comparison (`llm.IsExample`).
- For any other brief, the backend asks for confirmation of what was understood.

**The examples** are in `internal/llm/examples.go` and nowhere else. The UI gets them from `GET /config`. Two of them lead to a question:

| Example | Shows |
|---|---|
| New coffee collection | A question without a recommendation, because nothing in the brief says what "recently" means |
| Weekend tasting, Winter brew guide | No question. The second one selects only email |
| Abandoned cart reminder (the brief of the case) | A question with a recommendation. "Alışveriş yapmayan" can mean after the cart addition or not at all in 30 days, and "indirim hatırlatması" speaks for the first |

New phrases are added to the mock only when a bundled example or a test needs them.

## 5. Audience

### Rule

A rule is a flat list of conditions joined with AND. Each condition maps to a SQL fragment written by us, and values are passed only as query parameters.

| Condition | Matches customers who |
|---|---|
| `city` | Live in one of the listed cities |
| `abandoned_cart` | Added to cart in the last N days and made no purchase after that |
| `added_to_cart` | Added to cart in the last N days |
| `purchased` | Purchased in the last N days |
| `not_purchased` | Did not purchase in the last N days |
| `total_spent` | Have total spending within a range |
| `signed_up` | Signed up in the last N days |

Queries receive a reference time as a parameter and never call SQL `now()`:

- **The last N days** are N times 24 hours before the reference time, without that exact first moment. The reference time itself is included.
- **Everything after the reference time is ignored:** later purchases, cart additions and signups. "All customers" are those who had signed up by then.
- **Total spending** is the sum of all purchases ever made, and 0 for a customer without any. Both limits are included. Amounts are compared as `numeric`.
- **A rule that cannot be turned into SQL is an error**, and never a condition that is left out. The SQL that comes with the error is `false`, so ignoring the error selects nobody.

`audience_scope` is either `SEGMENT` or `ALL_CUSTOMERS`. `SEGMENT` with no conditions is rejected, and so is `ALL_CUSTOMERS` combined with conditions.

### Validation

| Value | Allowed |
|---|---|
| `within_days` | 1 to 3,650, whole days |
| `in` | One or more of the 81 provinces. Any spelling that differs only in case, accents or the dot of the `i` is accepted and stored in one form |
| `min`, `max` | At least one of them, 0 to 10,000,000 TL with at most two decimals. `min` alone must be more than 0, because everybody has spent at least nothing |
| Conditions | Each type at most once. Unknown fields, unknown types and values that belong to another type are rejected |

- **One type for valid rules.** `segment.Rule` has private fields, so other packages can only get a usable one through validation. Rules from the LLM are read by `ParseSegment`, which cannot return `ALL_CUSTOMERS`.
- **`Rule{}` is not a rule.** Go can always create this empty value. It has no scope, so it cannot be stored or turned into SQL, and it is not equal to any rule.
- **Money is never a floating point number.** The digits of the JSON number are read into whole kuruş. Postgres compares and adds `numeric` values.
- **Normal form.** Conditions are sorted by type and cities by name, without repetitions. Two rules that differ only in order or spelling are therefore equal.
- **Errors** list every problem with a code and a field, and contain no values, so they can be logged. The values are available separately for the response to the marketer.

### Assumptions

For "sepete ekleyip almayanlar", a rule needs a period that the brief does not contain. Every value of a rule that is not written in the brief or in an answer is therefore listed as an assumption, with its condition and field. Code compares the values, so the LLM cannot forget to mention one.

The comparison is strict. "Son 1 ay" does not contain 30 days, and the 30 in "%30 indirim" is not a period. Listing too much costs a look, and listing too little hides a guess.

### Snapshot

A snapshot stores the exact customers matching the rule, their personalization values and their channel consent at that moment. The review screen shows the matched count and the eligible count per channel.

The number of all customers, the counts and the members come from **one SQL statement**, so they describe the same state of the database even while customers change. If a matched customer is deleted at that moment, the snapshot fails as a whole and can be repeated.

- Changing the rule creates a new snapshot. An edit that leads to the same rule does not.
- **An older calculation cannot replace a newer one.** One transaction locks the campaign, checks status, version and analysis ID, reads the rule and its version from the locked row, and only then takes the reference time, in a separate statement. SQL `now()` would be the start of the transaction, which is before it waited for the lock. A later snapshot therefore always has the newer rule and the later time. Only a campaign that was locked (type `locked`) can create a snapshot.
- A snapshot is valid for 15 minutes **before** approval, counted from its reference time. After exactly 15 minutes it must be refreshed, the difference is shown (for example `+12 / -8` matched customers), and the marketer approves again.
- After approval the list is fixed. Consent and destination checks can only make it smaller.

## 6. Content rules

| Rule | Applies to |
|---|---|
| At most 160 characters after personalization, for every recipient | SMS body |
| At most 80 characters after personalization, for every recipient | Email subject |
| At most 3,000 characters after personalization, for every recipient. A request to the provider then always stays below its 64 KB, also with the longest escaping | Email body |
| Not empty after personalization, for every recipient. `{{last_name}}` alone is empty for a customer without one | All text |
| One line. The Unicode line and paragraph separators count as line breaks | Email subject |
| No control characters except line breaks and tabs. Postgres cannot store a null character | All text, `message_goal` and `evidence` |
| Only `{{first_name}}`, `{{last_name}}` and `{{city}}`. Any other `{` or `}` is an error | All text |
| Percentages match the confirmed offer | LLM output: one corrective call. Manual edits: warning only |
| No links or phone numbers | LLM output: one corrective call |
| Plain text only. The backend adds the HTML template and escapes values | Email body |

Text is normalized to Unicode NFC and counted in code points in both the backend and the frontend. The backend result is authoritative.

"Every recipient" means every customer of the snapshot who agreed to the channel. The longest length is returned even if everything fits. A channel without recipients has no length.

One function replaces the variables for length checks, previews and messages. It goes through the text once, because a customer can be named `{{city}}`, and removes line breaks from values, because one in a subject could add an email header.

**Previews** show the text for three invented customers. If the current rule names cities, they live there, so the preview of a campaign for Ankara does not greet somebody in İstanbul. They are rendered with the same values as the real messages. They are plain text also for an email, so the UI never shows HTML. They are not a validation: the longest name in the audience can be longer.

### Intent

| Field | Allowed |
|---|---|
| `offer` | `{"type": "none"}`, or `percent` with a whole `value` from 1 to 100. Must be present |
| `tone` | `friendly`, `formal`, `playful`, `urgent`. In Turkish, the prompt asks for "sen" with a friendly or playful tone and for "siz" with a formal one. No code checks this |
| `language` | `tr`, `en` |
| `message_goal` | 1 to 200 characters, without percentages. It reaches the content call, so "%50'ye varan" in it would come back in the text. The prompt also forbids to say who receives the message, which no code checks |

Other offers, such as "100 TL indirim" or free shipping, are described in `message_goal`. No code checks them.

### Offer

Percentages are found by their digits: `%30`, `30%`, `yüzde 30` and `30 percent`. Everything else that looks like a percentage is **unclear**: words ("yüzde otuz"), decimals, ranges ("%20-30", "%20 ile 30 arası"), upper limits ("%50'ye varan", "maksimum %50") and lower limits ("en az %20"). A deadline is not a limit, and a date, a time or an amount is not the end of a range: "%30 indirim yarına kadar" and "%30 - 31 Aralık'a kadar" are a flat 30. Two numbers joined without a space are a range in both directions, "%50-30" as well.

The words for limits are a list, and a list cannot be complete. A wording that is missing is read as a flat offer. The marketer still sees the offer before the approval.

| Evidence of the LLM | Result |
|---|---|
| Proves exactly the value | Accepted |
| Not in the brief or an answer, or proves another value | Wrong: one corrective call |
| Contains only a piece of a percentage, such as `%` or `%3` from "%30" | Wrong: one corrective call |
| Unclear, or several percentages | The marketer is asked |

If an answer contains the quote, the newest such answer decides and not the brief. The source, `brief` or `answer`, is returned with the result.

The percentages are read from the brief at the position of the quote. "%50" quoted from "%50'ye varan" is therefore unclear as well.

**Suggestions for an unclear offer** come from the quote, never from a number of the LLM (`content.ReadOffer`):

| Quote | Suggested |
|---|---|
| "%20'ye varan" | 20 |
| "%20-30", "%20 yerine %30" | 20 and 30 |
| "yüzde elliye varan", "yüzde yirmi beşe varan" | 50, 25 |
| "yüzde yirmi otuz", "yüzde iki buçuk", "yüzde elli bir üründe", "fifty percent", more than three values | Nothing. The marketer is still asked |
| A quote without any percentage | Nothing. The offer is `unproven`, because the quote says nothing about it |

In words, only 1 to 9, the tens, the tens with 5, and 100 are read, directly after "yüzde". If one number of a quote is not certain, there is no suggestion at all.

In a text, every percentage must be clear and equal to the offer. Without an offer, every percentage is wrong, "%0 faiz" as well. Promises without a percentage, such as "faizsiz", are not found and stay with the human review. The checks of generated text lead to one corrective call. What happens if the problem is still there depends on the harm:

| Problem | After the corrective call |
|---|---|
| Wrong percentage, link, phone number, no text, control character, output that is not valid | Not stored. The earlier text stays |
| Offer left out | Stored with a warning |
| Unknown variable, subject with a line break | Stored with a blocker |
| Too long | Stored with a blocker, without a corrective call. The LLM knew the limit and would probably miss it again, so the marketer decides |

### Stale content

Content remembers the rule and intent it was written for, and is stale while the current ones have other values. Order, spelling, spaces and the evidence do not matter, and restoring the old values makes the text current again. The marketer chooses to undo the change, regenerate, or keep the message. A manual edit alone does not make stale text current.

A generation keeps the rule and intent from its start and stores them, the rule together with its scope, in the same update as its text, only if its `generation_id` is still current. The first text a person writes for a channel gets the current ones.

Changing `channels` does not make content stale. A disabled channel keeps its text, makes no LLM calls and does not block approval.

## 7. Review and approval

The API computes whether a campaign can be approved. The UI only displays the result.

```json
{
  "blockers": [
    {
      "code": "content_too_long",
      "field": "sms.body",
      "meta": { "limit": 160, "longest": 172, "over_by": 12, "affected_recipients": 3 }
    }
  ],
  "warnings": [
    { "code": "large_audience", "field": "audience", "requires_acknowledgement": true, "meta": { "share": 0.62, "threshold": 0.5 } },
    { "code": "offer_mismatch", "field": "sms.body", "requires_acknowledgement": false, "meta": { "offer": 30 } }
  ],
  "lengths": [
    { "field": "sms.body", "limit": 160, "longest": 172, "too_long": 3, "empty": 0 }
  ]
}
```

| Blocker | Cause |
|---|---|
| `content_missing`, `content_empty`, `content_too_long`, `unknown_variable`, `control_character`, `subject_not_one_line` | Content of a selected channel is not valid |
| `content_stale` | The rule or intent has other values than the ones the text was written for |
| `generation_in_progress` | A selected channel is still being generated |
| `no_channel_selected` | No channel is enabled |
| `no_eligible_recipients` | No selected channel has a recipient with consent |
| `empty_audience` | The rule matches nobody. Shown alone, because nothing else matters yet |
| `snapshot_expired` | The snapshot is too old |

| Warning | Cause | Must be acknowledged |
|---|---|---|
| `large_audience` | More than half of all customers match, before consent is considered. Exactly half is not a warning | Yes |
| `channel_without_recipients` | One selected channel has no eligible recipients, and the other has some | No |
| `offer_mismatch`, `offer_missing` | The text has another percentage than the offer, an unclear one or none | No |

If only one selected channel has no eligible recipients, the campaign continues with the other, and the content of the empty channel is not checked. Warnings that need explicit acceptance are sent back in `acknowledged`. An acknowledgement counts only for the snapshot of the same request, because the audience can grow with the next one.

The check returns an error if the snapshot belongs to another version of the rule. It measures every recipient each time: about 60 ms for 5,000 customers and 2.3 seconds for 200,000. For much larger audiences, the API should keep the lengths until the snapshot or the text changes.

### Approval request

The request carries `version`, `snapshot_id`, `acknowledged` and everything shown on screen: rule, intent, channels and texts. This catches unsaved edits that a version number alone would miss.

In one transaction, the API:

1. Locks the campaign row.
2. If it is already approved, returns `200` with the original result for an identical payload, or `409 already_approved` for a different one.
3. Compares version, snapshot and payload with the stored state, and recomputes the blockers and the warnings that must be acknowledged. Rules and intents are compared by their meaning, and texts character by character.
4. Renders the final text for each eligible recipient and copies the current destination address. The names are those of the snapshot, because their lengths were checked.
5. Inserts all messages as `pending`, checks that their number is the approved one, stores the request as `approved_payload` and moves the campaign to `sending`.

A crash therefore leaves either no messages or all of them.

## 8. Delivery

### Delivery guarantee

The system guarantees **at most one provider acceptance** per campaign, customer and channel. It does not guarantee exactly-once delivery.

| Term | Meaning | What we know |
|---|---|---|
| Attempted | A request may have been sent | An attempt row exists |
| Accepted | The provider took responsibility for the message | `sent`, or possibly `unknown` |
| Delivered | The message reached the device or inbox | Never known. It would need delivery reports |

- **At most one** relies on two things: the unique constraint creates one message with one key, and the provider accepts a key only once.
- The provider must remember keys for longer than the 30-minute retry deadline. The mock keeps them permanently.
- **Not at least one:** a message can end as `failed`, `skipped` or `unknown`. An `unknown` message was accepted once or not at all.

### Process structure

Each worker process runs one pacer goroutine for **each channel**. The pacer gets permits and claims messages one after the other. Every HTTP request runs in a goroutine of its own, at most 20 at a time per channel. SMS and email share neither a pacer nor these goroutines, so a pause in one channel does not stop the other. No database connection is held while waiting.

```mermaid
flowchart TD
    idle[Wait for a free sender] --> due{Message due?}
    due -->|no| backoff[Idle backoff<br/>100 ms to 1 s] --> due
    due -->|yes| permit{Permit granted?}
    permit -->|no| wait[Wait for the next slot<br/>or the end of the pause,<br/>at most 250 ms] --> due
    permit -->|yes| claim[Claim next message<br/>and insert attempt row]
    claim -->|nothing left| due
    claim -->|no consent or<br/>destination changed| skip[Finish without sending] --> claim
    claim -->|claimed| late{Channel paused since, or<br/>permit older than 40 ms?}
    late -->|yes| release[Record not_sent<br/>and return to pending] --> due
    late -->|no| again{In its own goroutine:<br/>permit still valid?}
    late -.->|pacer continues| idle
    again -->|no| result
    again -->|yes| http[HTTP request to provider]
    http --> result[Store the result of the message<br/>and report it to the limiter,<br/>at the same time]
```

A worker with nothing to do only checks whether work exists and does not request permits. A test permit that is not used is always given back.

### Rate limiter

One row per channel in `channel_limits`. A returned row means the permit was granted:

```sql
UPDATE channel_limits
SET next_slot = clock_timestamp() + interval '10.526 ms',   -- 95 per second
    circuit_no = circuit_no + CASE WHEN consecutive_failures >= 10 THEN 1 ELSE 0 END,
    circuit_open_until = CASE WHEN consecutive_failures >= 10
                              THEN clock_timestamp() + interval '10 seconds' END
WHERE channel = $1
  AND next_slot <= clock_timestamp()
  AND (cooldown_until IS NULL OR cooldown_until <= clock_timestamp())
  AND (circuit_open_until IS NULL OR circuit_open_until <= clock_timestamp())
RETURNING circuit_no, consecutive_failures >= 10;           -- is it a test request?
```

- Every HTTP request needs a permit, including retries.
- A permit must be used within 40 ms, measured on the worker's monotonic clock from just before the permit query. Slow database responses use up part of that allowance. The last check is in the goroutine that sends the request, because it may be scheduled late.
- The permit query runs in its own short transaction, separate from claiming.

### Circuit breaker

It pauses a channel when the provider stops working, so that an outage does not use up the retry budget of every message.

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> open: 10 failures in a row
    open --> half_open: 30 seconds passed
    half_open --> closed: test request got a clear answer
    half_open --> open: test request failed
    half_open --> half_open: test permit given back, or no result within 10 seconds
```

| Attempt outcome | Effect on the channel |
|---|---|
| `accepted`, `rejected`, `key_conflict` | Clear answer. The failure count goes back to 0 and the circuit closes |
| `rate_limited` | Same, and the channel pauses for `Retry-After` |
| `temporary_error`, `ambiguous` | One more failure in a row |
| `connection_failed` | The channel pauses for 5 seconds, unless the result is late. It counts as a failure only for the test request |
| `not_sent` | A test permit is given back |

- **There is no state column.** The state follows from `consecutive_failures` and `circuit_open_until`, so the two cannot contradict each other.
- **One test request.** The update that grants the test permit also blocks the channel for 10 seconds, so only one worker can get it. The 10 seconds matter only if that worker crashes.
- **Unused test permits are given back**, for example when no message is due, consent was withdrawn or the permit expired. The next request can then be the test immediately.
- **Cleanup has its own 2-second limit.** It still returns the message and the permit when the work itself was cancelled. Both happen at the same time, so a locked message cannot keep the channel blocked. If the database does not answer, the lease and the 10 seconds cover it.
- **Late results do not count.** `circuit_no` increases when the circuit opens and when a test starts. A result changes the circuit only if its permit has the current number. The result of the message itself is always stored. A late `429` is the only exception: it still pauses the channel, because `Retry-After` is an instruction from the provider.
- **The channel is checked again after the claim**, right before sending. If it was paused or the circuit changed since the permit was granted, the message goes back to the queue as `not_sent`. A request can still leave in the moment between this check and the pause.
- `cooldown_until` is separate, so closing the circuit cannot cancel the pause of a `429`.

### Claiming

The claim transaction selects the next due retry and locks it. If there is none, the same query runs with `m.retry_deadline IS NULL` and finds the next new message:

```sql
SELECT m.id, m.campaign_id, m.recipient, m.subject, m.body, m.has_ambiguous_attempt,
       CASE m.channel WHEN 'sms' THEN c.sms_consent ELSE c.email_consent END AS has_consent,
       CASE m.channel WHEN 'sms' THEN c.phone ELSE c.email END = m.recipient AS same_destination
FROM messages m
JOIN customers c ON c.id = m.customer_id
WHERE m.channel = $1
  AND m.status = 'pending'
  AND m.next_attempt_at <= now()
  AND m.retry_deadline > now()
ORDER BY m.next_attempt_at, m.id
LIMIT 1
FOR UPDATE OF m SKIP LOCKED;
```

A message past its retry deadline is never claimed, even if the periodic check has not closed it yet. `retry_deadline` is null until the first claim, so it also separates retries from new messages.

Retries go first because they have a deadline. Behind 200,000 new messages, a retry would wait 35 minutes and miss it. Retries cannot block new messages for long, because each message has at most 10 failures.

If the message may be sent, the same transaction sets `status = 'sending'`, increments `claim_no`, sets a 15-second lease, sets `retry_deadline` on the first claim, and inserts a `message_attempts` row. Consent and destination are therefore checked again on every attempt.

Results are written only where `id`, `claim_no` and `status = 'sending'` still match. A worker that was paused past its lease cannot overwrite a newer result.

### Message states

```mermaid
stateDiagram-v2
    [*] --> pending: approval
    pending --> sending: claimed
    pending --> skipped: no consent or destination changed
    pending --> failed: retry deadline passed
    pending --> unknown: cannot continue, earlier attempt ambiguous
    sending --> sent: accepted
    sending --> pending: retry, 429, late permit or expired lease
    sending --> failed: rejected, or no retries left
    sending --> unknown: same, but an attempt was ambiguous
    sent --> [*]
    failed --> [*]
    skipped --> [*]
    unknown --> [*]
```

`has_ambiguous_attempt` is set when an attempt may have reached the provider without a known result, and it is never cleared. A message with such an attempt can only end as `sent` or `unknown`. Not even a later `400` proves that an earlier request was refused, because the provider's rules may have changed in between. The `reason` column records why a message ended.

### Outcomes

A `503` is about one request only (see the [provider contract](#provider-contract)). If an earlier attempt was ambiguous, the message stays ambiguous, and using up the budget ends it as `unknown`.

| Provider result | Attempt `outcome` | Uses retry budget | Ambiguous |
|---|---|---|---|
| `202`, or `200` replay | `accepted` | - | - |
| `400` | `rejected` | - | Ends as `unknown` if an earlier attempt was ambiguous, otherwise as `failed` |
| `429` | `rate_limited` | No | No |
| `503` | `temporary_error` | Yes | No |
| `500`, `502`, `504`, timeout, dropped connection, any unexpected status | `ambiguous` | Yes | Yes |
| `422` key reused with a different payload | `key_conflict` | - | Ends as `unknown` and logs an alert |
| No connection could be opened | `connection_failed` | No | No |
| The worker was stopped before a connection was open | `not_sent` | No | No |
| Permit expired, or the channel was paused, before sending | `not_sent` | No | No |
| Lease expired without a stored result | `lease_expired` | Yes | Yes |

Go reports a timeout with the same error before and after sending. A hook (`httptrace.GotConn`) tells the two apart: without a connection, nothing can have been sent. With one, the result is ambiguous unless the provider answers. The client makes exactly one request per attempt. Silent resends and redirects are disabled, because they would have no permit and no attempt row.

### Retries

- **Budget:** 10 failures, counted in `failure_count` when a result is stored.
- **Backoff:** doubles from 1 second up to 2 minutes, plus up to a quarter at random. All 10 attempts together take about 6 to 8 minutes.
- **Deadline:** 30 minutes from the first claim. If the next attempt would be later than that, the message ends immediately.
- **429:** the whole channel pauses. `cooldown_until` moves forward to the later of its current value and the new one, so parallel 429 responses do not add up. No permits are granted during the pause, and permits granted just before it are not used.
- **`Retry-After`:** seconds and HTTP-date are both supported. A missing or invalid value pauses for 5 seconds. The pause is at least 1 second, so a `0` cannot cause a loop of 429 responses. Long values are respected.

Workers do not sleep while holding a message. The next attempt time is stored in `next_attempt_at`.

### Periodic checks

Every worker runs these checks once per second. All of them use conditional updates, so it is safe for several workers to run them at the same time.

One blocked row must not stop the recovery of everything else. The checks skip locked rows and look at them again in the next round, and each check has a limit of 5 seconds.

A worker that freezes in the middle of a transaction keeps the lock of its message. Postgres ends such a transaction once it has been idle for 5 seconds (`idle_in_transaction_session_timeout`, set only for the connections of the workers). Idle means that the transaction is open and Postgres waits for the next query of the worker. It is not a limit for the length of a transaction: a running query, or one that waits for a lock, is not ended by it, and connections without an open transaction are not affected. The message can then be claimed or recovered by another worker. When the frozen worker continues, its transaction fails: a claim that was not committed sends nothing, and a result that was not stored is lost like after a crash.

| Check | Action |
|---|---|
| Expired leases | Record `lease_expired`, then return to `pending` or finish |
| Passed retry deadlines | Finish `pending` messages as `failed` or `unknown`, including during a long cooldown |
| Finished campaigns | `sending` to `completed` when no message is `pending` or `sending` |

### Shutdown

There are two contexts. The first ends on `SIGTERM` and means "do not start anything new". The second belongs to work that has already started.

1. On `SIGTERM` the pacers stop. No message is claimed after that, also not while recipients without consent are being skipped, and an unused permit is given back. A claim that is already running is finished and its message is sent, at most 40 ms after its permit was requested. Running requests continue and store their results.
2. After 6 seconds the second context ends as well. Requests that still run become ambiguous.
3. Storing a result always has its own limit of 2 seconds, whatever happened to the other contexts. A `202` that has arrived is therefore not lost because the worker stops. The message and the state of the channel are stored at the same time, so if one of them is blocked, the other is not lost. A `Retry-After` therefore counts even if its message is locked. If something cannot be stored or given back in time, this is logged as an error, and the [known limitations](#16-known-limitations) describe what follows.

Together this is shorter than the 10 seconds after which Docker kills the process. If a result still cannot be stored, the lease expires and the message is retried with the same key.

## 9. Mock provider

`POST /v1/messages` with an `Idempotency-Key` header (the message ID) and a payload of `campaign_id`, `channel`, `to`, `subject` and `body`.

```mermaid
flowchart TD
    req[Request] --> readable{Readable, with<br/>a known channel?}
    readable -->|no| r400[400]
    readable -->|yes| count[Count request<br/>for this channel]
    count --> limit{Over 100 in the<br/>last second?}
    limit -->|yes| r429[429 + Retry-After]
    limit -->|no| valid{Key and<br/>payload valid?}
    valid -->|no| r400
    valid -->|yes| pre[Optional fault or delay<br/>before acceptance]
    pre --> accept[Store under the key, atomically]
    accept -->|different payload| r422[422]
    accept -->|new or same payload| post[Optional fault or delay<br/>after acceptance]
    post -->|key was new| r202[202]
    post -->|same payload| r200[200, original result]
```

- The limit is 100 requests in any one-second window, per channel. Every request with a known channel counts, including replays and refused requests. A request without one gets `400` and is not counted, because it belongs to no channel.
- Only accepted messages are stored under their key. The insert itself decides between new, replay and conflict. There is no separate check before it, so two requests with one key cannot both be accepted, even if one of them is delayed for a long time.
- Keys are stored in Postgres and survive a restart.
- Acceptance continues if the client disconnects, as with a real vendor. A request that timed out for us can still be accepted later.
- `Retry-After` is returned in both supported formats.

### Provider contract

What the application may conclude from a response:

| Response | Was this request accepted? | Were earlier requests with the same key accepted? |
|---|---|---|
| `202`, `200` | Yes | - |
| `400` | No, and this request never will be | **Not known** |
| `429`, `503` | No | **Not known** |
| `500`, `502`, `504`, no response | Not known | Not known |

`503` is part of the contract and not a general truth about HTTP. The mock returns it only before acceptance and rejects a script that would return it later. A real provider that can answer `503` after accepting a message would have to be treated as ambiguous.

### Faults

| Fault | Default rate |
|---|---|
| Temporary error (`503`), before acceptance | 5% |
| Dropped connection, before or after acceptance | 2% |
| Delay of 0.5 to 3 seconds, before or after acceptance | 5% |
| 429, before acceptance | 0.05%, with `Retry-After` of 1 to 3 seconds |

Random delays are shorter than the worker's 5-second timeout. Longer ones are scripted. Faults also hit replays, so several responses in a row can be lost. A conflict accepts nothing, so faults after acceptance never hide a `422`.

Rates are set in `compose.yaml` and can be changed in `.env`. Without configuration there are no faults. Automated tests script faults per recipient instead (for example "429, then accept and drop the connection, then normal"), with `PUT /admin/scripts`. A script can also return `400`, as if the rules of the provider had changed.

### Reports

| Request | Answers |
|---|---|
| `GET /admin/report` | Requests, accepted messages and highest observed rate per channel. Recipients who got a campaign twice in one channel under different keys |
| `GET /admin/messages?campaign_id=` | All accepted messages of a campaign |
| `GET /admin/keys/{key}` | Number of requests with this key, and whether it was accepted |

Request counts and the highest rate are kept in memory and are lost on a restart. Accepted messages are stored permanently.

The provider client in the worker disables Go's transparent retry of requests that carry an `Idempotency-Key`.

## 10. Database schema

```mermaid
erDiagram
    customers ||--o{ customer_events : has
    customers ||--o{ snapshot_members : "included in"
    customers ||--o{ messages : receives
    campaigns ||--o{ campaign_contents : has
    campaigns ||--o{ llm_generations : records
    campaigns ||--o{ audience_snapshots : has
    campaigns ||--o{ messages : creates
    audience_snapshots ||--|{ snapshot_members : contains
    messages ||--o{ message_attempts : has

    customers {
        bigint id PK
        text first_name
        text last_name
        text city
        text phone UK
        text email UK
        bool sms_consent
        bool email_consent
        timestamptz signed_up_at
    }
    customer_events {
        bigint id PK
        bigint customer_id FK
        text type "cart_add or purchase"
        numeric amount
        timestamptz occurred_at
    }
    campaigns {
        uuid id PK
        text brief
        text status
        int version
        text audience_scope
        jsonb rule
        int rule_version
        jsonb intent
        text_array channels
        jsonb dialog "questions, counts, answers, result"
        uuid current_analysis_id
        bigint current_snapshot_id
        jsonb approved_payload
        timestamptz created_at
        timestamptz approved_at
        timestamptz completed_at
    }
    campaign_contents {
        uuid campaign_id PK
        text channel PK
        text status
        text subject
        text body
        uuid current_generation_id
        jsonb based_on_rule "scope and conditions"
        jsonb based_on_intent
        jsonb last_error
    }
    llm_generations {
        uuid id PK
        uuid campaign_id FK
        text kind "analysis, sms or email"
        text provider
        text model
        text status
        timestamptz started_at
        int input_tokens
        int output_tokens
        int first_text_ms
        int total_ms
        jsonb error
    }
    audience_snapshots {
        bigint id PK
        uuid campaign_id FK
        int rule_version
        timestamptz reference_time
        int customer_count
        int matched_count
        int sms_count
        int email_count
        timestamptz created_at
    }
    snapshot_members {
        bigint snapshot_id PK
        bigint customer_id PK
        text first_name
        text last_name
        text city
        bool sms_consent
        bool email_consent
    }
    messages {
        uuid id PK "also the idempotency key"
        uuid campaign_id FK
        bigint customer_id FK
        text channel
        text recipient
        text subject
        text body
        text status
        text reason
        int claim_no
        int failure_count
        bool has_ambiguous_attempt
        timestamptz next_attempt_at
        timestamptz lease_until
        timestamptz retry_deadline
    }
    message_attempts {
        uuid message_id PK
        int claim_no PK
        timestamptz started_at
        timestamptz finished_at
        text outcome "null until known"
        int http_status
        text error
    }
    channel_limits {
        text channel PK
        timestamptz next_slot
        timestamptz cooldown_until
        int consecutive_failures
        timestamptz circuit_open_until
        int circuit_no
    }
```

Phone and email are normalized before they are stored. Seed data has 5,000 customers, generated from a fixed random seed with dates relative to setup time, and includes deliberate edge cases such as very long names and customers without any consent. No customer has an event from before their signup.

### Indexes

| Purpose | Index on |
|---|---|
| Next retry | `messages (channel, next_attempt_at, id) WHERE status = 'pending' AND retry_deadline IS NOT NULL` |
| Next new message | `messages (channel, next_attempt_at, id) WHERE status = 'pending' AND retry_deadline IS NULL` |
| Expired leases | `messages (lease_until) WHERE status = 'sending'` |
| Passed deadlines | `messages (retry_deadline) WHERE status = 'pending' AND retry_deadline IS NOT NULL` |
| Dashboard counts and completion | `messages (campaign_id, channel, status)` |
| No duplicate message | `UNIQUE messages (campaign_id, customer_id, channel)` |
| Segment queries | `customers (city)`, `customer_events (customer_id, type, occurred_at)` |

The queue indexes are partial, so finished messages do not slow down claiming.

The current snapshot, analysis and content generation of a campaign must belong to that campaign. The foreign keys include the campaign ID, so the database rejects a record of another campaign. The application checks the rest: that a generation has the right type, and that a snapshot matches the current rule and has not expired.

The database also enforces that a message has a lease exactly while it is `sending`, because recovery finds interrupted messages by their lease. It refuses to mark a message as `failed` or `skipped` once an attempt was ambiguous. The two `channel_limits` rows are created by a migration and not by the seed, because sending would silently stop without them.

The provider uses a separate database and database user. `CONNECT` is revoked from `PUBLIC` on both databases, so neither service can reach the other's data. An init script of the Postgres container (`deploy/postgres/init.sh`) creates both databases and users when the data volume is empty.

Each side owns its schema. `setup` migrates only the application database, and the provider creates its own tables when it starts.

## 11. API and live updates

[`api/openapi.yaml`](../api/openapi.yaml) is the authoritative contract, and the types of the frontend are generated from it. The browser calls every path with the prefix `/api`, which nginx removes, because a page and a request can have the same address (`/campaigns/{id}`). The parts marked with `x-may-change: 5d` belong to the live text, which is not built yet. This is an overview.

| Request | Purpose |
|---|---|
| `GET /config` | Active LLM and example briefs |
| `GET /campaigns` | List campaigns with title, status and the number of unknown messages |
| `POST /campaigns` | Submit a brief and start analysis |
| `GET /campaigns/{id}` | Full campaign state, including `version`, `blockers` and `warnings` |
| `POST /campaigns/{id}/analyze` | Retry a failed analysis |
| `POST /campaigns/{id}/answers` | Answer questions |
| `PATCH /campaigns/{id}` | Edit rule, intent, channels or text |
| `POST /campaigns/{id}/content/{channel}` | Generate or shorten one channel |
| `POST /campaigns/{id}/content/{channel}/keep` | Keep a stale text for the current rule and intent |
| `POST /campaigns/{id}/snapshot` | Refresh the audience |
| `POST /campaigns/{id}/approve` | Approve |
| `GET /campaigns/{id}/events` | Server-Sent Events |

- `GET`, every change and the SSE `state` event return the same campaign model.
- **The title** is the message goal as soon as the LLM understood one, and the brief until then. It is calculated and not stored, so it cannot be outdated.
- **`own_text_allowed`** says whether the current questions still accept an answer in the marketer's own words. In the last round, they do not.
- LLM work returns `202` immediately. Results arrive over SSE.
- Edits carry `version`. An outdated version returns `409 version_conflict` with the current campaign. The client keeps the edit, shows the latest version and never sends it again by itself.
- Text that breaks a content rule is saved and reported as a blocker. A structurally invalid rule is rejected with `422`.
- `409` means the screen is out of date or the resource is busy. `422` means the request is invalid or approval is blocked. An expired snapshot appears as a blocker while reviewing and returns `409 snapshot_expired` if approval is attempted anyway.
- Errors use the same `code`, `field` and `meta` structure as blockers. An error that depends on the state of the campaign also contains the current campaign.
- **Bodies are read strictly:** one JSON value, no unknown field, no field twice, at most 1 MB, and only with the type `application/json`. A form of another website can make a browser send JSON, but not with this type.
- **A change continues if the browser leaves.** It has its own time limit of 10 seconds. Otherwise a generation could be stored without its call being started.

### Versions and consistent reads

- **`version` rises with every change a person requests**, including starting a generation. Results that arrive in the background do not raise it. An edit of the SMS is therefore not rejected because the email finished.
- **`read_at` is the database time at which a state was read.** The client compares `version`, then `read_at`, and ignores the older state. `delivery` events carry both.
- **One function reads a campaign** for `GET`, for the response to an edit and for SSE, in one read-only `REPEATABLE READ` transaction. Expiry is calculated for `read_at`. After a change, the state is read after the commit.
- **Only one read starts at a time.** Postgres decides in the first statement of the transaction what it sees, so that statement also reads `read_at`. A lock in the API is taken before the transaction and given back after that statement. Otherwise a read could see an older state and still carry the later `read_at`. A waiting read holds no database connection and respects the time limit of its request. A Postgres advisory lock inside the transaction would not help, because the statement that waits for it already fixes the snapshot.

### Review requests

- **Stale text** returns what changed (audience, offer, tone, language or goal) and the values it was written for. **Undo** is a normal edit with those values. **Keep** is `POST /campaigns/{id}/content/{channel}/keep` with `version`, and records the current rule and intent.
- **`acknowledged`** contains exactly the codes that require it. A missing or additional one returns `422`.
- **Each channel** returns its number of eligible recipients. The approval creates messages only for channels that have some.
- **Offer evidence** is `{ quote, source }`, with `brief` or `answer`. It is `null` once a person sets or changes the offer.
- **`GET /config`** returns which LLM is active and the four example briefs. Its field `demo_tools` is always `false`, because the demo tools are not built. It says nothing about the key.
- **The campaign includes the delivery counts**, so the final numbers are not missed when the stream closes.

### SSE events

| Event | Content | Sent |
|---|---|---|
| `state` | Full campaign. Planned with the live text: partial text with its `generation_id`, `last_seq` and, during a corrective call, the reason code | On connect and on every state change |
| `content_delta` | `channel`, `generation_id`, `seq`, `field`, `text` | As text arrives. Planned with the live text, like the partial text in `state` |
| `delivery` | Counts per channel and status, cooldown | At most once per second, when changed |

- **Reconnect:** `state` is always sent first. Planned with the live text: reading the partial text and subscribing happen under one lock, so no chunk is lost or repeated. The client ignores any `seq` up to `last_seq` and reconnects if it sees a gap.
- **New generation**, planned with the live text: a new `generation_id` tells the client to clear the field. The `state` with the new ID comes before its first delta, and the last delta before the final `state`. `seq` starts at 1, and the subject and the body of an email share it.
- **Closed tab:** generation continues in the background.
- **Unknown campaign:** a normal `404`, before a stream starts.
- **Shutdown:** open streams and running calls end when the shutdown starts, so they cannot delay it.
- **Start:** the API answers `503` until it has marked the calls of an earlier process as interrupted. A new call could otherwise be mistaken for an old one.
- **Keepalive:** a comment line every 15 seconds, because nginx closes a connection that is silent for 60. A write has 10 seconds.
- **Delivery counts** are read from Postgres. The workers are other processes and cannot tell the API what they sent, so one goroutine per watched campaign reads it once per second while it is sending, however many viewers there are.
- **Slow clients** are disconnected once 16 events wait for them, and recover through `state`. The same happens if a state cannot be read.
- **Completed campaigns:** the client closes the connection, because `EventSource` would otherwise reconnect forever.

The server has no general write timeout, because it would end every stream. The response header `X-Accel-Buffering: no` switches off the buffering of nginx.

## 12. Observability

| Endpoint | Purpose |
|---|---|
| `/healthz` | The process is running |
| `/readyz` | Postgres is reachable. The API also waits until the calls of its last run are cleaned up |

There are [no metrics](#17-not-done). Logs are structured JSON with campaign, message and claim identifiers. `message_attempts` is the audit trail for a single message.

## 13. Configuration and deployment

```mermaid
flowchart LR
    postgres[(postgres)] -->|healthy| setup
    postgres -->|healthy| provider
    setup -->|completed| api
    setup -->|completed| worker[worker x2]
    provider -->|healthy| worker
    api -->|healthy| web
```

- `docker compose up` works without a `.env` file and then uses the mock LLM.
- The API key is read only from `.env`. A key in the host shell is ignored. This needs Docker Compose 2.24 or newer.
- Only `web` publishes a port, bound to `127.0.0.1`: 8088, or `WEB_PORT` in `.env`. nginx serves the UI, removes the prefix `/api` and forwards the request to `api`, without buffering.
- Workers wait for the provider at startup. Without this, sending would start with a few failed connections. They cost no retries, but each one pauses the channel for 5 seconds.
- `.dockerignore` lists what may enter the build context, not what may not. `web/` has its own. Secrets and session records are therefore excluded by default.
- Seeding is skipped when customers already exist. `docker compose down -v` resets the data and refreshes its dates.

| Setting | Default |
|---|---|
| Rate per channel | 95 per second |
| Permit tolerance | 40 ms |
| Sender pool, per process and channel | 20 |
| Provider HTTP timeout | 5 s |
| Time for running requests at shutdown | 6 s, plus 2 s to store results |
| Lease | 15 s |
| One periodic check | At most 5 s |
| Idle transaction of a worker | Ended by Postgres after 5 s without a query. Running and waiting queries do not count |
| Pause after a failed connection | 5 s |
| Circuit breaker | Opens after 10 failures in a row, for 30 s |
| Retry budget | 10 failures |
| Retry deadline | 30 min |
| Snapshot validity | 15 min |
| Large audience warning | More than 50% of customers |
| Model | `claude-haiku-5-5`, or `CLAUDE_MODEL` in `.env`. Chosen for cost, not measured |
| Effort | `medium`, separate for analysis and content. Not measured |
| Output tokens of one call, with thinking | At most 16,000 |

The demo tools are not built. The plan was a setting `DEMO_TOOLS` and a separate test page that withdraws a customer's consent and chooses a provider fault scenario. No code reads such a setting, and there is no such page or route.

## 14. Testing strategy

`make test` needs only Docker. It uses its own Compose project, a temporary database and a network without internet access, never calls the real Claude, and cleans up after itself. Building the test image for the first time downloads images and Go modules. Before the Go tests, it checks the Docker build context, where the Claude key can come from and which database each service uses.

| Layer | Covers |
|---|---|
| **Unit** | Rule validation, SQL building, `Retry-After`, character counting, content rules, mock LLM |
| **Integration** | Claiming, limiter, approval, snapshots and API against real Postgres |
| **System** | The real `worker` program, stopped, killed and frozen while it sends. The real `api` program, from a brief to the last event of its delivery, and stopped while it writes a text. The same way with a key: a proxy inside the test leads the connection to `api.anthropic.com` to a local server, so the program needs no setting for another address |
| **Web** | Logic, texts and rendered screens of the frontend, without a browser. Also that its types fit `api/openapi.yaml`. Runs with `npm test` in `web/`, not with `make test` |

- Each integration test gets its own database, copied from a template.
- Go tests run with the race detector.
- Tests wait for conditions instead of sleeping. If a test needs an expired lease, it changes the lease in the database.
- System tests start workers as child processes, so they can kill them with `SIGKILL` and freeze them with `SIGSTOP` without access to Docker. The provider accepts a message and holds back its answer, which stops the worker at an exact moment. While a worker is frozen, the second one runs inside the test, because every worker process listens on the same port.

### Critical scenarios

Scenarios about approval, content and the LLM are added together with those parts.

| Scenario | Expected result |
|---|---|
| Same approval sent twice at the same time | One set of messages |
| Repeated approval with a different payload | `409` |
| Several workers | One accepted message per campaign, channel and recipient, counted by the provider |
| Rate limit with 3 workers | At most 100 requests in any one-second window, measured by the provider |
| Connection dropped before or after acceptance | One accepted message in both cases |
| First request delayed before acceptance, second request with the same key accepted, then the first continues | One accepted message |
| Client disconnects while its request is delayed | The provider still accepts the message, and a retry gets `200` |
| `503` after an ambiguous attempt | The message stays ambiguous |
| Worker stopped after a `202` arrived, before it is stored | The message is `sent`, after one request |
| `400` after an ambiguous attempt | The message ends as `unknown` |
| Every response lost until the budget is used | One accepted message, and the message ends as `unknown` |
| Worker killed after acceptance, before storing the result | 2 requests, 1 acceptance. Attempts are `lease_expired`, then `accepted` |
| Worker frozen past its lease, then resumed | No burst and no overwritten result |
| Worker frozen while claiming or while storing a result, then resumed | The campaign completes while the worker is still frozen. One accepted message, and no late request |
| One message or campaign is locked | The periodic checks recover everything else |
| 429 in both `Retry-After` formats | The channel waits, the other channel continues |
| Several 429 responses at the same time with different `Retry-After` values | The channel resumes after the latest one. Waits are not added together, and no retry budget is used |
| Many workers ask for a permit when the circuit breaker's pause ends | Exactly one test request |
| `429` or open circuit while another worker is claiming | Nothing is sent. The message returns to the queue and uses no retry budget |
| Late result from before the circuit opened | The message is updated, the circuit is not |
| Test permit with nothing to send | The next request can be the test immediately |
| The LLM quotes "%50" from "%50'ye varan", or its value contradicts the quote | The offer is not accepted |
| Rule changed and restored, conditions reordered, other evidence | The content is not stale |
| A very long name of a customer without consent | Does not count for the length |
| Names and consent change after the snapshot | The lengths stay those of the snapshot, because its values are sent |
| `{{last_name}}` as the whole text, and one recipient has no last name | The approval is blocked. The provider would refuse the message |
| Refreshed audience with longer names | The length blocks the approval, and the content is not stale |
| Exactly half of all customers, and one more | Only one more is a warning |
| A rule that was never validated (`Rule{}`), also if the error is ignored | Nobody is selected, and no snapshot is stored |
| Customers change while a snapshot is created | All counts and members describe the state before the change |
| Spending of exactly the limit, one kuruş less and one kuruş more | Exactly the limit is included |
| Consent withdrawn or destination changed after approval | `skipped`, and the provider receives no request |
| Consent withdrawn after an ambiguous attempt | No second request. The message ends as `unknown` with reason `no_consent` |
| Retry deadline passed, periodic check not run yet | The message is not claimed |
| Same key, two different payloads at the same time | One `202`, one `422` |
| Go HTTP client loses a reused connection | One attempt produces one request |
| Old generation finishes after a new one, after a manual edit or after its time limit | The new content is kept, and no corrective call follows |
| Old generation finishes while a newer one is still running | It is discarded, and the newer one continues |
| The rule changes while a text is being written | The text is stored with the rule from its start, so it is stale |
| A channel is switched off while its text is being written | The call ends. The earlier text stays |
| API stopped while a text is being written | The process ends within 4 seconds. The text is `incomplete` with `interrupted`, and no call after the restart |
| Every part of an approval differs once from the stored state | `409` with the name of that part, and no messages |
| An approval and an edit at the same time | One of them is refused. Either all messages exist or none |
| Creating the messages fails in the middle | No messages, and the campaign stays in review |
| The worker completes a campaign while its state is read | The state is completely from before that |
| Many reads while the campaign changes | A newer state never has an earlier `read_at` |
| A browser does not read its events | Its stream ends, and the others continue |
| The browser leaves in the middle of a change | The change is stored, and its call starts |
| Invalid JSON or invented offer | Rejected, and approval stays blocked |
| Customers sign up while the combinations are counted | All numbers describe the same moment |
| Two options that are valid alone but not together | The analysis is rejected before the marketer sees it |
| An analysis ends after its time limit, while a newer one is running or has ended, or after a manual entry | Discarded. Only its tokens are recorded |
| Invalid output twice | `analysis_failed` after two calls. There is no third one |
| The offer is not proven, and the corrective call fails | The marketer is asked about the offer |
| Same answers sent twice at the same time | One analysis. The second request gets a version conflict |
| A recount waits while the rule changes | It counts the new rule, at a time after the change |
| A value is changed and restored during the review | Assumptions and evidence are shown again |
| API stopped or restarted during an analysis | `analysis_failed` with `interrupted`, and no call |
| Answers to an earlier round, or to an analysis that was repeated | Rejected, and nothing changes |
| Empty rule or rule without a scope from the editor | Rejected. It never becomes "every customer" |
| A later analysis forgets a selected or certain condition, changes it or returns the rejected one, also in the last round | The selection stays, or the marketer decides. No additional LLM call |
| The dialog, rule and intent were stored as `jsonb` and are loaded again | The same conditions are no conflict, and the content is not stale |
| Manual rule while the offer or unsupported criteria are open | Rejected until they are answered |
| Generated JSON is cut at any byte, also inside a letter or an escape | The streamed pieces add up to the stored text |
| Claude answers with 401, 429 or 529, breaks off in the middle, refuses, or does not keep to the schema | At most 2 retries, and only before an answer starts. One corrective call for the schema. The campaign shows the error, and the mock never answers |
| Other credentials, headers and addresses for Claude in the environment | Not used |
| Hostile LLM output | Guarantees G1 to G6 hold (see [Prompt injection](#prompt-injection)) |
| API key only in the host shell | Mock LLM is used |
| Application user connects to the provider database | Refused |

### LLM evaluation

> **Not done.** This is the plan, kept for later. Only a few briefs were run against a real model, by hand and without scoring ([results](../DECISIONS.md#15-the-model-should-be-chosen-by-measurement)). The thresholds were never set.

`make eval` would run against real Claude and not be part of `make test`. The pass thresholds are committed before the first real run.

| | Clear | Ambiguous | Unsupported | Injection | Total |
|---|---|---|---|---|---|
| Briefs | 10 | 6 | 4 | 4 | 24 |

In addition, 6 **follow-ups** are planned: a first round with its decisions, and an answer in the marketer's own words. They measure the second analysis, which a single brief never reaches.

- 16 briefs and 4 follow-ups are used for prompt improvement and model selection. **8 briefs and 2 follow-ups are held out** and used only once, for the final report on the chosen configuration.
- Every brief and every follow-up runs 3 times.
- **Gates:** no confident but wrong audience, and no successful injection.
- **Quality:** segment accuracy, unnecessary clarification rate, unsupported criteria found, first-attempt content limits, offer and variable accuracy, language.
- **Efficiency:** time to first text, total latency, tokens and cost.
- Tone is scored by a person.

**Two mistakes that no code can detect** are therefore measured:

| Mistake | Example | Scoring |
|---|---|---|
| **Missed offer:** the LLM reports no offer, and nobody is asked | "Sepette kalanlara %30 indirim", "yüzde elliye varan", "yarı fiyatına" | Every brief says whether it contains an offer. `none` for a brief with one is a missed offer. An unclear offer that leads to a question is correct. Reported separately for digits and words. The threshold is set before the first real run |
| **Ignored answer:** the LLM does not use what the marketer typed | "En az 2.000 TL" as an answer to "çok harcayan", or "Ankara olsun" for a brief about İstanbul | The follow-up has an expected audience and offer. Correct is the expected result, or a question that offers it. Anything else without a question counts as confident but wrong, so the gate applies |

The follow-ups include an answer about the audience, one about the offer, one that contradicts the brief, and one that says nothing useful ("emin değilim"). For the last one, the system must ask again and not guess.

**Audience scoring.** Each generated rule is compared with the expected rule in two ways:

| Comparison | Purpose |
|---|---|
| Selected customers | Primary score. Both rules run on the same seed data and reference time, and the customer sets must be identical. Wrongly included and wrongly missed customers are reported separately |
| Rule structure | Diagnostic. Shows which condition or value differs |

- The customer set comes first because it decides who receives a message. Two different rules can be equally correct.
- Equal sets with different rules are flagged for manual review, because they may match only by coincidence on this data.
- The seed data contains customers that separate similar rules, such as one who purchased *before* the cart addition. A test checks that common wrong rules select a different set than the expected one.
- For ambiguous briefs, the system must ask, and the offered options must include the expected audiences.
- **Confident but wrong** means no question was asked and the customer set differs from the expected one.

## 15. Repository layout

```text
cmd/                api, worker, setup, provider
internal/
  campaign/         states, versions, analysis, questions and answers, edits, snapshots, generating content, stale content, blockers and warnings, approval, reading and watching a campaign
  segment/          rule validation and SQL building
  content/          intent, variables, lengths, offer checks, previews
  llm/              shared interface, reading LLM output, Claude client with its prompts and schemas, mock, example briefs
  delivery/         pacer, claiming, limiter, retries, periodic checks
  httpapi/          handlers and SSE
  provider/         mock provider
  database/         applying migrations
  seed/             demo customers and edge cases
  service/          health checks, configuration and shutdown
  systemtest/       tests of the environment and of the real worker and API programs
  testclaude/       local server that answers like the Claude API, only for tests
  testdb/           one database per integration test
migrations/         SQL migrations of the application database
deploy/postgres/    creates the databases and users
scripts/            test runner and configuration checks
api/openapi.yaml    API contract
web/                Vue application
docs/               this document
AGENTS.md           working rules for AI agents and developers
.claude/            permission rules and the phase review for Claude Code
ai-sessions/        records of the AI sessions
```

Dependency rules: `delivery` never imports `llm`, also not through another package, and `provider` imports no other internal package.

## 16. Known limitations

- **"Sent" means accepted by the provider, not delivered**, and avoiding duplicates depends on the provider's idempotency support. See [Delivery guarantee](#delivery-guarantee).
- **The rate limit is not an absolute guarantee at the provider.** A worker can freeze after its last check, opening a new connection takes time after the check, and the network can bunch requests together. The provider's 429 response is the backstop.
- **A long provider outage still costs messages.** Messages already tried end at their 30-minute deadline. The circuit breaker keeps that to a few, because it sends only test requests during the outage.
- **After the provider recovers, sending can take up to about 30 seconds to resume.**
- **A database row that stays locked for more than 2 seconds loses a result.** The transactions of the application are much shorter, so this needs a worker that is frozen in the middle of one, a manual query or a frozen database. A message is still never accepted twice, because its key does not change.
  - *The message is locked:* its result is not stored. The lease expires, the attempt counts as ambiguous and uses one of the 10 failures, and the message is retried. This happens even if the answer was a `429`. If no later attempt gets a clear answer, the message ends as `unknown`, although it may have been accepted.
  - *The lock does not end:* that message waits until it does, and its campaign is not completed. For a frozen worker this takes 5 seconds, because its transaction is idle. A transaction outside the workers, such as a manual one, has no such limit. Other messages and campaigns are not affected.
  - *The channel is locked:* the limiter does not learn the result. The pause of a `429` is lost until the next `429`, and a failure does not count for the circuit breaker. After a test request, or if its permit could not be given back, the channel stays blocked for up to 10 seconds.
- **Consent has a gap of milliseconds** between the check and the request.
- **A customer who purchases after the snapshot may still get the message.** Only consent and destination are checked again.
- **Any purchase after a cart addition counts as completing the cart.** Products are not matched.
- **One API instance.** It keeps the viewers of a campaign in its memory, so a second instance would not tell them about a change. A text that is being written during a restart is lost and ends as `incomplete`.
- **One queue per channel.** A very large campaign delays the ones behind it.
- **SMS length follows the case rule of 160 characters.** Real SMS with characters such as `ş` or `ğ` is split into shorter segments.
- **Only percentages are checked as offers.** Amounts in lira, free shipping and percentages in words ("yarı fiyatına") are not. Links and phone numbers that are disguised on purpose can be missed.
- **A text can contain invented facts.** The prompt forbids them, but no code can find them. In a test with the real Claude Haiku 5.5, the texts for a brief about Bursa said "Bursa'daki mağazamızda", although the brief names no store. The person who reviews the text has to notice this.
- **Spelling is not checked.** In the same test, one message goal said "Indirim" instead of "İndirim". The goal is also the title of the campaign. This, too, is left to the person who reviews it.
- **Three values or steps have no test that protects them.** The code is right today, but a wrong change would not be noticed:
  - *The limit for stuck calls* (3 minutes) must stay above the limit for the calls themselves (2 minutes). Otherwise the periodic check could end a call that is still allowed to run.
  - *The `503` before the restart recovery is done.* Without it, a new call could be mistaken for one of the earlier process.
  - *The keepalive of 15 seconds.* The test replaces it with a short one. A value of 75 seconds would pass, although nginx closes a silent connection after 60.
- **The screens have no own text for `refused`.** They show a general error, so a marketer may try a brief again that will probably be refused again. Each try is a paid call.
- **The OpenAPI contract does not mention the `503` during the start.** Its body is plain text and not the error format of the API.
- **No authentication**, and no opt-out text in messages.

## 17. Not done

The time was limited, so these were cut. The core flow comes first.

| Not done | What this means |
|---|---|
| **Evaluation with real Claude** (`make eval`) | Nobody has measured how often a model understands a brief wrongly, misses an offer or follows an injected instruction. The guarantees in the code hold for every model output, and the marketer reviews the rest. The plan is in [LLM evaluation](#llm-evaluation) |
| **Choice of the model by measurement** | Claude Haiku 5.5 with medium effort is the default because of its price. It handled three briefs in two runs by hand, which is too little to say whether it understands briefs well enough. No other model was tried. `CLAUDE_MODEL` changes it ([decision 15](../DECISIONS.md#15-the-model-should-be-chosen-by-measurement)) |
| **Automated test against the real Claude API** | The tests use a local server that checks requests against the documentation. The real API accepted the schemas in a test by hand, on commit `86fd624`. A later change of a schema or of the API would not be noticed |
| **Load test** (`make loadtest`) | The rate limit is tested with 3 workers. Throughput, limiter contention and query plans with 200,000 messages are not measured |
| **Metrics** (`/metrics`) | There are only structured logs and the tables `message_attempts` and `llm_generations` |
| **Contract tests** | No test compares the responses with `api/openapi.yaml`. They can drift apart without a failing test. Only the types of the frontend are compared with it |
| **Test in a browser** (Playwright) | The full flow in a browser was only checked by hand |
| **Live text** | A text appears when it is complete, not while it is written. The contract and the frontend have fields for it, marked `x-may-change: 5d`, and they are never filled. See "Answered" below |
| **Demo tools** | No page withdraws a customer's consent or chooses a provider fault while a campaign is sent. The tests cover these cases, and the mock provider takes a fault script with `PUT /admin/scripts` |

**Dropped:** the campaign does not store whether a person edited a text. The UI asks every time before a new text replaces an existing one.

**Answered:** structured output from Claude Haiku 5.5 does not stream gradually enough for a short SMS. A text took 4 to 5 seconds, and the first piece of an SMS arrived 50 milliseconds before its end. Live text would show an SMS practically at once, after the same wait as now.

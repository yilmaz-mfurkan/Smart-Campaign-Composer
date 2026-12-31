# Decisions

> **Status: partly implemented.** Most decisions were made before implementation, and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) lists what is built so far. If building or measuring proves one wrong, the entry is updated and the earlier choice stays visible under "What changed".

This document explains **why** the system is designed this way. How it works is described in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Decisions that changed during planning

| Topic | First choice | Final choice | What changed our mind | Entry |
|---|---|---|---|---|
| Queue | Redis with an outbox dispatcher | Postgres | Everything except carrying message IDs was already in Postgres | [1](#1-postgres-is-the-queue) |
| Rate limiter | Redis, then slots reserved ahead in Postgres | Permits requested when ready to send | Reserved slots conflicted with long cooldowns and leases | [2](#2-postgres-rate-limiter-with-permits-and-a-pacer) |
| Permit lifetime | None | 40 ms | Delayed workers could wake up and send in a burst | [3](#3-permits-expire-after-40-ms) |
| Attempt counting | One counter, increased on claim and rolled back | Claim, attempt and retry budget are separate | They answer different questions, and a crash would lose the record | [5](#5-claims-attempts-and-retry-budget-are-separate) |
| Destination changed after approval | Send to the approved address | Do not send | The old number may belong to someone else | [7](#7-consent-and-destination-are-checked-on-every-attempt) |
| Audience at approval | Recalculate it | Approve a snapshot | The audience can change even when its size does not | [8](#8-approval-covers-exactly-what-was-on-screen) |
| Offer check | Percentage must appear in the brief | Structured offer, visible to the marketer | "30% instead of 20%" contains both numbers | [11](#11-the-offer-is-extracted-shown-and-checked) |
| Intent approval | Separate confirmation step | Part of the final review | An extra step for every brief, with little added safety | [10](#10-ask-only-when-the-answer-changes-the-audience-or-the-offer) |
| Mock LLM and unknown briefs | Continue with a warning | Ask for confirmation, except for known examples | A warning can be missed, and the result is an audience that is too broad | [14](#14-the-mock-llm-is-a-small-parser-that-admits-its-limits) |

## Delivery

### 1. Postgres is the queue

**Decision:** The `messages` table is the queue. There is no Redis, RabbitMQ or Kafka.

| Alternative | Why not |
|---|---|
| Redis queue with a transactional outbox | Needs a dispatcher, deduplication and a second recovery path |
| RabbitMQ or Kafka | The same dual-write problem, plus more to operate. Nothing here needs replay or many independent consumers |

**Why:** Approval and queueing must succeed or fail together. In one database that is a single transaction.

**What changed:** We first chose Redis, to separate responsibilities and to scale more easily later. As the design developed, ownership, retry scheduling, recovery and persistence all ended up in Postgres. Redis would only have carried message IDs. It also introduced a new problem: during a long cooldown, the dispatcher could not tell a waiting message from a lost one and would have queued it again.

**Trade-off:** The queue shares capacity with the rest of the database. At a limit of 200 messages per second this is acceptable. We would reconsider if provider limits rose to thousands per second, if queue load slowed down other queries, or if other services needed to consume the same events.

### 2. Postgres rate limiter with permits and a pacer

**Decision:** Sends are evenly spaced at 95 per second per channel. One pacer per process and channel requests a permit only when a sender is free, using an atomic update on one row.

| Alternative | Why not |
|---|---|
| Fixed window | Allows 200 messages within milliseconds at a window boundary |
| Token bucket | A full bucket allows a burst on top of the steady rate |
| Redis limiter | A good fit for the job, but an extra dependency for about 95 updates per second per channel |
| Reserving future slots | One query per message, but reservations outlive cooldowns and force workers to hold messages while waiting |
| Every sender requests its own permit | 40 senders polling every 10 ms is 4,000 queries per second |

**Why:** Campaigns do not need bursts. Asking only when ready means there is nothing to undo when a channel pauses, and a message is claimed only just before it is sent, so its lease can be short. The pacer reduces contention from the number of senders to the number of processes.

**Trade-off:** Real throughput will be somewhat below 95 per second, because each permit is picked up slightly late. The limit is a ceiling, not a target. The limiter is one small type, so it can be replaced alone. Contention and throughput with several workers are not measured, because the load test was cut.

### 3. Permits expire after 40 ms

**Decision:** A permit that is not used within 40 ms is discarded.

**Why:** Even spacing limits when permits are *issued*, not when requests *leave*. If ten workers freeze and wake together, they would all send at once.

The value comes from the gap between 95 and 100. Requests sent in any one-second window can only use permits issued in the 1.04 seconds up to its end. With permits at least 10.526 ms apart, that is at most `floor(1040 / 10.526) + 1 = 99` requests.

The time is measured from before the permit query, because the worker cannot know how long the response was in transit.

**Alternative considered:** Counting in-flight requests together with those completed in the last second gives a stronger guarantee. It requires tracking every request and slows down as provider latency grows, to about 83 per second at 200 ms.

**Trade-off:** If Postgres stays slower than 40 ms, sending stops. That fails in the safe direction. A permit that expires after the claim is visible as a `not_sent` attempt. One that expires before it leaves no trace, because the metric for it was cut. A freeze after the last check is still possible, and the provider's 429 covers it.

### 4. A timeout is not a failure

**Decision:** Every message has a permanent ID that is used as the idempotency key. When the result of a request is not known, it is retried with the same key. If no definitive answer ever arrives, the message ends as `unknown`.

> A timeout does not mean the operation failed. It only means we could not learn its result.

| Alternative | Why not |
|---|---|
| Treat a timeout as failed and send again with a new ID | Can deliver the message twice |
| Never retry after a timeout | Loses messages that never arrived |
| Provider status API | "Not found" is not conclusive while the first request may still be in transit. Retrying with the same key gives the same information |
| Delivery webhooks | Would separate "accepted" from "delivered", but needs signature checks and handling of repeated and out-of-order events |

**What this gives us:** At most one acceptance by the provider, not exactly-once delivery. The [exact guarantee](docs/ARCHITECTURE.md#delivery-guarantee) is deliberately stated in those terms.

**What changed:** A `400` used to be a definitive answer, even after an ambiguous attempt. It only proves that this request was refused. The earlier one may have been accepted, so the message ends as `unknown`. A database constraint enforces this for `failed` and `skipped`.

**Trade-off:** The guarantee depends on the provider honouring the key. With a provider that does not, ambiguous messages should go to a manual check instead of an automatic retry.

**Related risk:** Go's HTTP client can resend a request with an `Idempotency-Key` by itself when a reused connection fails. That retry would bypass both the rate limiter and the attempt history, so it is disabled and covered by a test.

### 5. Claims, attempts and retry budget are separate

**Decision:** `claim_no` protects against outdated workers, `message_attempts` records what happened, and `failure_count` limits retries. The attempt row is written before the request.

**What changed:** The first design increased one counter on claim and rolled it back for a 429, and wrote history only with the result. A crash after sending would have left no trace of the attempt, and a 429 or an unused permit is not a failure of the message.

**Why:** Writing the row in the claim transaction needs no extra commit. A row without a result is itself evidence that something was interrupted.

**Trade-off:** A crash between writing the row and sending cannot be told apart from a crash after sending. We treat both as ambiguous and count them against the budget. This can waste one retry, but a message that always crashes its worker is not retried forever.

**Frozen workers:** A lease does not help while a frozen worker holds the lock of the message in an open transaction. Postgres therefore ends a worker's transaction once it has been idle for 5 seconds, which means that Postgres is waiting for the worker and not the other way round. We first accepted that such a message waits until the process ends, but one frozen worker could then keep a campaign from completing. The timeout is set only for the workers. It does not limit slow queries or waiting for a lock. The transactions of the workers never wait for anything but Postgres, so in practice only a worker that has stopped running can reach it.

**What changed:** The budget was 5 failures, used up after about 15 seconds. In a simulation, a provider that answered `503` for 20 seconds lost every unsent message of a small campaign. With 10 failures and up to 2 minutes between them, a message survives about 6 minutes. The price is that a message that always fails also takes that long to end.

Due retries are also claimed before new messages now. Ordering by time alone made a retry wait behind every message that was already due. A weighted order, such as three retries for each new message, only makes a difference when almost every request fails, and then new messages would fail as well.

### 6. A 429 pauses the whole channel

**Decision:** A 429 stops the channel until `Retry-After` has passed and does not use the message's retry budget.

**Alternative:** Delay only the affected message. The messages behind it would keep going, probably receive 429 as well, and waste their own retries.

**Why:** A 429 is feedback about our sending rate, not about one message.

**Trade-off:** A single 429 delays everything in that channel. The other channel is not affected, because each has its own pacer and sender pool. Separate services per channel would isolate crashes too, but add deployment work without a current need.

### 7. Consent and destination are checked on every attempt

**Decision:** Both are checked in the claim transaction, before every attempt including retries. If either has changed, the message is not sent.

**What changed:** We first planned to send to the address stored at approval even if the customer had changed it. That number may now belong to someone else, and not sending is better than messaging a stranger. We do not switch to the new address either, because it is not what was approved.

**Why not re-check the segment as well?** Consent is a hard rule, while segment membership is about relevance. A late cart reminder is annoying but not a violation. If scheduled sending is added, the time between approval and sending grows from minutes to hours and this should be reconsidered.

**Ambiguous history is kept:** If consent is withdrawn while an earlier attempt is ambiguous, we stop sending but record `unknown`, not `skipped`. We never assume the result of an attempt we could not observe.

### 22. A circuit breaker protects the retry budget

**Decision:** After 10 failures in a row (`503` or an ambiguous result), a channel pauses for 30 seconds. Then one test request decides whether it resumes. If no connection can be opened, the channel pauses for 5 seconds and no budget is used.

**Why:** Without it, an outage uses up the retries of every message. Simulated with 5,000 messages in one channel:

| Outage | No breaker | Everybody resumes after the pause | One test request |
|---|---|---|---|
| `503`, 25 minutes | 4,525 lost | 18 lost, 259 requests | 0 lost, 63 requests |
| Timeouts, 25 minutes | 924 lost | 119 lost, 1,729 requests | 0 lost, 91 requests |

| Alternative | Why not |
|---|---|
| Only a larger retry budget | Longer outages still use it up |
| Breaker in the memory of each worker | Every worker would have to find out by itself, and each would send its own test request |

**Late results:** Up to 40 requests can be in flight when the circuit opens. A number on each permit shows whether its result is still current. This is the same idea as `claim_no` for messages. A `429` is the only result that counts even if it is late.

**A permit can become outdated:** Another worker can pause the channel while a message is being claimed. The channel is therefore read once more before sending. This costs one small query per message. It cannot be airtight, because that would need a database lock during the HTTP request. The requests that slip through are few, and they are refused by the provider or fail like any other.

**Trade-off:** Three more columns and one more rule to explain. After the provider recovers, it can take up to about 30 seconds until sending resumes.

## Audience and approval

### 8. Approval covers exactly what was on screen

**Decision:** The marketer approves a stored audience snapshot and a draft version, and the request also carries the rule, intent, channels and texts that were displayed.

| Alternative | Why not |
|---|---|
| Recalculate the audience at approval | What is sent may differ from what was reviewed. An unchanged count can hide different people |
| Recalculate and ask again on any difference | With live data the audience keeps changing, so approval could loop |
| Version number only | If autosave has not finished, the version is current but the text on screen is newer. The old text would be approved |

**Why:** The guarantee does not depend on the frontend being free of bugs. The same comparison makes repeated approvals safe: an identical payload returns the original result, a different one is a conflict.

**One database state:** The number of all customers, the matched customers and the stored members come from a single SQL statement. Separate statements would each see the newest data, so a customer who signs up in between could be a member without being counted. The number of all customers is stored as well, because the share of a large audience must describe the same moment as the audience.

**Trade-off:** Snapshots cost storage, and the audience can be up to 15 minutes old at approval. The period is a constant in the code.

### 9. The rule is a flat list, and "everyone" needs a human

**Decision:** The LLM fills in a flat AND list of known condition types. An empty list is rejected, and only the marketer can select `ALL_CUSTOMERS`.

| Alternative | Why not |
|---|---|
| LLM writes SQL | Not acceptable for untrusted output |
| Nested AND/OR/NOT tree | Needs a complex editor and allows logic errors that are hard to notice |
| Empty list means everyone | A missed condition or an injected instruction would select the largest possible audience |

**Why:** The most dangerous result is a rule that is valid but wrong, because code cannot detect it. A flat list is easy for a marketer to read and correct.

> The LLM can propose an audience, but it cannot grant permission to send widely.

**Trade-off:** "In Ankara *or* spent over 5,000 TL" cannot be expressed, and the marketer needs two campaigns for it. No code recognizes an "or". What the model makes of such a brief is not fixed, so the marketer has to notice it in the review, which shows the conditions and the number of customers. A list of all cities would still reach everyone, so audiences above 50% of customers need explicit acknowledgement.

### 23. Rules are exact, and an invalid rule selects nobody

**Decision:** A rule can only be created by validation. Everything that is not exactly right is rejected instead of guessed.

| Question | Decision | Why |
|---|---|---|
| A Go value that was never validated | It has neither conditions nor a scope, and building SQL from it is an error | Go creates such a value without an error, for example when an earlier error is ignored. "No conditions" must never be read as "everyone" |
| City names | A fixed list of the 81 provinces. Accents and the difference between `İ`, `I`, `ı` and `i` are ignored | "Istanbul" typed on an English keyboard means İstanbul, but the Turkish lower case of it is "ıstanbul" |
| Unknown cities | Rejected | A misspelled city would look like a city without customers |
| Money | Whole kuruş in Go (`int64`), `numeric` in Postgres. The digits are read from the JSON text | A floating point number cannot hold 0.10 exactly. A customer who spent exactly the limit could be missed |
| More than two decimals | Rejected, not rounded | Rounding would change the limit without telling the marketer |
| The same condition twice | Rejected | "In İstanbul" and "in Ankara" joined with AND selects nobody. Joining them with OR would be a guess |
| "Spent at least 0 TL" | Rejected | It is true for everybody, so it would be `ALL_CUSTOMERS` without the marketer choosing it |
| "The last N days" | N times 24 hours before the reference time, from 1 to 3,650 days | Independent of time zones |

**Alternative for cities:** Comparing with the cities that exist in the database. A new province would work without a change, but the result of validation would depend on the data, and "no customers there" could not be told apart from a typing error.

**Trade-off:** Districts such as Kadıköy and cities in other countries are not supported.

## LLM

### 10. Ask only when the answer changes the audience or the offer

**Decision:** The pipeline stops for questions only when the answer changes who receives the message or what is offered. Otherwise it goes straight to content, and everything is reviewed once.

| Alternative | Why not |
|---|---|
| Choose an interpretation silently | The marketer may not notice a wrong audience |
| Ask about everything unclear | Slow and tiring. Tone and length are easy to judge in the result |
| Confirm the intent before generating content | We planned this first, but a wrong intent only costs a regeneration at that stage |

**What changed:**

- **Recommendations** need words from the brief as a reason, otherwise nothing is preselected. "Reaches more people" is not one: it speaks for our numbers and not for what the marketer wrote.
- **Assumptions** are found by code and not reported by the LLM. In our own examples, both options used 30 days that the brief never mentioned, and the list of assumptions was empty.
- **IDs** come from the backend. Those of the LLM could collide with the questions of the backend.
- **The rule editor** is available in every round and not only after the third.
- **Conditions are protected between rounds.** At first, only the label of a chosen option was given to the next analysis. If the LLM forgot it, the audience became larger without a word, and one of our tests even expected that. The backend now keeps selections itself, and asks if a later analysis contradicts them or the brief conditions. The price is one more click when the marketer wanted the change, such as "Ankara instead of İstanbul".
- **All contradictions are one question.** One for each condition would double the combinations every time, and all of them are counted. The marketer who wants to mix both sides uses the rule editor.

- **Counts for all combinations** come from one transaction and one reference time. We estimated 0.4 seconds for the 54 most expensive ones and measured 0.7 to 0.8. One large statement needed 0.06 seconds, but only without the JIT compiler of Postgres, and about 1 second with it. The simple loop is fast enough in the background, so we kept it.

**Example:** "Added to cart but did not purchase in the last 30 days" can mean no purchase *after the cart addition* or no purchase *at all in 30 days*. The marketer sees both options with recipient counts, and the first is recommended because the reminder is about that cart.

**Trade-off:** Detecting ambiguity depends on the LLM, and the backend cannot verify it. The readable rule on the review screen is the last safeguard, and how often a model is confidently wrong is not measured.

### 11. The offer is extracted, shown and checked

**Decision:** The offer is a structured field with a quote from the brief as evidence. The content check compares against this field.

**What changed:** The first idea was to check that the percentage appears in the brief. "30% instead of 20%" contains both, so a wrong choice would have passed. The second was to check only that the quote appears in the brief. Then a value of 50 with the quote "%30 indirim" passed, so the value must now match its quote.

**Three answers, not two:**

| The quote | Result |
|---|---|
| Contains one percentage, equal to the value | Accepted |
| Is not in the brief, contains only other percentages or only a piece of one ("%3" from "%30") | The LLM is wrong. One corrective call |
| Cannot be read for certain: no digits ("yüzde otuz"), several numbers, a range ("%20-30") or an upper limit ("%50'ye varan") | The marketer is asked |

The words around the quote count as well. Otherwise the LLM could quote only "%50" from "%50'ye varan", and customers would be promised a flat 50%.

**An unclear offer has its own type.** At first the LLM could only return a percentage or none, so for "yüzde elliye varan" it had to choose between a flat 50% and no offer. It now returns `unclear` with the quote. At first it also returned the possible values, but a number from the LLM can be invented next to a real quote: for "%20'ye varan", it could make us suggest a flat 90%. The backend now reads the values from the quote. The marketer chooses one or leaves the offer out, and nothing is preselected. We removed a separate field for another percentage: an own text and the review cover it.

**The label of a clicked option is no evidence.** The LLM wrote it, so it could prove an offer to itself.

**The quote is only for checking.** It is raw text from the brief, so it never reaches the content call.

**Wrong percentage in generated text:** One corrective call and no automatic replacement, because replacing a number can produce a sentence that is wrong in another way. If the second text is wrong as well, it is not stored. If it only leaves out the offer, it is stored with a warning, because it promises nothing false.

**Only percentages:** An amount cannot be checked in the same way. In "500 TL üzeri alışverişlerde %20", the 500 is a condition and not the offer. Such offers are described in the message goal, and only the marketer checks them.

**Why:** Code catches an offer that was invented, and the marketer catches the wrong one of two real numbers. Neither is enough alone.

**Trade-off:** Manual edits with a different percentage only produce a warning, because text such as "100% cotton" is legitimate. In generated text this causes an unnecessary corrective call. An exception for 100 would let an invented "%100 indirim" pass.

### 12. Limit what the LLM can do instead of filtering prompts

**Decision:** The LLM has no tools and no access to customer data, and its output is always validated. The content call receives only validated fields, not the raw brief.

**Alternative:** Blocking phrases such as "ignore previous instructions". This is easy to bypass and gives false confidence.

**Why:** We assume an injection can take over the LLM's output and design so that this is not enough to cause harm alone. That lets us test the guarantees deterministically, with a scripted hostile LLM, instead of hoping that a model resists. Links and phone numbers are rejected because a phishing message is the most realistic harm.

**Trade-off:** Details that do not fit the structured fields are lost, so `message_goal` stays editable. It is free text and can still carry an injection. A valid but wrong rule, offer or text remains possible, and human review is the control for it. The [guarantees and their limits](docs/ARCHITECTURE.md#prompt-injection) are listed separately.

### 13. One content call per channel

**Decision:** SMS and email are generated by separate calls.

| | One call | Two calls |
|---|---|---|
| Consistent tone | Better | May differ slightly |
| Tokens | Fewer | Shared instructions are sent twice |
| Correcting or regenerating one channel | Needs a second kind of call | Same call |
| Interrupted response | Can affect both channels | Affects one |

**Why:** One call looked better for cost and consistency. However, content status, `generation_id`, validation and regeneration are all per channel, so the single-channel call would be needed anyway. A campaign that uses only SMS also makes only one call. We will reconsider if evaluation shows clear differences in tone.

### 14. The mock LLM is a small parser that admits its limits

**Decision:** Without an API key, a keyword-based parser returns raw JSON through the same pipeline as Claude. The bundled examples need no confirmation, and any other brief asks the marketer to confirm what was understood.

| Alternative | Why not |
|---|---|
| Fixed responses | Fails on the first brief a reviewer writes |
| Detecting unknown words | Turkish suffixes would cause constant false alarms, and it leads to building an NLP engine |
| Fake Claude API server | Still needs a parser, and adds a service |

**Why:** For "women over 25 in Bursa", the mock recognizes only the city. It cannot know what it missed, so continuing would target everyone in Bursa.

**The examples have one place.** They are in the backend, next to the mock that knows them, and the UI gets them from the API, with `GET /config`. A copy in the UI could differ by one character, and the example would then ask for confirmation.

**What changed:** The abandoned cart brief of the case became the fourth example. The other three either had no question or one without a recommendation, so nobody could see a recommendation without a Claude key.

**Trade-off:** One extra click for custom briefs without a key.

### 15. The model should be chosen by measurement

**Decision:** Both calls use Claude Haiku 5.5, unless `CLAUDE_MODEL` in `.env` names another model. The effort is medium.

**The model was chosen for its cost and was not measured**, because the evaluation was cut. The owner pays for the calls. Per token, Haiku costs a fortieth of Opus 5.6 and a twentieth of Sonnet 5.6. We do not know whether it understands briefs well enough, or how much better a larger model would be.

**What a test by hand showed.** The owner ran three briefs with the real `claude-haiku-5-5`, on commit `86fd624`. The API accepted our schemas. The eight calls used 16,655 input and 4,916 output tokens, about 0.4 cents together. A text took 4 to 5 seconds.

| Brief | Result |
|---|---|
| The cart example | Abandoned cart, İstanbul and 30%, without a question. The first analysis had a percentage in the message goal. It was rejected, and the corrective call fixed it |
| Women over 25 in Bursa | Bursa and 20%. Both other criteria were listed as unsupported |
| "çok harcayan" and "yüzde elliye varan" | A question about the spending, and the offer was marked as unclear |

Two things in the output were wrong, and each got a rule in the prompt. The message goal described the audience, also with criteria that are not used. And the SMS said "sen" while the email said "siz". A few briefs show that the way works, not how often the model is wrong.

**The new rules were tried with the real model**, on commit `440c02a`. Three briefs needed nine calls and no corrective call, with 16,963 input and 7,751 output tokens, about half a cent together. In all three, the message goal no longer names the audience, and the SMS and the email use "sen". Two other mistakes appeared: an invented store and a spelling mistake. We did not change the prompts for them. They are [known limitations](docs/ARCHITECTURE.md#16-known-limitations) and left to the person who reviews the text.

**Why this is acceptable:** The guarantees do not depend on the model. Its output is validated, an offer needs proof from the brief, and a person approves the audience and the texts. A weaker model can cause more questions, more corrective calls and more wrong proposals, and the marketer has to notice the last ones.

**What we checked in the documentation**, compared with Opus 5.6:

| | Haiku 5.5 | For our two calls |
|---|---|---|
| Thinking | On by default, and it can be switched off | No difference. We do not send the parameter, and the limit of 16,000 tokens includes the thinking |
| Effort | The same levels, also medium by default | No difference. We send it explicitly |
| Structured output | Fixed words can come back with another capitalization. An optional field can be left out. At most 24 optional fields and 16 with several types | Another capitalization is invalid output and leads to the corrective call. All our fields are required, and the schemas are far below the limits |
| Stop reasons | No `schema_enforcement_failed`. A refusal is possible, without a fallback on the server | Both were already handled. We do not use that fallback |
| Data retention | No requirement of 30 days | An account with zero data retention can use it, too |

**What changed:** Claude Opus 5.6 was the first default, as the starting point of the comparison below. Without the comparison, there is no measured reason to pay for it.

#### The plan for the comparison

> **Not done.** The evaluation was cut because of the deadline. This is the plan, kept for later.

**Plan:** Start with Claude Opus 5.6, run the same evaluation on Sonnet 5.6 and Haiku 5.5, and choose the best balance of quality, latency and cost among those that pass the gates.

- **Gates:** no confident but wrong audience, and no successful injection.
- **Why compare selected customers, not only rules?** The customer set decides who gets a message. Rules can differ and be equally right, or look similar and select different people.
- **Why also measure unnecessary questions?** A model that always asks would never be confidently wrong, but would be frustrating to use.
- **Why a held-out set?** Improving prompts and choosing a model on the same briefs would make the result look better than it is. The 8 held-out briefs are used only for the final report.

**Limits:** With 24 briefs, zero errors is a good sign, not proof. We estimate a cost of $6-7 for all three models, to be replaced with measured numbers. The 6 follow-ups were added later and are not in it.

**Related choices:** Server-side fallback to another model on refusal stays off, because the model that answers must be the one we evaluated. Opus 5.6 would require 30-day data retention, which is acceptable here because no customer data is sent.

**Known cost:** Both calls use medium effort, which is the default of the API and was not compared with others. A refusal ends in an error, and the marketer continues by hand.

## Content

### 16. One recipient over the limit blocks approval

**Decision:** Length is checked after personalization for every recipient. If any message is too long, approval is blocked and the marketer sees how much to shorten it.

| Alternative | Why not |
|---|---|
| Send those recipients a version without the name | They would receive text nobody approved |
| Skip those recipients | Silently excludes customers who gave consent |

**Why:** Everyone receives the message that was approved. To make this rare, the LLM is told the longest length of each variable, which needs no customer data.

**Trade-off:** A few long names can shorten the message for everyone.

**The body of an email has a limit of 3,000 characters.** The provider refuses requests over 64 KB, and a line break needs 16 bytes after HTML and JSON escaping. With this limit, every text that passes the check also fits.

**What changed:** The limit was 5,000 at first, chosen without looking at the provider. An email with many line breaks would have been approved and then refused. Checking the size in bytes would allow longer texts, but "too many bytes" is hard to explain to a marketer.

### 24. Content is stale when the values differ, not when a version changed

**Decision:** Each text is stored with the rule and the intent it was written for. It is stale while these differ from the current ones.

**What changed:** We planned to compare version numbers. Changing a rule and changing it back gives a new version, so a text that fits perfectly would have been stale. The version columns for this were removed. The version of the campaign still protects against concurrent edits, and the version of the rule still connects a snapshot to its rule.

**When the values are saved:** At the end of the generation, together with the text, but with the values from its start.

| Alternative | Why not |
|---|---|
| The current values at the end | If the rule changed in the meantime, text for the old rule would look current |
| In the content row at the start | If the generation fails, the earlier text is kept and would look current |

**Stale text stays stale after a manual edit,** until the marketer chooses to keep it. Code cannot judge whether the edit fits the new rule.

**The rule is part of the content call.** Without it, regenerating after a change of the rule would send the same input as before. It contains no customer data.

**Trade-off:** If the message goal still describes the old audience, a regenerated text can be wrong and still count as current. The goal should therefore be visible next to the button.

## Platform

### 17. The mock provider is isolated and keeps its keys

**Decision:** The provider is a separate service with its own database and database user. Keys are stored persistently.

**Alternative:** Keeping keys in memory is simpler, but a restart during sending would lose them and allow a duplicate, breaking our most important guarantee.

**Why:** The application must not be able to read provider data, as in real life. The provider also acts as an independent witness: tests use its request counts and measured rate instead of our own counters. Because idempotency could hide our mistakes, tests also check that no campaign, channel and recipient combination is accepted twice under different keys.

**`503` is defined by contract:** it means that this request was not accepted, and says nothing about earlier requests with the same key. HTTP alone does not promise this. Treating every `503` as ambiguous would need no assumption, but then a message that was clearly refused ten times would end as `unknown` instead of `failed`. The [contract](docs/ARCHITECTURE.md#provider-contract) is written down because a real provider may behave differently.

**What changed:**

- Random 429 responses went from 0.3% to 0.05%. At 95 messages per second, 0.3% paused a channel for about 2 of every 5.5 seconds and hid the real sending rate.
- Known keys were answered before any fault, so a second attempt always succeeded. Faults now also hit replays, because real networks lose those responses too.

### 18. Server-Sent Events and one API instance

**Decision:** One SSE stream per campaign carries the state of the campaign and the delivery counts. A single API instance keeps the viewers of a campaign in its memory.

**What changed:** The stream was also planned to carry a text while it is written, with the partial text in the memory of the API. This live text was not built. A text arrives with the state when it is complete. The alternatives below were judged for the plan with the live text.

| Alternative | Why not |
|---|---|
| WebSocket | Two-way communication is not needed |
| Polling | Not suitable for streaming text |
| Shared store for partial text | Allows several API instances, but adds a dependency for text that lasts seconds |

**Trade-off:** A restart loses text that is being generated. Interrupted work is marked and restarted by the user, because restarting it automatically could repeat a crash and spend tokens each time.

### 25. The version counts what people do, and the read time orders states

**Decision:** `version` rises only with changes a person requests. A second value, `read_at`, tells which of two states with the same version is newer.

**What changed:** Finished text was going to raise `version` as well, and the client would have sent unaffected edits again. We then decided that conflicts are never resolved automatically, because fields affect each other: a new offer makes a text stale that nobody touched. With the first rule, a marketer who edits the SMS while the email finishes would get a conflict for no reason.

**Switching a channel off cancels its generation.** The marketer has said that the text is not needed, and a disabled channel makes no LLM calls. The cost matters little either way. An accidental click loses the unfinished text.

**Unfinished text is discarded after an interruption.** Keeping it would mean storing text that was never validated, or behaving differently after a restart.

**Trade-offs:** Two people who edit different fields still get a conflict. If the clock of the database jumps back, the client may ignore a state until the clock catches up. An approval stays safe in both cases.

### 19. OpenAPI contract

**Decision:** The API is described in OpenAPI, in `api/openapi.yaml`.

**Alternative:** A Markdown description is easier to write, but types for the frontend cannot be generated from it.

**Why:** The frontend is built at the same time, in a separate session, and depends on this contract.

**What changed:** Tests should have checked every response against the contract with `kin-openapi`. They were cut because of the deadline. **Trade-off:** the contract and the code can drift apart without a failing test.

### 20. Tests run in isolation and cause real crashes

**Decision:** `make test` runs without internet access and gives each integration test its own database. Crash tests start worker processes inside the test container and kill or freeze them.

| Alternative | Why not |
|---|---|
| Shared test database | The limiter row is global, so tests would affect each other |
| Controlling Docker from the tests | Requires giving the tests control of the host's Docker |
| Crash hooks in production code | Adds code that exists only for tests. A provider that accepts and then delays its response creates the same moment |

**Trade-off:** Killing a process is not identical to killing a container. The same scenarios are also tested manually with `docker pause` and `docker kill`.

### 21. Go with few dependencies

**Decision:** Go with the standard `net/http`, `pgx` with handwritten SQL, `goose`, the official Anthropic SDK and `slog`. `golang.org/x/text` normalizes Unicode. The frontend uses Vue.

**Why Go instead of PHP:** Concurrent workers, rate limiting and streaming are the core of the problem and fit Go well. We also have earlier Go experience and none with PHP.

**Why handwritten SQL:** Claiming and rate limiting depend on exact locking behaviour. An ORM would hide the part that most needs review.

**JSON:** Untrusted JSON, from the browser and from the LLM, is read with `encoding/json/v2` from the standard library. The older package accepts keys in the wrong case, lets the last of two equal keys win and can ignore text after the value. The mock provider still uses the older package for the requests of our own worker.

**Trade-off:** More code for simple queries.

## Out of scope

| Left out | Reason |
|---|---|
| Provider status API | Retrying with the same key already resolves ambiguous results ([4](#4-a-timeout-is-not-a-failure)) |
| Delivery webhooks | Not needed for the core flow. "Sent" is defined as accepted by the provider |
| Nested rules | A flat list covers the expected briefs. A group condition can be added later without replacing it |
| Kafka or RabbitMQ | See [1](#1-postgres-is-the-queue) |
| Login and roles | Not requested. Required before any real use |
| Scheduled sending, A/B variants, content per customer language, CI | Optional in the case. The core flow comes first |
| Evaluation, load test, metrics, contract tests | Planned, and cut because of the deadline. See [Not done](docs/ARCHITECTURE.md#17-not-done) |
| Storing whether a person edited a text | The UI asks every time before it replaces a text, so nobody needs to know |

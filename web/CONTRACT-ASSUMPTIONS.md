# Contract assumptions

This is everything the frontend guesses about the API. A draft of `api/openapi.yaml` exists on branch `phase-5a-llm-output` (`bc863d1`). The types are not generated from it yet, that is checkpoint F2. Until then, only the edit of audience and details and its errors were written with the draft open; everything else is still the earlier guess. All of it is in `src/api/types.ts`, `src/api/index.ts` and `src/dev/fixtures.ts`, so only these files should change when the contract arrives.

Not guessed, and used with exactly these names: `Clarification` with its `counts`, `Question`, `Option` and `Recommended` from `internal/campaign` (branch `phase-5a-llm-output` at `a79d451`), the codes of a failed analysis, the answer format, `blockers`, `warnings` and `lengths` from section 7 of the architecture, and the paths and event names from section 11.

## Addresses

| Guess | Used for |
|---|---|
| The browser calls `/api/...`, and the proxy removes `/api` | A page and an API resource are both `/campaigns/{id}`. nginx has to do the same as the dev server |
| `GET /campaigns` returns a list without a wrapper or pages | Campaign list |
| `POST /campaigns` takes `{brief}` and returns the whole campaign | New campaign |
| An error has the body `{code, field?, meta?, problems?}`. `problems` lists every invalid field as `{code, field, meta?}` | Every error text, and the errors at the fields |
| A `409` for the version also carries the current campaign | Conflicts, in F2 |

## Configuration

| Field | Guess |
|---|---|
| `llm` | `mock` or `claude`. An unknown value is shown as it is |
| `demo_tools` | Boolean. Not used yet |
| `examples` | List of `{title, brief}` |

## Campaign

| Field | Guess |
|---|---|
| `id`, `version`, `read_at`, `status`, `title`, `brief`, `created_at`, `approved_at` | Names. `title` is never empty: the brief until there is a message goal. Times are ISO 8601 |
| `error` | `{code}`, why the analysis failed |
| `clarification` | The open questions, or `null` |
| `history` | List of `{clarification, submission, answered_at}`, the oldest first |
| `rule`, `intent` | The stored values, or `null` before the review |
| `offer_evidence` | `{quote, source}`. `source` is `brief` or `answer`. `null` with an offer means that a person set it |
| `assumptions` | List of `{condition, field, value}`. Only those that still apply to `rule` |
| `unsupported` | List of texts, the criteria that are not used |
| `snapshot` | `{id, matched, customers, sms, email, counted_at, expires_at}`. `sms` and `email` are the people who can receive each channel |
| `blockers`, `warnings`, `lengths` | Lists, never `null` |
| `delivery` | List of `{channel, counts}`. `counts` has all six statuses, also those with 0. Empty before approval |

## Channel (`channels[]`)

Both channels are always in the list, also one that is not selected.

| Field | Guess |
|---|---|
| `channel`, `selected`, `status` | `status` is `empty`, `generating`, `ready`, `incomplete` or `failed` |
| `recipients` | Number of people who can receive this channel, also when it is not selected |
| `message` | `{subject?, body}` as written, or `null`. Stays while a new text is being written |
| `error` | `{code}`, why the last attempt failed |
| `previews` | List of `{customer: {first_name, last_name, city}, message}`, rendered by the server |
| `stale` | `{changed, rule, intent}`. Not used yet. `content_stale` alone decides |
| `draft` | `{generation_id, last_seq, text, reason?}`. Not used yet |

## List (`GET /campaigns`)

`id`, `title`, `status`, `created_at` and `unknown_count`, the number of messages that are not confirmed.

## Requests

| Request | Guess |
|---|---|
| Edit audience or details | `{version, rule?, intent?}`. After a failed analysis both are sent together |
| Set the audience during the questions | `rule` in the answers. The audience questions are then left out |
| Save a text | `{version, channel, message}`. An email always sends both parts |
| Select channels | `{version, channels}`, the whole new selection |
| Write or shorten | `{version, channel, shorten}` |
| Count again | `{version}` |
| Approve | `{version, snapshot_id, acknowledged, rule, intent, channels, messages}`. `messages` maps a channel to its text and contains only selected channels. `acknowledged` contains exactly the codes that require it |

## Codes

| Place | Codes |
|---|---|
| Writing a text | `timeout`, `invalid_output`, `llm_error`, `interrupted`, `internal_error`, the same as for the analysis |
| Fields of a rule and an intent | `empty_rule`, `missing_value`, `unknown_city`, `invalid_amount`, `out_of_range`, `invalid_range`, `too_long`, `control_character`, `percentage_not_allowed`, with fields such as `conditions[0].within_days` and `intent.message_goal` |
| Requests | `invalid_input`, `not_found`, `version_conflict`, `stale_answers`, `already_approved`, `campaign_locked` |

Every other code gets a general text. These two are made by the frontend and never come from the API: `server_unreachable` and `not_connected`.

## Live updates

`content_delta` carries `{channel, generation_id, seq, field, text}`. `seq` starts at 1 and increases by 1 within one generation, over both fields of an email. Only the pure function for it exists.

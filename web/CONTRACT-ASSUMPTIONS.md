# Contract assumptions

The API is described in `api/openapi.yaml`, and `src/api/contract.ts` is generated from it. `npm test` fails if the two differ. This file lists only what the frontend assumes beyond the contract.

| Assumption | Used for |
|---|---|
| The browser calls `/api/...`, and the proxy removes `/api` | A page and an API resource are both `/campaigns/{id}`. The dev server does this, and nginx has to do the same |
| An unknown code, status or condition can appear at any time | Each gets a general text. Two codes are made by the frontend and never come from the API: `server_unreachable` and `stream_lost` |
| A `409` that contains a campaign which already has the change means that the change was saved | An edit that is sent again after a lost answer. `src/logic/conflict.ts` compares conditions without their order, and the message goal in NFC with single spaces, because the server stores them like that |
| A snapshot that gets too old does not cause an event | The notice "Count again" then appears with the answer to the approval, and not before |

## Can still change

`content_delta` and `draft` are marked with `x-may-change: 5d`, the live text. The function that reads them exists (`src/logic/draft.ts`), but no screen uses it. Until then, a text appears when it is complete.

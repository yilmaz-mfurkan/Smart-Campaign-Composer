# Web

The Vue application for Smart Campaign Composer.

| Command | Purpose |
|---|---|
| `npm ci` | Install the packages |
| `npm run dev` | Start on <http://localhost:5173>. API requests go to the application in Docker on <http://127.0.0.1:8088>, or to `APP_URL` if it is set |
| `npm test` | Unit and render tests. Also checks that the types fit the contract |
| `npm run types` | Generate `src/api/contract.ts` after `api/openapi.yaml` has changed |
| `npm run build` | Type check and production build in `dist/` |

<http://localhost:5173/dev> shows every screen in its main states with invented data, and prints what each button would send. It needs no API and is not part of the production build.

| Folder | Content |
|---|---|
| `src/api` | All types and all requests. Nothing else calls the API |
| `src/logic` | Pure functions: order of states, counts, answers, approval |
| `src/wording` | Every text for a code, a rule or a status |
| `src/components`, `src/screens` | They get a campaign and report an action. They never send anything |
| `src/pages` | Load data, follow changes and send actions |
| `src/dev` | Development page and its data |

`Dockerfile` builds the application and serves it with nginx. `nginx.conf` also forwards `/api/...` to the API and removes the prefix.

What is assumed beyond the contract is in [CONTRACT-ASSUMPTIONS.md](CONTRACT-ASSUMPTIONS.md).

# Smart Campaign Composer

A marketer describes a campaign in plain language. An LLM proposes the audience and writes the SMS and email text, the marketer reviews and approves, and the system sends the messages through a mock provider and shows progress live.

> **Status:** a campaign goes from the brief to the last message through the API, with Claude or with a mock LLM. The live text and the user interface are not part of this version yet.

## Run

Needs Docker with Compose 2.24 or newer. No configuration is required.

```bash
docker compose up --build
```

The API is then available at <http://localhost:8088>:

| Address | Answers |
|---|---|
| `/healthz` | Is the process running? |
| `/readyz` | Can it reach its database? |
| `/config` | Is Claude or the mock LLM active? |
| `/campaigns` | The campaigns. All requests are described in [api/openapi.yaml](api/openapi.yaml), without the `/api` prefix that the proxy of the frontend will remove |

To change the port or use Claude instead of the mock LLM, copy `.env.example` to `.env` and edit it. The Claude key is read only from that file, never from your shell. `/config` says which LLM is active. With a key, every new campaign costs money: usually one call to read the brief, one more for each round of answers in your own words, and one for each text.

After changing or pulling code, stop the application first. With Compose 2.38, the first `up --build` after a plain `up` can keep running the old containers without an error.

```bash
docker compose down && docker compose up --build
```

`docker compose down` keeps the data. To start again with fresh demo data, whose dates are relative to the first start, delete the volume:

```bash
docker compose down -v
```

## Mock provider

It simulates a vendor that sometimes fails: errors, dropped connections, delays and rate limiting. The rates are in `.env.example`. How it behaves is described in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md#9-mock-provider).

It is reachable only inside the Compose network. To call it by hand, open a shell there:

```bash
docker run --rm -it --network smart-campaign-composer_default golang:1.27.5-bookworm bash
```

For example, `curl http://provider:8080/admin/report` shows what really arrived.

## Test

Needs Docker and Make. The tests use their own containers, so the application can keep running. The first run downloads images and Go modules, and the tests themselves run without internet access.

```bash
make test
```

To run some of the tests, pass arguments for `go test`:

```bash
make test ARGS="-run 'Isolation|Seed' -v"
```

## Documents

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): how the system works
- [DECISIONS.md](DECISIONS.md): why it works that way
- [AGENTS.md](AGENTS.md): working rules for AI agents and developers
- [ai-sessions/](ai-sessions/README.md): records of the AI sessions

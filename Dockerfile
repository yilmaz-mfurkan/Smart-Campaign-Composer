# syntax=docker/dockerfile:1

FROM golang:1.27.5-bookworm AS deps
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download

# Runs the tests. The container has no internet access, so everything the tests
# need must already be in this image. The Debian image is used because the race
# detector needs a C compiler.
FROM deps AS test
ENV GOPROXY=off
# Compile the standard library and the dependencies once, so that a code change
# does not repeat it.
RUN go build -race std github.com/jackc/pgx/v5/pgxpool github.com/jackc/pgx/v5/stdlib \
    github.com/pressly/goose/v3 github.com/anthropics/anthropic-sdk-go/v2
COPY . .

FROM deps AS build
ARG SERVICE
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -o /out/service ./cmd/${SERVICE}

# Last stage, and therefore the default. Alpine provides wget for health checks.
FROM alpine:3.25.1 AS runtime
COPY --from=build /out/service /service
USER nobody
ENTRYPOINT ["/service"]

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
# Compile the standard library once, so that a code change does not repeat it.
RUN go build -race std
COPY . .

# One Dockerfile for all services:
#   docker build --build-arg SERVICE=movie -t movie .
FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG SERVICE
# cgo is needed by the Kafka client library.
RUN CGO_ENABLED=1 go build -o /out/app ./${SERVICE}/cmd

FROM debian:bookworm-slim
ARG SERVICE
WORKDIR /app
RUN useradd --uid 10001 app && mkdir uploads && chown app uploads
COPY --from=build /out/app ./
COPY ${SERVICE}/configs/default.yaml ./
USER 10001
ENTRYPOINT ["/app/app"]

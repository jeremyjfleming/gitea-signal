FROM golang:1.19-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN go build -buildvcs=false -o gitea-signal .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/gitea-signal .
ENTRYPOINT ["./gitea-signal", "-config", "/config/config.yaml"]

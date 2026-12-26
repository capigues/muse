FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /muse-server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ffmpeg ca-certificates
COPY --from=builder /muse-server /usr/local/bin/muse-server
EXPOSE 8080
ENTRYPOINT ["muse-server"]

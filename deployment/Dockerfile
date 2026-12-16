# Build stage
FROM golang:1.25.4-alpine3.21 AS builder

RUN apk --update add --no-cache tzdata ca-certificates openssh-client git

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o main .

# Run stage
FROM alpine:3.21

RUN apk --update add --no-cache tzdata ca-certificates

WORKDIR /app/
COPY --from=builder /app/main .

EXPOSE 8000

HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://localhost:8000/healthz || exit 1

ENTRYPOINT [ "./main" ]

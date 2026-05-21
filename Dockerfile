FROM golang:1.25-alpine AS builder

WORKDIR /src

RUN apk add --no-cache ca-certificates git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/server ./cmd/server
RUN GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.27.1

FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates

COPY --from=builder /out/server /usr/local/bin/server
COPY --from=builder /out/goose /usr/local/bin/goose
COPY migrations ./migrations

EXPOSE 8080

CMD ["server"]

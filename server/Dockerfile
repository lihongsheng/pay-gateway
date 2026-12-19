FROM golang:1.25.11-alpine AS build
WORKDIR /src
ARG GOPROXY=https://goproxy.cn,direct
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gateway ./cmd/server

FROM alpine:3.21
WORKDIR /app
COPY --from=build /gateway /app/gateway
EXPOSE 8989
ENTRYPOINT ["/app/gateway", "-c", "config/config.yaml"]

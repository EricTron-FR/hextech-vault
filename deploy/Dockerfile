# Built on the Raspberry itself, so natively arm64. No cgo: the SQLite driver is pure Go.
# Keep in step with the go directive of go.mod.
# The web app is built first and embedded in the Go binary.
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -o /collector ./cmd/collector

FROM alpine:3
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Europe/Paris DATA_DIR=/data
VOLUME /data
COPY --from=build /collector /collector
ENTRYPOINT ["/collector"]

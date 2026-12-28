FROM node:24-alpine AS web
WORKDIR /web
ENV NEXT_TELEMETRY_DISABLED=1
COPY frontend/package*.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.26-alpine AS api
WORKDIR /api
COPY backend/go.* ./
RUN go mod download
COPY backend/ ./
RUN go test ./... && CGO_ENABLED=0 go build -o /chaim .

FROM alpine:3.23
COPY --from=api /chaim /chaim
COPY --from=web /web/out /web
USER 10001
ENTRYPOINT ["/chaim"]

FROM node:26-alpine AS web
WORKDIR /src
COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci
COPY apps/web ./
RUN npm run build

FROM golang:1.27-alpine AS api
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server

FROM alpine:3
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H app
COPY --from=api /server /server
COPY --from=web /src/dist /web
ENV WEB_DIR=/web PORT=8080
USER app
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s CMD wget -qO /dev/null http://127.0.0.1:8080/health || exit 1
CMD ["/server"]

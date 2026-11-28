# The Goma Gateway release Admin targets. Its CLI signs provider bundles
# (GOMA_BUNDLE_SIGNING_KEY) with the gateway's own serialization, so keep it on
# the same release as your gateways.
ARG GOMA_GATEWAY_VERSION=1.2.2

FROM jkaninda/goma-gateway:${GOMA_GATEWAY_VERSION} AS gateway

# UI Builder Stage
FROM node:26-alpine AS ui-builder

WORKDIR /app/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ .
RUN npm run build

# Go Builder Stage
FROM golang:1.27-alpine AS build

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=2026-03-25


WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY internal/ internal/
COPY utils/ utils/

# Stage the built dashboard where //go:embed reads it (see internal/web), so the
# binary serves the UI itself.
COPY --from=ui-builder /app/web/dist internal/web/dist

# Build the binary
RUN CGO_ENABLED=0 go build \
    -ldflags "-s -w -X 'github.com/jkaninda/goma-admin/internal/config.Version=${VERSION}' -X 'github.com/jkaninda/goma-admin/internal/config.CommitID=${COMMIT}' -X 'github.com/jkaninda/goma-admin/internal/config.BuildDate=${BUILD_DATE}'" \
    -o /bin/goma ./cmd
# Final Stage
FROM alpine:3.21

ENV TZ=UTC

# Install runtime dependencies
RUN apk --update --no-cache add tzdata ca-certificates curl

# Copy built binary — the dashboard is embedded in it, so no static assets ship
# alongside and GOMA_WEB_DIR stays unset.
COPY --from=build /bin/goma /usr/local/bin/goma
RUN chmod a+x /usr/local/bin/goma && ln -s /usr/local/bin/goma /goma

# The gateway CLI, installed under another name: Admin's own binary is goma.
COPY --from=gateway /usr/local/bin/goma /usr/local/bin/goma-gateway
ENV GOMA_GATEWAY_BINARY=/usr/local/bin/goma-gateway

WORKDIR /app
EXPOSE 9000

ENTRYPOINT ["/goma"]

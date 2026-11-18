# Multi-stage build for the gateway-agent + aigw CLI + control-plane.
# Phase 12 artifact (master plan §16, §23).
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -o /out/gateway-agent ./apps/gateway-agent \
 && CGO_ENABLED=0 go build -o /out/aigw          ./apps/aigw-cli \
 && CGO_ENABLED=0 go build -o /out/control-plane  ./apps/control-plane

FROM gcr.io/distroless/static-debian12 AS control-plane
COPY --from=build /out/control-plane /control-plane
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/control-plane"]

FROM alpine:3.20 AS gateway
RUN apk add --no-cache git
COPY --from=build /out/gateway-agent /usr/local/bin/gateway-agent
COPY --from=build /out/aigw /usr/local/bin/aigw
ENTRYPOINT ["gateway-agent"]

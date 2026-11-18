.PHONY: build test vet cli daemon control-plane web fmt all
all: build test
build:          ; go build ./...
test:           ; go test ./...
vet:            ; go vet ./...
fmt:            ; gofmt -w .
cli:            ; go run ./apps/aigw-cli doctor
daemon:         ; go run ./apps/gateway-agent
control-plane:  ; go run ./apps/control-plane
web:            ; cd apps/admin-console && npm install && npm run dev

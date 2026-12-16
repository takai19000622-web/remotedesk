.PHONY: test build-web build-server build-agent build-windows-agent build-all clean

test:
	go test -v ./pkg/... ./server/... ./agent/...
	cd web && npm test

build-web:
	cd web && npm run build

build-server:
	mkdir -p dist
	go build -ldflags="-s -w" -o dist/remotedesk-server ./server/cmd/server

build-agent:
	mkdir -p dist
	go build -ldflags="-s -w" -o dist/remote-agent-linux-amd64 ./agent/cmd/agent

build-windows-agent:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/remote-agent-windows-amd64.exe ./agent/cmd/agent

build-all: build-web build-server build-agent build-windows-agent

clean:
	rm -rf dist web/dist

.PHONY: test build-web build-server build-windows-server build-agent build-windows-agent build-windows-kit build-all clean

test:
	go test -v ./pkg/... ./server/... ./agent/...
	cd web && npm test

build-web:
	cd web && npm run build

build-server:
	mkdir -p dist
	go build -ldflags="-s -w" -o dist/remotedesk-server ./server/cmd/server

build-windows-server:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/remotedesk-server-windows-amd64.exe ./server/cmd/server

build-agent:
	mkdir -p dist
	go build -ldflags="-s -w" -o dist/remote-agent-linux-amd64 ./agent/cmd/agent

build-windows-agent:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/remote-agent-windows-amd64.exe ./agent/cmd/agent

build-windows-kit: build-web build-windows-server build-windows-agent
	python3 -c "\
import os, zipfile; \
kit = 'dist/RemoteDesk-Windows-Kit.zip'; \
zf = zipfile.ZipFile(kit, 'w', zipfile.ZIP_DEFLATED, compresslevel=6); \
zf.write('dist/remotedesk-server-windows-amd64.exe', 'RemoteDesk-Windows-Kit/remotedesk-server.exe'); \
zf.write('dist/remote-agent-windows-amd64.exe', 'RemoteDesk-Windows-Kit/remote-agent.exe'); \
[zf.write(os.path.join(r, f), os.path.join('RemoteDesk-Windows-Kit', os.path.relpath(os.path.join(r, f), 'scripts/windows'))) for r, _, fs in os.walk('scripts/windows') for f in fs]; \
[zf.write(os.path.join(r, f), os.path.join('RemoteDesk-Windows-Kit/web/dist', os.path.relpath(os.path.join(r, f), 'web/dist'))) for r, _, fs in os.walk('web/dist') for f in fs]; \
zf.close(); \
print('Built', kit, round(os.path.getsize(kit)/1024/1024, 2), 'MB')"

build-all: build-web build-server build-windows-server build-agent build-windows-agent build-windows-kit

clean:
	rm -rf dist web/dist

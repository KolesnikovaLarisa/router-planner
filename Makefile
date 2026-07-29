.PHONY: build build-cpp build-go run test test-cpp test-go clean

# ── C++ engine ────────────────────────────────────────────────────────────────

build-cpp:
	cd engine/build && cmake .. -G "MinGW Makefiles" -DCMAKE_BUILD_TYPE=Release 2>/dev/null || true
	cd engine/build && mingw32-make

test-cpp: build-cpp
	cd engine/build && ./test_ahp.exe && ./test_dijkstra.exe

# ── Go server ─────────────────────────────────────────────────────────────────

build-go:
	go build -o server.exe ./cmd/server

test-go:
	go test ./...

# ── Combined ──────────────────────────────────────────────────────────────────

build: build-cpp build-go

run: build-cpp build-go
	ENGINE_PATH=./engine/build/route_engine.exe ./server.exe

test: test-cpp test-go

# ── Cleanup ───────────────────────────────────────────────────────────────────

clean:
	cd engine/build && mingw32-make clean
	del /f /q server.exe 2>nul || true

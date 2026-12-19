.PHONY: all build test sdk run clean
all: build sdk

build:
	mkdir -p bin
	go build -o bin/webonium-daemon ./daemon
	go build -o bin/webonium ./cli

test:
	go vet ./...
	go test ./...

sdk:
	cd sdk && npm install --no-audit --no-fund && npm run build

# Run everything locally; open http://127.0.0.1:7071/
run: build sdk
	./bin/webonium-daemon -shell shell-ui -sdk sdk/dist/webonium-sdk.js

clean:
	rm -rf bin sdk/dist sdk/node_modules

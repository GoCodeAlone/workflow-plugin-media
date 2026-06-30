.PHONY: build test install-local clean

build:
	go build -o workflow-plugin-media ./cmd/workflow-plugin-media

test:
	go test ./...

install-local: build
	wfctl plugin install --local .

clean:
	rm -f workflow-plugin-media

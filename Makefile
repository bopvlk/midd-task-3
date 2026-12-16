.PHONY: check fmt vet lint test race

# Run everything before pushing
check: fmt vet lint race

# Fails if any file is not gofmt-ed
fmt:
	@test -z "$$(gofmt -l .)" || (echo "not formatted:"; gofmt -l .; exit 1)

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test:
	go test -race -v ./...

# Repeat tests on different CPU counts to catch rare interleavings
race:
	go test -race -count=100 -cpu=1,4,8 ./...

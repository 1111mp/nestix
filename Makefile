export GOWORK := off

.PHONY: test examples shop try vet race check build

test:
	./tests/t01.sh

try:
	@sh ./scripts/try.sh

examples:
	python3 -B tests/examples.py

shop:
	./tests/shop.sh

vet:
	go vet -mod=readonly ./...

race:
	go test -mod=readonly -race -count=1 -timeout=20m ./...

check: vet race test
	go mod tidy -diff

build:
	go build -mod=readonly -o bin/nestix ./cmd/nestix

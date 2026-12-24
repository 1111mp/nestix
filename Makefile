export GOWORK := off

.PHONY: test shop try vet race check build

test:
	./tests/t01.sh

try:
	@sh ./scripts/try.sh

shop:
	./tests/shop.sh

vet:
	go vet -mod=readonly ./...

race:
	go test -mod=readonly -race -count=1 ./...

check: vet race test
	go mod tidy -diff

build:
	go build -mod=readonly -o bin/ginapp ./cmd/ginapp

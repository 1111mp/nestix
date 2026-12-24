export GOWORK := off

.PHONY: test shop vet race check build

test:
	./tests/t01.sh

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

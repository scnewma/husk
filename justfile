import? 'justfile.local'

build:
    mkdir -p bin
    GOOS=linux GOARCH=amd64 go build -o bin/husk ./cmd/husk/

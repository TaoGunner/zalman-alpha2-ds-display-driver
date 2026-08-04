BIN := zalman-alpha2-ds
IMAGE := zalman-alpha2-ds
CONTAINER := zalman-alpha2-ds-extract

.PHONY: help all build run test vet fmt tidy clean docker-build install uninstall

help:
	@echo "zalman-alpha2-ds — build and install helper"
	@echo ""
	@echo "Targets:"
	@printf "  %-16s %s\n" "make" "show this help (default)"
	@printf "  %-16s %s\n" "make build" "build the binary"
	@printf "  %-16s %s\n" "make run" "build and run"
	@printf "  %-16s %s\n" "make test" "run tests"
	@printf "  %-16s %s\n" "make vet" "run go vet"
	@printf "  %-16s %s\n" "make fmt" "format code (gofmt)"
	@printf "  %-16s %s\n" "make tidy" "prune go.mod"
	@printf "  %-16s %s\n" "make clean" "remove the binary"
	@printf "  %-16s %s\n" "make docker-build" "build the binary in Docker"
	@printf "  %-16s %s\n" "make install" "install as a systemd service (sudo)"
	@printf "  %-16s %s\n" "make uninstall" "remove the service and files (sudo)"

all: build

build:
	@command -v pkg-config >/dev/null 2>&1 || { echo "error: pkg-config not found (needed for cgo/libusb)" >&2; exit 1; }
	@pkg-config --exists libusb-1.0 || { echo "error: libusb-1.0 dev not found (install libusb-1.0-0-dev)" >&2; exit 1; }
	go build -o $(BIN) .

run: build
	./$(BIN)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -s -w .

tidy:
	go mod tidy

clean:
	rm -f $(BIN)

docker-build:
	docker build -t $(IMAGE):latest .
	docker create --name $(CONTAINER) $(IMAGE):latest /bin/true
	docker cp $(CONTAINER):/usr/local/bin/zalman-alpha2-ds ./$(BIN)
	docker rm $(CONTAINER)

install:
	sudo ./install.sh

uninstall:
	sudo ./install.sh uninstall

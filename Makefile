BIN_DIR := bin
HOTRELOAD_BIN := $(BIN_DIR)/hotreload
TESTSERVER_BIN := $(BIN_DIR)/server

.PHONY: all build testserver demo clean

all: build

build:
	mkdir -p $(BIN_DIR)
	go build -o $(HOTRELOAD_BIN) ./cmd/hotreload

testserver:
	mkdir -p $(BIN_DIR)
	go build -o $(TESTSERVER_BIN) ./testserver

demo: build
	mkdir -p $(BIN_DIR)
	GO111MODULE=on go build -o $(TESTSERVER_BIN) ./testserver
	$(HOTRELOAD_BIN) --root ./testserver --build "go build -o ./bin/server ./testserver" --exec "./bin/server"

clean:
	rm -rf $(BIN_DIR)


BIN := bin/keyghost
AGENT_DIR := agent-macos
MOCK_EVENTS := fixtures/events.jsonl
REAL_SMOKE_OUT := /tmp/keyghost-real-agent.out
REAL_SMOKE_ERR := /tmp/keyghost-real-agent.err
INPUT_SMOKE_OUT := /tmp/keyghost-input-smoke.out
INPUT_SMOKE_ERR := /tmp/keyghost-input-smoke.err
INPUT_SMOKE_OSA_OUT := /tmp/keyghost-input-osascript.out
INPUT_SMOKE_OSA_ERR := /tmp/keyghost-input-osascript.err
.PHONY: test build install uninstall agent run mock smoke v01-profile-flow v01-check v01-real-agent-smoke v01-input-smoke v01-acceptance doctor clean

test:
	go test ./...

build: agent
	go build -o $(BIN) ./cmd/keyghost
	cp $(BIN) keyghost

install: build
	cp keyghost /usr/local/bin/keyghost
	cp agent-macos/.build/debug/keyghost-agent /usr/local/bin/keyghost-agent

uninstall:
	rm -f /usr/local/bin/keyghost /usr/local/bin/keyghost-agent

agent:
	cd $(AGENT_DIR) && swift build
run: build
	./keyghost

mock: build
	./$(BIN) tui --source mock --mock-events $(MOCK_EVENTS)

smoke: build
	./$(BIN) doctor --json
	tmp_home="$$(mktemp -d)"; \
	HOME="$$tmp_home" ./$(BIN) profile init-defaults; \
	HOME="$$tmp_home" ./$(BIN) profile use NuPhy-Air60-V2; \
	HOME="$$tmp_home" ./$(BIN) tui --source mock --mock-events $(MOCK_EVENTS) --interactive=false >/tmp/keyghost-smoke-60.out; \
	HOME="$$tmp_home" ./$(BIN) profile use NuPhy-Air75-V2; \
	HOME="$$tmp_home" ./$(BIN) tui --source mock --mock-events $(MOCK_EVENTS) --interactive=false >/tmp/keyghost-smoke-80.out; \
	HOME="$$tmp_home" ./$(BIN) profile use NuPhy-Air96-V2; \
	HOME="$$tmp_home" ./$(BIN) tui --source mock --mock-events $(MOCK_EVENTS) --interactive=false >/tmp/keyghost-smoke-100.out; \
	rm -rf "$$tmp_home"

v01-profile-flow: build
	tmp_home="$$(mktemp -d)"; \
	HOME="$$tmp_home" ./$(BIN) profile init-defaults; \
	printf 'NuPhy-Air75-V2\n' | HOME="$$tmp_home" ./$(BIN) profile select; \
	HOME="$$tmp_home" ./$(BIN) profile validate; \
	HOME="$$tmp_home" ./$(BIN) doctor --json | grep '"profile":"ok"'; \
	HOME="$$tmp_home" ./$(BIN) doctor --json | grep '"activeProfile":"NuPhy-Air75-V2"'; \
	HOME="$$tmp_home" ./$(BIN) tui --source mock --mock-events $(MOCK_EVENTS) --interactive=false >/tmp/keyghost-profile-flow.out; \
	rm -rf "$$tmp_home"

v01-check: test smoke v01-profile-flow
	tmp_home="$$(mktemp -d)"; \
	HOME="$$tmp_home" ./$(BIN) profile init-defaults; \
	HOME="$$tmp_home" ./$(BIN) profile validate --name NuPhy-Air60-V2; \
	HOME="$$tmp_home" ./$(BIN) profile validate --name NuPhy-Air75-V2; \
	HOME="$$tmp_home" ./$(BIN) profile validate --name NuPhy-Air96-V2; \
	rm -rf "$$tmp_home"
	./$(BIN) doctor --json | grep '"profileDetail"'
	./$(BIN) doctor --json | grep -E '"accessibility":"(trusted|untrusted)"'
	tmp_home="$$(mktemp -d)"; HOME="$$tmp_home" ./$(BIN) doctor --json | grep '"hints"'; rm -rf "$$tmp_home"
	./$(BIN) doctor --manual-checklist --json | grep '"manualChecks"'
	./$(BIN) doctor --acceptance-report --json | grep '"manualStatus"'

v01-real-agent-smoke: build
	./$(BIN) doctor --json | grep '"accessibility":"trusted"'
	rm -f $(REAL_SMOKE_OUT) $(REAL_SMOKE_ERR) /tmp/keyghost.sock
	./$(BIN) tui --source socket --interactive=false --max-runtime-ms 3000 >$(REAL_SMOKE_OUT) 2>$(REAL_SMOKE_ERR)
	grep 'status=connected' $(REAL_SMOKE_OUT)
	grep 'reason=maxRuntime' $(REAL_SMOKE_OUT)
	test ! -S /tmp/keyghost.sock
	test ! -s $(REAL_SMOKE_ERR)
	! ps -axo command | grep '[k]eyghost-agent --socket /tmp/keyghost.sock'

v01-input-smoke: build
	./$(BIN) doctor --json | grep '"accessibility":"trusted"'
	rm -f $(INPUT_SMOKE_OUT) $(INPUT_SMOKE_ERR) $(INPUT_SMOKE_OSA_OUT) $(INPUT_SMOKE_OSA_ERR) /tmp/keyghost.sock
	./$(BIN) tui --source socket --interactive=false --debug --max-runtime-ms 3000 >$(INPUT_SMOKE_OUT) 2>$(INPUT_SMOKE_ERR) & \
	kgpid="$$!"; \
	sleep 1; \
	osascript -e 'tell application "System Events" to key code 0' >$(INPUT_SMOKE_OSA_OUT) 2>$(INPUT_SMOKE_OSA_ERR); \
	osascript -e 'tell application "System Events" to keystroke "a" using shift down' >>$(INPUT_SMOKE_OSA_OUT) 2>>$(INPUT_SMOKE_OSA_ERR); \
	wait "$$kgpid"
	grep 'status=connected' $(INPUT_SMOKE_OUT)
	grep 'KeyCode: 0' $(INPUT_SMOKE_OUT)
	grep 'Last KeyCode: 0' $(INPUT_SMOKE_OUT)
	grep 'Modifiers: shift' $(INPUT_SMOKE_OUT)
	grep 'reason=maxRuntime' $(INPUT_SMOKE_OUT)
	test ! -S /tmp/keyghost.sock
	test ! -s $(INPUT_SMOKE_ERR)
	test ! -s $(INPUT_SMOKE_OSA_ERR)
	! ps -axo command | grep '[k]eyghost-agent --socket /tmp/keyghost.sock'

v01-acceptance: v01-check v01-real-agent-smoke v01-input-smoke
	./$(BIN) doctor --acceptance-report

doctor: build
	./$(BIN) doctor
clean:
	rm -rf bin keyghost

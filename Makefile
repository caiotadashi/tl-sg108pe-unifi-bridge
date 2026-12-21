OUT := .analise/build
CC51 := sdcc -mmcs51 --std-sdcc11 --opt-code-size -Iembedded
IMAGE ?= .analise/sg108pe.bin
MODULES := ports http journal telemetry reply session
OBJECTS := $(addprefix $(OUT)/,$(addsuffix .rel,$(MODULES)))
HEADERS := $(wildcard embedded/*.h)
NATIVE_CASES := http journal session
NATIVE_BINS := $(addprefix $(OUT)/native/,$(NATIVE_CASES))
SESSION_SOURCES := embedded/session.c embedded/journal.c embedded/ports.c embedded/reply.c
# The host compiler has a single address space.
NATIVE_CPPFLAGS := -D__code= -D__xdata= -Iembedded

.PHONY: test lab integracao test-native
test-native: $(NATIVE_BINS)
	@set -e; for caso in $(NATIVE_BINS); do echo "$$caso"; "$$caso"; done

$(OUT)/native:
	mkdir -p $@
$(OUT)/native/http: embedded/http.c
$(OUT)/native/journal: embedded/journal.c
$(OUT)/native/session: $(SESSION_SOURCES)
$(NATIVE_BINS): $(OUT)/native/%: tests/%_cases.c $(HEADERS) | $(OUT)/native
	$(CC) $(CPPFLAGS) $(NATIVE_CPPFLAGS) $(CFLAGS) -std=c11 -Wall -Wextra $(filter %.c,$^) $(LDFLAGS) $(LDLIBS) -o $@

.DEFAULT_GOAL := lab
lab: $(OUT)/lab.ihx
$(OUT):
	mkdir -p $@
$(OUT)/%.rel: embedded/%.c $(HEADERS) | $(OUT)
	$(CC51) -c -o $@ $<
$(OUT)/lab.rel: tests/lab.c $(HEADERS) | $(OUT)
	$(CC51) -c -o $@ $<
$(OUT)/lab.ihx: $(OUT)/lab.rel $(OBJECTS)
	$(CC51) --code-loc 0xa000 --code-size 0x5000 -o $@ $^
test: lab
	python3 firmware.py "$(IMAGE)"
	python3 bancada.py "$(IMAGE)"
	python3 -m tests.integracao "$(IMAGE)"

integracao: test
	cd tests/protocol && LAB_IMAGE="$(abspath $(IMAGE))" LAB_8051=1 ../../$(OUT)/test-protocol -test.v -test.run '^TestSimulada$$'

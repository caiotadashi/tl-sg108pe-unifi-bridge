/* Standalone program for uCsim only. The switch does not have this memory map.
 * The test runner supplies isolated functions in simulator memory at runtime. */
#include "ports.h"
#include "session.h"
#include "http.h"
#include "journal.h"
#include "telemetry.h"

#define X(a) (*((volatile __xdata uint8_t *)(a)))
__xdata __at(0xd000) volatile uint8_t report[16];
__xdata __at(0xe000) uint8_t input[4096];
__xdata __at(0xb000) uint8_t capture[3072];
__xdata __at(0xc000) uint8_t saved[JOURNAL_BYTES];
__xdata uint8_t journal_ram[JOURNAL_BYTES];
static __xdata uint16_t emitted;

/* Replace the two lowest PHY I/O calls in the simulator with a RAM model.
 * Only register zero is expected here. No SMI or flash implementation. */
void mock_read(void) __naked {
    __asm
        mov a,r7
        add a,#0x00
        mov dpl,a
        mov dph,#0x31
        movx a,@dptr
        mov r4,a
        mov dptr,#0x6801
        movx a,@dptr
        mov r2,a
        inc dptr
        movx a,@dptr
        mov dpl,a
        mov dph,r2
        clr a
        movx @dptr,a
        inc dptr
        movx @dptr,a
        inc dptr
        mov a,r4
        movx @dptr,a
        inc dptr
        clr a
        movx @dptr,a
        mov r6,a
        mov r7,a
        ret
    __endasm;
}

void mock_write(void) __naked {
    __asm
        mov dptr,#0x6801
        movx a,@dptr
        mov dpl,r7
        mov dph,#0x31
        movx @dptr,a
        mov dptr,#0xd003
        movx a,@dptr
        inc a
        movx @dptr,a
        clr a
        mov r6,a
        mov r7,a
        ret
    __endasm;
}

static uint8_t set_admin(uint8_t command) __naked {
    command; /* bit 7 carries the requested state, bits 0..2 the simulation index */
    __asm
        push 0
        push 1
        push 2
        push 3
        push 4
        push 5
        push 6
        push 7
        mov a,dpl
        anl a,#7
        mov r7,a
        mov a,dpl
        rl a
        anl a,#1
        mov r5,a
        lcall 0x8fc6
        mov a,r6
        orl a,r7
        mov dpl,a
        pop 7
        pop 6
        pop 5
        pop 4
        pop 3
        pop 2
        pop 1
        pop 0
        ret
    __endasm;
}

static uint8_t get_admin(uint8_t index) __naked {
    index;
    __asm
        push 0
        push 1
        push 2
        push 3
        push 4
        push 5
        push 6
        push 7
        mov r7,dpl
        mov r1,#0
        mov r2,#0x30
        mov r3,#1
        lcall 0x9068
        mov a,r6
        orl a,r7
        jnz 00001$
        mov dptr,#0x3000
        movx a,@dptr
        mov dpl,a
        sjmp 00002$
00001$:
        mov dpl,#0xff
00002$:
        pop 7
        pop 6
        pop 5
        pop 4
        pop 3
        pop 2
        pop 1
        pop 0
        ret
    __endasm;
}

void done(void) { for (;;) {} }

/* These adapters never contact a device. The stub can drop a simulated
 * write so the readback and rollback paths are tested on the same CPU. */
uint8_t admin_read(uint8_t index) { return get_admin(index); }
uint8_t admin_change(uint8_t command) {
    if ((command & 7) == 7) { report[11] = 1; return 1; }
    if (input[8] & (1u << (command & 7))) return 0;
    return set_admin(command);
}
uint8_t storage_budget(void) { return input[7]; }
uint8_t slot_matches(uint8_t slot, const __xdata char *candidate) {
    uint8_t i;
    if (slot != 1) return 0;
    for (i = 0; i < 32; ++i)
        if (input[16+i] != candidate[i]) return 0;
    return candidate[32] == 0;
}
void telemetry_out(uint8_t byte) {
    if (emitted < sizeof(capture)) capture[emitted++] = byte;
    else report[11] = 2;
}
void http_out(uint8_t byte) { telemetry_out(byte); }
void http_body(uint8_t byte) { telemetry_out(byte); }

static void run_session(void) {
    uint8_t i;
    uint16_t n = input[10] | ((uint16_t)input[11] << 8);
    uint16_t status = 0;
    emitted = 0;
    for (i = 0; i < 16; ++i) report[i] = 0;
    if (input[1] == 2) {
        http_request(n);
    } else if (input[1] == 3 && n <= sizeof(input)-48) {
        http_begin();
        for (uint16_t j = 0; j < n; ++j) http_feed(input[48+j]);
        status = http_finish();
        if (status != 200) emitted = 0;
    } else if (input[1] == 1 && n <= sizeof(input)-48-JOURNAL_BYTES) {
        for (i = 0; i < JOURNAL_BYTES; ++i) journal_ram[i] = input[48+i];
        telemetry.uplink = 8;
        telemetry.links = input[9];
        telemetry.full = input[9];
        for (i = 0; i < 8; ++i) telemetry.speed[i] = 1000;
        telemetry.now = 0;
        for (i = 0; i < 4; ++i)
            telemetry.now = (telemetry.now << 8) | input[12+i];
        telemetry.uptime = 1;
        report[0] = session_init(input[0]);
        if (report[0] == SESSION_OK && n)
            report[0] = session_reply(input + 48 + JOURNAL_BYTES, n, input[5], input[6]);
        report[1] = session_slot();
        report[2] = session_gcm();
        report[4] = telemetry.disabled;
        report[5] = (uint8_t)session_interval();
        report[6] = (uint8_t)(session_interval() >> 8);
        if (report[0] != SESSION_LOCKED && report[0] != SESSION_IO &&
            report[0] != SESSION_STORAGE && session_sample()) telemetry_emit();
        for (i = 0; i < JOURNAL_BYTES; ++i) saved[i] = journal_ram[i];
    } else report[11] = 3;
    report[7] = (uint8_t)emitted;
    report[8] = (uint8_t)(emitted >> 8);
    report[9] = (uint8_t)status;
    report[10] = (uint8_t)(status >> 8);
    report[13] = 0xa5;
}

void main(void) {
    uint8_t i;
    uint16_t count;
    /* The caller supplies an allowed mask, prior ownership, initial status
     * (1=disabled), then a little-endian length and an already decoded frame. */
    X(0x90c9) = 1;
    X(0x90cd) = 8;
    X(0x90d2) = 1;
    X(0x90d3) = 0x40;
    X(0x90d4) = 0;
    for (i = 0; i < 8; ++i) {
        X(0x4001 + 4*i) = X(0x4002 + 4*i) = X(0x4003 + 4*i) = 0;
        X(0x4004 + 4*i) = i;
        X(0x4101 + 2*i) = X(0x4102 + 2*i) = 0;
        X(0x3100 + i) = (input[2] & (1u << i)) ? 0x18 : 0x10;
    }
    report[3] = 0;
    report[4] = 0;
    count = input[3] | ((uint16_t)input[4] << 8);
    if (count == 0xffff) { run_session(); done(); }
    if (count > sizeof(input)-5) { report[4] = 1; done(); }
    cfg_begin();
    for (uint16_t k = 0; k < count; k++) cfg_feed(input[5+k]);
    /* Reading a plan before validation must never return pending changes. */
    if (cfg_disable() || cfg_enable()) { report[4] = 3; done(); }
    report[0] = cfg_finish(input[0], input[1]);
    report[1] = cfg_disable();
    report[2] = cfg_enable();
    for (i = 0; i < 8; i++) {
        uint8_t bit = (uint8_t)(1u << i);
        if (report[0] && ((report[1] | report[2]) & bit)) {
            uint8_t target = (report[2] & bit) ? 1 : 0;
            uint8_t before = get_admin(i);
            if (before > 1 || (before != target && set_admin(i | (target << 7)))) {
                report[4] = 2;
                break;
            }
        }
        report[5+i] = get_admin(i);
    }
    report[13] = 0xa5;
    done();
}

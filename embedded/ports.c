#include "ports.h"

/* Bounded streaming parser. A full controller config need not fit in XDATA.
 * No transport, storage, network operations or hardware access in this unit. */
static __code const char prefix[] = "switch.port.";
static __code const char status[] = ".status=";
static __code const char off[] = "disabled";
static __code const char on[] = "enabled";
static uint8_t pos, port, seen, requested_off, disabled, enable, invalid, saw_cr;
static uint8_t strict;
static __xdata uint8_t line[32];

void cfg_begin(void) {
    strict = pos = port = seen = requested_off = disabled = enable = invalid = saw_cr = 0;
}

void cfg_begin_status_only(void) {
    cfg_begin();
    strict = 1;
}

static uint8_t matches(uint8_t start, const __code char *pattern) {
    for (; *pattern; ++pattern, ++start)
        if (start >= pos || line[start] != *pattern) return 0;
    return 1;
}

static void parse_line(void) {
    if (!matches(0, prefix)) {
        if (strict && pos) invalid = 1;
        return;
    }
    if (pos < 14 || line[12] < '1' || line[12] > '8' || line[13] != '.') {
        invalid = 1;
        return;
    }
    if (!matches(13, status)) {
        /* Never turn malformed status into an implicit enable. */
        if (strict || matches(13, ".status") || pos < 15) invalid = 1;
        return;
    }
    port = (uint8_t)(1u << (line[12] - '1'));
    if (seen & port) invalid = 1;
    seen |= port;
    if (pos == 29 && matches(21, off)) requested_off |= port;
    else if (!(pos == 28 && matches(21, on))) invalid = 1;
}

void cfg_feed(uint8_t byte) {
    if (invalid) return;
    if (byte == '\n') {
        parse_line();
        pos = saw_cr = 0;
    } else if (saw_cr || byte == 0) {
        invalid = 1;
    } else if (byte == '\r') {
        saw_cr = 1;
    } else if (pos < sizeof(line)) {
        line[pos++] = byte;
    }
}

uint8_t cfg_finish(uint8_t allowed, uint8_t previously_disabled) {
    /* A missing key means default only for ports this adapter disabled.
     * Reject incomplete lines, unrestricted management and protected ports. */
    if (pos || saw_cr || invalid || (strict && !seen) || !allowed || (allowed & LAB_MANAGEMENT_MASK) ||
        ((seen | previously_disabled) & (uint8_t)~allowed)) {
        enable = disabled = 0;
        return 0;
    }
    disabled = requested_off;
    enable = (seen | previously_disabled) & (uint8_t)~disabled;
    return 1;
}

uint8_t cfg_disable(void) { return disabled; }
uint8_t cfg_enable(void) { return enable; }

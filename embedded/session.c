#include "session.h"
#include "journal.h"
#include "reply.h"
#include "ports.h"
#include "telemetry.h"

/* Persistent format uses byte indexes so it does not depend on packing.
 * No keys in this image. The key store must associate a slot with a peer. */
enum { FORMAT, SLOT, GCM, OFF, ON, ALLOW, VERSION };
static __xdata uint8_t active[RECORD_BYTES], candidate[RECORD_BYTES];
static __xdata uint8_t locked;
static __xdata uint16_t interval;

uint8_t session_slot(void) { return active[SLOT]; }
uint8_t session_gcm(void) { return active[GCM]; }
uint16_t session_interval(void) { return interval; }

static void publish(void) {
    uint8_t i;
    telemetry.adopted = active[SLOT] != 0;
    for (i = 0; i < sizeof(telemetry.version); ++i)
        telemetry.version[i] = active[VERSION+i];
}
static uint8_t lock_session(void) {
    locked = 1;
    return SESSION_LOCKED;
}
uint8_t session_sample(void) {
    uint8_t i, value, disabled = 0;
    for (i = 0; i < 8; ++i) {
        value = admin_read(i);
        if (value > 1) return 0;
        if (!value) disabled |= (uint8_t)(1u << i);
    }
    telemetry.disabled = disabled;
    return 1;
}
uint8_t session_init(uint8_t allowed) {
    uint8_t i, stored;
    interval = 5;
    locked = 1;
    for (i = 0; i < RECORD_BYTES; ++i) active[i] = 0;
    active[FORMAT] = 1;
    active[ALLOW] = allowed;
    active[VERSION] = '0';
    publish();
    if (!allowed || (allowed & LAB_MANAGEMENT_MASK)) return SESSION_LOCKED;
    stored = journal_load(active);
    if (stored > 1 || active[FORMAT] != 1 || active[ALLOW] != allowed ||
        active[GCM] > 1 || (active[ON] & active[OFF]) ||
        ((active[ON] | active[OFF]) & (uint8_t)~allowed) ||
        !active[VERSION] || active[VERSION+32] || (stored && !active[SLOT]))
        return SESSION_LOCKED;
    if (!session_sample()) return SESSION_IO;
    /* Never claim success after reset when the actual ports disagree. */
    if ((telemetry.disabled & (active[OFF] | active[ON])) != active[OFF])
        return SESSION_LOCKED;
    locked = 0;
    publish();
    return SESSION_OK;
}
static uint8_t save(void) {
    uint8_t i;
    if (!journal_commit(candidate, storage_budget())) return 0;
    for (i = 0; i < RECORD_BYTES; ++i) active[i] = candidate[i];
    publish();
    return 1;
}
static uint8_t apply_ports(void) {
    uint8_t i, bit, different = 0, before, target, attempted = 0;
    uint8_t error = SESSION_IO;
    if (!cfg_finish(active[ALLOW], 0)) return SESSION_REJECT;
    for (i = 0; i < sizeof(reply.version); ++i) {
        candidate[VERSION+i] = reply.version[i];
        if (candidate[VERSION+i] != active[VERSION+i]) different = 1;
    }
    candidate[OFF] = cfg_disable();
    candidate[ON] = cfg_enable();
    if (!different && (active[OFF] != candidate[OFF] || active[ON] != candidate[ON]))
        return SESSION_REJECT;
    if (!session_sample()) return SESSION_IO;
    before = telemetry.disabled;
    /* Do not take ownership of a port disabled outside this session. */
    if ((before & (candidate[OFF] | candidate[ON])) & (uint8_t)~active[OFF])
        return SESSION_REJECT;
    target = (before | candidate[OFF]) &
             (uint8_t)~(candidate[ON] | (active[OFF] & (uint8_t)~candidate[OFF]));
    for (i = 0, bit = 1; i < 8; ++i, bit <<= 1) {
        if (!((before ^ target) & bit)) continue;
        attempted |= bit;
        if (admin_change(i | ((target & bit) ? 0 : 0x80))) goto undo;
    }
    if (!session_sample() || telemetry.disabled != target) goto undo;
    if (!save()) { error = SESSION_STORAGE; goto undo; }
    return different || attempted ? SESSION_APPLIED : SESSION_ALREADY;
undo:
    for (i = 0, bit = 1; i < 8; ++i, bit <<= 1)
        if (attempted & bit)
            admin_change(i | ((before & bit) ? 0 : 0x80));
    if (!session_sample() || telemetry.disabled != before) return lock_session();
    return error;
}
static uint8_t handle(uint8_t type, uint8_t pairing_slot) {
    uint8_t i;
    if (type == BAD_REPLY) return SESSION_REJECT;
    if (type == HEARTBEAT) return SESSION_OK;
    for (i = 0; i < RECORD_BYTES; ++i) candidate[i] = active[i];
    if (reply.gcm) candidate[GCM] = 1;
    if (type == SETTINGS) {
        if (!active[SLOT]) return SESSION_REJECT;
        return apply_ports();
    }
    if (reply.key[0]) {
        if (active[SLOT]) {
            if (!slot_matches(active[SLOT], reply.key)) return SESSION_REJECT;
        } else {
            if (!pairing_slot || !slot_matches(pairing_slot, reply.key))
                return SESSION_REJECT;
            candidate[SLOT] = pairing_slot;
        }
    }
    if (!candidate[SLOT]) return SESSION_REJECT;
    i = active[SLOT] ? SESSION_ALREADY : SESSION_ADOPTED;
    if (!save()) return SESSION_STORAGE;
    return i;
}
uint8_t session_reply(const __xdata uint8_t *json, uint16_t size,
                      uint8_t verified, uint8_t pairing_slot) {
    uint8_t result;
    if (locked) return SESSION_LOCKED;
    if (!verified) return SESSION_REJECT;
    result = handle(parse_reply(json, size), pairing_slot);
    if (result >= SESSION_OK && result <= SESSION_ALREADY && reply.interval)
        interval = reply.interval;
    discard_reply();
    return result;
}

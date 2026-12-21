#include <assert.h>
#include <stdint.h>
#include <string.h>

#include "journal.h"
#include "session.h"
#include "telemetry.h"

#define ALLOWED 0x03u
#define LAB_SLOT 3u
#define LAB_KEY "0123456789abcdef0123456789abcdef"

__xdata uint8_t journal_ram[JOURNAL_BYTES];
__xdata telemetry_t telemetry;

static uint8_t disabled, budget, calls, fail_call, silent;

uint8_t admin_read(uint8_t index)
{
    assert(index < 8);
    return (disabled & (1u << index)) ? 0 : 1;
}

uint8_t admin_change(uint8_t command)
{
    uint8_t index = command & 0x7f;
    uint8_t bit;

    assert(index < 7);
    bit = (uint8_t)(1u << index);
    assert(ALLOWED & bit);
    if (++calls == fail_call && silent)
        return 0;
    if (command & 0x80)
        disabled &= (uint8_t)~bit;
    else
        disabled |= bit;
    return calls == fail_call;
}

uint8_t storage_budget(void)
{
    return budget;
}

uint8_t slot_matches(uint8_t slot, const __xdata char *candidate)
{
    return slot == LAB_SLOT && strcmp(candidate, LAB_KEY) == 0;
}

static const char adoption[] =
    "{\"_type\":\"cmd\",\"cmd\":\"adopt\",\"key\":\"" LAB_KEY "\"}";
static const char settings_one[] =
    "{\"_type\":\"setparam\",\"cfgversion\":\"one\","
    "\"system_cfg\":\"switch.port.1.status=disabled\\n\"}";
static const char settings_two[] =
    "{\"_type\":\"setparam\",\"cfgversion\":\"two\","
    "\"system_cfg\":\"switch.port.1.status=disabled\\nswitch.port.2.status=disabled\\n\"}";

static uint8_t receive(const char *packet, uint8_t trusted, uint8_t slot)
{
    return session_reply((const uint8_t *)packet, (uint16_t)strlen(packet),
                         trusted, slot);
}

static void reset_fixture(void)
{
    memset(journal_ram, 0xff, sizeof(journal_ram));
    memset(&telemetry, 0, sizeof(telemetry));
    disabled = calls = fail_call = silent = 0;
    budget = 255;
    assert(session_init(ALLOWED) == SESSION_OK);
}

static void adopt(void)
{
    assert(receive(adoption, 1, LAB_SLOT) == SESSION_ADOPTED);
    assert(telemetry.adopted && session_slot() == LAB_SLOT);
}

static void pairing_and_packet_validation(void)
{
    reset_fixture();
    assert(receive(settings_one, 1, LAB_SLOT) == SESSION_REJECT);
    assert(receive(adoption, 0, LAB_SLOT) == SESSION_REJECT);
    assert(receive(adoption, 1, 0) == SESSION_REJECT);
    assert(receive(adoption, 1, LAB_SLOT + 1) == SESSION_REJECT);
    assert(!calls && !telemetry.adopted && !session_slot());
    adopt();
    assert(receive(adoption, 1, 0) == SESSION_ALREADY);
    assert(receive("{\"_type\":\"noop\",\"interval\":9}", 1, 0) == SESSION_OK);
    assert(session_interval() == 9);
    assert(receive("{\"_type\":\"noop\",\"interval\":10,}", 1, 0) == SESSION_REJECT);
    assert(receive("{\"_type\":\"noop\",\"interval\":10,\"interval\":11}", 1, 0) == SESSION_REJECT);
    assert(receive("{\"_type\":\"noop\",\"interval\":10}{}", 1, 0) == SESSION_REJECT);
    assert(session_interval() == 9);
}

static void configuration_and_reinit(void)
{
    reset_fixture();
    adopt();
    assert(receive(settings_one, 1, 0) == SESSION_APPLIED);
    assert(disabled == 1 && telemetry.disabled == 1 && calls == 1);
    assert(receive(settings_one, 1, 0) == SESSION_ALREADY);
    assert(receive("{\"_type\":\"setparam\",\"cfgversion\":\"one\","
                   "\"system_cfg\":\"switch.port.2.status=disabled\\n\"}",
                   1, 0) == SESSION_REJECT);
    assert(receive("{\"_type\":\"setparam\",\"cfgversion\":\"two\","
                   "\"system_cfg\":\"switch.port.8.status=disabled\\n\"}",
                   1, 0) == SESSION_REJECT);
    assert(disabled == 1 && calls == 1);
    assert(session_init(ALLOWED | 0x80u) == SESSION_LOCKED);
    assert(session_init(ALLOWED) == SESSION_OK);
    assert(!strcmp(telemetry.version, "one"));
    assert(session_slot() == LAB_SLOT && telemetry.adopted);
    disabled = 0;
    assert(session_init(ALLOWED) == SESSION_LOCKED);
    assert(receive(settings_two, 1, 0) == SESSION_LOCKED);
}

static void rollback(uint8_t silent_failure, uint8_t commit_budget,
                     uint8_t result)
{
    reset_fixture();
    adopt();
    budget = commit_budget;
    silent = silent_failure;
    if (result == SESSION_IO)
        fail_call = 2;

    assert(receive(settings_two, 1, 0) == result);
    assert(calls == 4 && !disabled && !telemetry.disabled);
    assert(!strcmp(telemetry.version, "0"));
    assert(session_init(ALLOWED) == SESSION_OK);
    assert(session_slot() == LAB_SLOT && !strcmp(telemetry.version, "0"));
    budget = 255;
    assert(receive(settings_two, 1, 0) == SESSION_APPLIED);
    assert(disabled == 3 && !strcmp(telemetry.version, "two"));
}

static void sticky_gcm(void)
{
    static const char enable[] =
        "{\"_type\":\"setparam\",\"mgmt_cfg\":\"use_aes_gcm=true\"}";
    static const char disable[] =
        "{\"_type\":\"setparam\",\"mgmt_cfg\":\"use_aes_gcm=false\"}";

    reset_fixture();
    assert(receive(enable, 1, LAB_SLOT) == SESSION_REJECT);
    adopt();
    assert(!session_gcm());
    assert(receive(enable, 1, 0) == SESSION_ALREADY);
    assert(session_gcm());
    assert(receive(disable, 1, 0) == SESSION_REJECT);
    assert(receive(settings_one, 1, 0) == SESSION_APPLIED);
    assert(session_gcm());
    assert(session_init(ALLOWED) == SESSION_OK);
    assert(session_gcm());
}

int main(void)
{
    pairing_and_packet_validation();
    configuration_and_reinit();
    rollback(0, 255, SESSION_IO);
    rollback(1, 255, SESSION_IO);
    rollback(0, 12, SESSION_STORAGE);
    sticky_gcm();
    return 0;
}

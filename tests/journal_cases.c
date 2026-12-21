#include <assert.h>
#include <stdint.h>
#include <string.h>

#include "../embedded/journal.h"

#define SLOT_BYTES (JOURNAL_BYTES / 2)
#define COMMIT_WRITES (RECORD_BYTES + 5)

__xdata uint8_t journal_ram[JOURNAL_BYTES];

static void expect_record(const uint8_t *expected)
{
    uint8_t actual[RECORD_BYTES];

    assert(journal_load(actual) == 1);
    assert(memcmp(actual, expected, sizeof(actual)) == 0);
}

int main(void)
{
    uint8_t original[RECORD_BYTES];
    uint8_t previous[RECORD_BYTES];
    uint8_t next[RECORD_BYTES];
    uint8_t readback[RECORD_BYTES];
    uint8_t snapshot[JOURNAL_BYTES];
    uint8_t cut;
    unsigned int i;

    memset(original, 0x34, sizeof(original));
    memset(previous, 0x7a, sizeof(previous));
    memset(next, 0xac, sizeof(next));
    for (cut = 0; cut < COMMIT_WRITES; ++cut) {
        memset(journal_ram, 0xff, sizeof(journal_ram));
        assert(journal_load(readback) == 0);
        assert(journal_commit(original, cut) == 0);
        assert(journal_load(readback) == (cut == 0 ? 0 : 2));
    }

    memset(journal_ram, 0xff, sizeof(journal_ram));
    assert(journal_commit(previous, COMMIT_WRITES) == 1);
    assert(journal_commit(original, COMMIT_WRITES) == 1);
    expect_record(original);
    memcpy(snapshot, journal_ram, sizeof(snapshot));
    assert(journal_commit(original, 0) == 1);
    assert(memcmp(snapshot, journal_ram, sizeof(snapshot)) == 0);

    for (cut = 0; cut < COMMIT_WRITES; ++cut) {
        memcpy(journal_ram, snapshot, sizeof(snapshot));
        assert(journal_commit(next, cut) == 0);
        if (cut == 0)
            assert(memcmp(snapshot, journal_ram, sizeof(snapshot)) == 0);
        expect_record(original);
        assert(journal_commit(next, 255) == 1);
        expect_record(next);
    }

    /* Detecta corrupção de cada byte protegido no registro mais novo. */
    for (i = 0; i < COMMIT_WRITES - 1; ++i) {
        memcpy(journal_ram, snapshot, sizeof(snapshot));
        journal_ram[SLOT_BYTES + i] ^= 1;
        expect_record(previous);
    }
    assert(journal_commit(next, 255) == 1);
    expect_record(next);
    journal_ram[2] ^= 1;
    journal_ram[SLOT_BYTES + 2] ^= 1;
    assert(journal_load(readback) == 2);
    memcpy(snapshot, journal_ram, sizeof(snapshot));
    assert(journal_commit(original, 255) == 0);
    assert(memcmp(snapshot, journal_ram, sizeof(snapshot)) == 0);

    memset(journal_ram, 0xff, sizeof(journal_ram));
    for (i = 0; i < 258; ++i) {
        next[0] = (uint8_t)i;
        assert(journal_commit(next, COMMIT_WRITES) == 1);
        expect_record(next);
    }
    return 0;
}

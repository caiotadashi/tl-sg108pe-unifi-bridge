#include "journal.h"

#define SLOT_BYTES (JOURNAL_BYTES / 2)
#define MARKER 0
#define SEQUENCE 1
#define PAYLOAD 2
#define CRC (PAYLOAD + RECORD_BYTES)
#define COMMITTED 0xa5
#define NO_SLOT 0xff

static uint16_t crc_byte(uint16_t crc, uint8_t value)
{
    uint8_t bit;

    crc ^= (uint16_t)((uint16_t)value << 8);
    for (bit = 0; bit < 8; ++bit) {
        if (crc & 0x8000u)
            crc = (uint16_t)((crc << 1) ^ 0x1021u);
        else
            crc = (uint16_t)(crc << 1);
    }
    return crc;
}

static uint8_t valid(uint8_t offset)
{
    uint8_t i;
    uint16_t crc = 0xffffu;

    if (journal_ram[offset + MARKER] != COMMITTED)
        return 0;
    for (i = SEQUENCE; i < CRC; ++i)
        crc = crc_byte(crc, journal_ram[offset + i]);
    return journal_ram[offset + CRC] == (uint8_t)crc &&
           journal_ram[offset + CRC + 1] == (uint8_t)(crc >> 8);
}

static uint8_t latest(void)
{
    if (!valid(0))
        return valid(SLOT_BYTES) ? SLOT_BYTES : NO_SLOT;
    if (valid(SLOT_BYTES) &&
        (uint8_t)(journal_ram[SLOT_BYTES + SEQUENCE] -
                  journal_ram[SEQUENCE]) == 1)
        return SLOT_BYTES;
    return 0;
}

static uint8_t virgin(void)
{
    uint8_t i;

    for (i = 0; i < JOURNAL_BYTES; ++i)
        if (journal_ram[i] != 0xff)
            return 0;
    return 1;
}

uint8_t journal_load(__xdata uint8_t *out)
{
    uint8_t offset = latest();
    uint8_t i;

    if (offset == NO_SLOT)
        return virgin() ? 0 : 2;
    for (i = 0; i < RECORD_BYTES; ++i)
        out[i] = journal_ram[offset + PAYLOAD + i];
    return 1;
}

uint8_t journal_commit(const __xdata uint8_t *in, uint8_t budget)
{
    uint8_t active = latest();
    uint8_t offset = 0;
    uint8_t sequence = 0;
    uint8_t i;
    uint16_t crc;

    if (active == NO_SLOT) {
        if (!virgin())
            return 0;
    } else {
        for (i = 0; i < RECORD_BYTES; ++i)
            if (in[i] != journal_ram[active + PAYLOAD + i])
                break;
        if (i == RECORD_BYTES)
            return 1;
        offset = active == 0 ? SLOT_BYTES : 0;
        sequence = (uint8_t)(journal_ram[active + SEQUENCE] + 1u);
    }

    /* Invalida primeiro o slot inativo. Cada atribuição consome um byte. */
    if (!budget)
        return 0;
    journal_ram[offset + MARKER] = 0;
    if (budget <= SEQUENCE)
        return 0;
    journal_ram[offset + SEQUENCE] = sequence;
    crc = crc_byte(0xffffu, sequence);
    for (i = PAYLOAD; i < CRC; ++i) {
        if (budget <= i)
            return 0;
        journal_ram[offset + i] = in[i - PAYLOAD];
        crc = crc_byte(crc, journal_ram[offset + i]);
    }
    if (budget <= CRC)
        return 0;
    journal_ram[offset + CRC] = (uint8_t)crc;
    if (budget <= CRC + 1)
        return 0;
    journal_ram[offset + CRC + 1] = (uint8_t)(crc >> 8);
    if (budget <= CRC + 2)
        return 0;
    journal_ram[offset + MARKER] = COMMITTED;
    return 1;
}

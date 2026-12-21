#ifndef JOURNAL_H
#define JOURNAL_H

#include <stdint.h>

#define JOURNAL_BYTES 128
#define RECORD_BYTES 40

extern __xdata uint8_t journal_ram[JOURNAL_BYTES];

/* 0 = virgem, 1 = recuperado, 2 = sem registro válido. */
uint8_t journal_load(__xdata uint8_t *out);

/* 255 permite concluir a operação. 1 indica sucesso ou registro idêntico. */
uint8_t journal_commit(const __xdata uint8_t *in, uint8_t budget);

#endif

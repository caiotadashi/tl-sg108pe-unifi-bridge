#ifndef LAB_REPLY_H
#define LAB_REPLY_H
#include <stdint.h>
enum { BAD_REPLY, PAIRED, SETTINGS, HEARTBEAT, PARAMETERS };
/* Temporary values, valid only on successful parsing of a lab reply. */
typedef struct {
    char key[33], version[33];
    uint16_t interval;
    uint8_t gcm;
} reply_t;
extern __xdata reply_t reply;
uint8_t parse_reply(const __xdata uint8_t *json, uint16_t size);
void discard_reply(void);
#endif

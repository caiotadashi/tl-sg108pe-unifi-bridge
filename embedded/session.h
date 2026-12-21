#ifndef LAB_SESSION_H
#define LAB_SESSION_H
#include <stdint.h>

/* Simulator contract. No access to a real port, credential store or flash. */
enum {
    SESSION_REJECT = 0, SESSION_OK = 1, SESSION_ADOPTED = 2,
    SESSION_APPLIED = 3, SESSION_ALREADY = 4, SESSION_RETRY = 5,
    SESSION_IO = 6, SESSION_STORAGE = 7, SESSION_LOCKED = 8
};

/* The transport supplies a complete, verified message and a trusted local
 * pairing decision. A key slot refers to sealed material outside the journal.
 * 0 = not paired. A 404 does not carry a payload or imply adoption. */
uint8_t session_init(uint8_t allowed);
uint8_t session_reply(const __xdata uint8_t *json, uint16_t size,
                      uint8_t verified, uint8_t pairing_slot);
uint8_t session_slot(void);
uint8_t session_gcm(void);
uint16_t session_interval(void);
uint8_t session_sample(void);

/* Platform interface provided only by the lab. Indexes here start at zero. */
uint8_t admin_read(uint8_t index); /* 0 down, 1 enabled, 255 error */
uint8_t admin_change(uint8_t command); /* high bit enable, low bits index */
uint8_t storage_budget(void);
uint8_t slot_matches(uint8_t slot, const __xdata char *candidate);

#endif

#ifndef TL_PORTS_H
#define TL_PORTS_H
#include <stdint.h>

/* Fixed for this bench only. The sole live link was port 8. Recheck cabling
 * and logical-to-physical mapping before using a different board or profile. */
#define LAB_MANAGEMENT_MASK 0x80u

/* Only feed a complete, authenticated, decoded system_cfg from a known session.
 * Each bit corresponds to one lab port (1 -> bit 0). The caller owns mapping. */
void cfg_begin(void);
/* For live session tests only port status is supported. Refuse an entire
 * push if any non-empty line would have to be ignored. */
void cfg_begin_status_only(void);
void cfg_feed(uint8_t byte);
uint8_t cfg_finish(uint8_t allowed, uint8_t previously_disabled);
uint8_t cfg_disable(void);
uint8_t cfg_enable(void);

#endif

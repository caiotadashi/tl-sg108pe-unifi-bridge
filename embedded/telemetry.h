#ifndef TELEMETRY_H
#define TELEMETRY_H

#include <stdint.h>

typedef struct {
    uint8_t adopted, disabled, links, full, uplink;
    uint16_t speed[8];
    uint32_t uptime, now;
    /* NUL-terminated cfgversion, prevalidated as [A-Za-z0-9._-]. */
    char version[33];
} telemetry_t;

extern __xdata telemetry_t telemetry;

void telemetry_emit(void);
void telemetry_out(uint8_t byte);

#endif

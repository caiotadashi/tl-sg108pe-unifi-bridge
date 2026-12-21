#ifndef EMBEDDED_HTTP_H
#define EMBEDDED_HTTP_H

#include <stdint.h>

void http_out(uint8_t byte);
void http_body(uint8_t byte);

/* Emit only the request headers. The caller sends the body afterward. */
void http_request(uint16_t size);

/* Feed one complete response. Body bytes are provisional until finish succeeds. */
void http_begin(void);
void http_feed(uint8_t byte);
uint16_t http_finish(void);

#endif

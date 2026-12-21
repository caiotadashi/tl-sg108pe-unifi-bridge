#include "http.h"

enum { STATUS, HEADERS, BODY, INVALID };
enum { BODY_LIMIT = 8192, LINE_LIMIT = 160 };

static __xdata uint8_t line[LINE_LIMIT];
static __xdata uint8_t digits[5];
static __xdata uint8_t phase, used, saw_cr, has_length;
static __xdata uint16_t status, remaining;

static const __code char request_prefix[] =
    "POST /inform HTTP/1.1\r\n"
    "Host: 127.0.0.1:8080\r\n"
    "Content-Type: application/x-binary\r\n"
    "Content-Length: ";
static const __code char request_suffix[] = "\r\nConnection: close\r\n\r\n";
static const __code char response_prefix[] = "HTTP/1.";
static const __code char length_name[] = "content-length";
static const __code char transfer_name[] = "transfer-encoding";

static void emit(const __code char *p)
{
    while (*p)
        http_out(*p++);
}

void http_request(uint16_t size)
{
    uint8_t i = 0;

    emit(request_prefix);
    do {
        digits[i++] = '0' + size % 10;
        size /= 10;
    } while (size);
    while (i)
        http_out(digits[--i]);
    emit(request_suffix);
}

void http_begin(void)
{
    phase = STATUS;
    used = 0;
    saw_cr = 0;
    has_length = 0;
    status = 0;
    remaining = 0;
}

static uint8_t digit(uint8_t c)
{
    return c >= '0' && c <= '9';
}

static uint8_t token(uint8_t c)
{
    if ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || digit(c))
        return 1;
    switch (c) {
    case '!': case '#': case '$': case '%': case '&': case '\'': case '*':
    case '+': case '-': case '.': case '^': case '_': case '`': case '|':
    case '~':
        return 1;
    }
    return 0;
}

static uint8_t name_is(uint8_t end, const __code char *name)
{
    uint8_t i = 0, c;

    while (i < end && *name) {
        c = line[i++];
        if (c >= 'A' && c <= 'Z')
            c += 'a' - 'A';
        if (c != *name++)
            return 0;
    }
    return i == end && !*name;
}

static uint8_t status_line(void)
{
    uint8_t i;

    if (used < 13 || line[8] != ' ' || line[12] != ' ' ||
        (line[7] != '0' && line[7] != '1'))
        return 0;
    for (i = 0; i < 7; ++i)
        if (line[i] != response_prefix[i])
            return 0;
    if (line[9] == '2' && line[10] == '0' && line[11] == '0')
        status = 200;
    else if (line[9] == '4' && line[10] == '0' && line[11] == '4')
        status = 404;
    else
        return 0;
    phase = HEADERS;
    return 1;
}

static uint8_t space(uint8_t c)
{
    return c == ' ' || c == '\t';
}

static uint8_t header_line(void)
{
    uint8_t i = 0;

    if (!used) {
        if (!has_length || (status == 200 ? !remaining : remaining != 0))
            return 0;
        phase = BODY;
        return 1;
    }
    while (i < used && token(line[i]))
        ++i;
    if (!i || i == used || line[i] != ':' || name_is(i, transfer_name))
        return 0;
    if (!name_is(i, length_name))
        return 1;
    if (has_length)
        return 0;
    ++i;
    while (i < used && space(line[i]))
        ++i;
    if (i == used || !digit(line[i]))
        return 0;
    while (i < used && digit(line[i])) {
        if (remaining > BODY_LIMIT / 10)
            return 0;
        remaining = remaining * 10 + (line[i++] - '0');
        if (remaining > BODY_LIMIT)
            return 0;
    }
    while (i < used && space(line[i]))
        ++i;
    has_length = 1;
    return i == used;
}

void http_feed(uint8_t byte)
{
    if (phase == INVALID)
        return;
    if (phase == BODY) {
        if (!remaining) {
            phase = INVALID;
            return;
        }
        --remaining;
        http_body(byte);
        return;
    }
    if (saw_cr) {
        if (byte != '\n' || !(phase == STATUS ? status_line() : header_line()))
            phase = INVALID;
        used = 0;
        saw_cr = 0;
        return;
    }
    if (byte == '\r') {
        saw_cr = 1;
        return;
    }
    if ((byte < ' ' && byte != '\t') || byte == 127 || used == LINE_LIMIT) {
        phase = INVALID;
        return;
    }
    line[used++] = byte;
}

uint16_t http_finish(void)
{
    return phase == BODY && !remaining ? status : 0;
}

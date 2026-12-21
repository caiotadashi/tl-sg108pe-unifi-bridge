#include "http.h"

#include <assert.h>
#include <string.h>

static char request[128];
static unsigned request_size, body_size;
static uint8_t body_start[3];

void http_out(uint8_t byte)
{
    assert(request_size < sizeof request);
    request[request_size++] = byte;
}

void http_body(uint8_t byte)
{
    if (body_size < sizeof body_start)
        body_start[body_size] = byte;
    ++body_size;
}

static void feed(const char *message)
{
    while (*message)
        http_feed((uint8_t)*message++);
}

static void check(const char *message, unsigned expected)
{
    http_begin();
    feed(message);
    assert(http_finish() == expected);
}

int main(void)
{
    static const char expected[] =
        "POST /inform HTTP/1.1\r\nHost: 127.0.0.1:8080\r\n"
        "Content-Type: application/x-binary\r\nContent-Length: 65535\r\n"
        "Connection: close\r\n\r\n";
    unsigned i;

    http_request(65535);
    assert(request_size == sizeof expected - 1);
    assert(memcmp(request, expected, request_size) == 0);

    check("HTTP/1.1 200 OK\r\ncOnTeNt-LeNgTh:\t3 \r\nX-Other: test\r\n\r\n", 0);
    http_feed(0);
    http_feed(255);
    assert(http_finish() == 0);
    http_feed('\r');
    assert(http_finish() == 200);
    assert(body_size == 3 && body_start[0] == 0 &&
           body_start[1] == 255 && body_start[2] == '\r');
    http_feed(0);
    assert(http_finish() == 0 && body_size == 3);

    check("HTTP/1.1 200 OK\r\nContent-Length: 8192\r\n\r\n", 0);
    for (i = 0; i < 8192; ++i)
        http_feed(0);
    assert(http_finish() == 200 && body_size == 8195);

    check("HTTP/1.0 404 Not Found\r\nContent-Length: 0\r\n\r\n", 404);
    http_feed('x');
    assert(http_finish() == 0);
    check("HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r", 0);
    check("HTTP/1.1 404 Not Found\nContent-Length: 0\n\n", 0);
    check("HTTP/1.1 404 Not Found\r\n\r\n", 0);
    check("HTTP/1.1 404 Not Found\r\nContent-Length: 1\r\n\r\nx", 0);
    check("HTTP/1.1 301 Moved\r\nContent-Length: 0\r\n\r\n", 0);
    check("HTTP/1.1 200 OK\r\n\r\nx", 0);
    check("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n", 0);
    check("HTTP/1.1 200 OK\r\nContent-Length: 8193\r\n\r\nx", 0);
    check("HTTP/1.1 200 OK\r\nContent-Length: 65537\r\n\r\nx", 0);
    check("HTTP/1.1 200 OK\r\nContent-Length: +1\r\n\r\nx", 0);
    check("HTTP/1.1 200 OK\r\nContent-Length: 1, 1\r\n\r\nx", 0);
    check("HTTP/1.1 200 OK\r\nContent-Length: 1\r\nContent-Length: 1\r\n\r\nx", 0);
    check("HTTP/1.1 200 OK\r\nContent-Length : 1\r\n\r\nx", 0);
    check("HTTP/1.1 200 OK\r\n Content-Length: 1\r\n\r\nx", 0);
    check("HTTP/1.1 200 OK\r\nContent-Length: 1\r\nTRANSFER-Encoding: identity\r\n\r\nx", 0);
    assert(body_size == 8195);
    return 0;
}

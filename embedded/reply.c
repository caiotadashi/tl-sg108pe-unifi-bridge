#include "reply.h"
#include "ports.h"

/* A deliberately small subset of decoded inform replies. One flat object.
 * No recursive descent, dynamic allocation or copy of system_cfg. Refuse
 * unsupported fields so we never acknowledge a config we only partly apply. */
enum { TYPE=1, CMD=2, KEY=4, CFG=8, SYS=16, MGMT=32, INTERVAL=64, URI=128 };
static const __xdata uint8_t *cursor;
static __xdata uint16_t left;
static __xdata char small[64], kind[16], command[16];
__xdata reply_t reply;

static uint8_t eq(const __xdata char *s, const __code char *t) {
    while (*t && *s == *t) { ++s; ++t; }
    return *s == 0 && *t == 0;
}
static uint8_t token_char(uint8_t b) {
    return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') ||
           (b >= 'a' && b <= 'z') || b == '-' || b == '_' || b == '.';
}
static uint8_t hexchar(uint8_t b) {
    return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'F') || (b >= 'a' && b <= 'f');
}
static uint8_t take(uint8_t c) {
    if (!left || *cursor != c) return 0;
    ++cursor; --left;
    return 1;
}
static void ws(void) {
    while (take(' ') || take('\n') || take('\r') || take('\t')) {}
}
static uint8_t field_id(void) {
    if (eq(small, "_type")) return TYPE;
    if (eq(small, "cmd")) return CMD;
    if (eq(small, "key")) return KEY;
    if (eq(small, "cfgversion")) return CFG;
    if (eq(small, "system_cfg")) return SYS;
    if (eq(small, "mgmt_cfg")) return MGMT;
    if (eq(small, "interval")) return INTERVAL;
    if (eq(small, "uri")) return URI;
    return 0;
}
static uint8_t mgmt_line(uint8_t n) {
    uint8_t i;
    if (!n) return 1;
    small[n] = 0;
    if (eq(small, "use_aes_gcm=true") && !reply.gcm) {
        reply.gcm = 1;
        return 1;
    }
    if (n != 40 || reply.key[0] || small[7] != '=') return 0;
    small[7] = 0;
    if (!eq(small, "authkey")) return 0;
    for (i = 0; i < 32; ++i) {
        if (!hexchar(small[8+i])) return 0;
        reply.key[i] = small[8+i];
    }
    return 1;
}
static uint8_t string_value(uint8_t id) {
    uint8_t n = 0, c;
    if (!take('"')) return 0;
    while (left) {
        c = *cursor++;
        --left;
        if (c == '"') {
            if (id == SYS) return 1;
            if (id == MGMT) return mgmt_line(n);
            if (id == KEY) return n == 32;
            if (id == CFG || id == TYPE || id == CMD) return n != 0;
            small[n] = 0;
            return id == URI ? eq(small, "http://127.0.0.1:8080/inform") : n != 0;
        }
        if (c < 32 || c > 126) return 0;
        if (c == '\\') {
            if (take('n')) c = '\n';
            else if (take('r')) c = '\r';
            else if (take('/')) c = '/';
            else return 0;
        }
        if (id == SYS) { cfg_feed(c); continue; }
        if (id == MGMT && c == '\n') {
            if (!mgmt_line(n)) return 0;
            n = 0;
            continue;
        }
        if (id != URI && id != MGMT && !token_char(c)) return 0;
        if (id == KEY || id == CFG) {
            if (n >= 32) return 0;
            if (id == KEY) {
                if (!hexchar(c)) return 0;
                reply.key[n++] = c;
            } else reply.version[n++] = c;
        } else if (id == TYPE || id == CMD) {
            if (n >= 15) return 0;
            if (id == TYPE) { kind[n++] = c; kind[n] = 0; }
            else { command[n++] = c; command[n] = 0; }
        } else {
            if (n >= sizeof(small)-1) return 0;
            small[n++] = c;
        }
    }
    return 0;
}
static uint8_t seconds(void) {
    uint16_t value = 0;
    if (!left || *cursor < '1' || *cursor > '9') return 0;
    while (left && *cursor >= '0' && *cursor <= '9') {
        value = value * 10 + *cursor++ - '0';
        --left;
        if (value > 3600) return 0;
    }
    reply.interval = value;
    return 1;
}
void discard_reply(void) {
    uint8_t i;
    for (i = 0; i < sizeof(reply); ++i) ((volatile __xdata uint8_t *)&reply)[i] = 0;
    for (i = 0; i < sizeof(small); ++i) small[i] = 0;
}
uint8_t parse_reply(const __xdata uint8_t *json, uint16_t size) {
    uint8_t fields = 0, id;
    discard_reply();
    cfg_begin_status_only();
    if (!size || size > 4096) return BAD_REPLY;
    cursor = json;
    left = size;
    ws();
    if (!take('{')) return BAD_REPLY;
    do {
        ws();
        if (!string_value(0)) return BAD_REPLY;
        id = field_id();
        if (!id || (fields & id)) return BAD_REPLY;
        fields |= id;
        ws();
        if (!take(':')) return BAD_REPLY;
        ws();
        if (id == INTERVAL ? !seconds() : !string_value(id)) return BAD_REPLY;
        ws();
    } while (take(','));
    if (!take('}')) return BAD_REPLY;
    ws();
    if (left || !(fields & TYPE)) return BAD_REPLY;
    fields &= (uint8_t)~(TYPE | INTERVAL);
    if (eq(kind, "noop") && !fields) return HEARTBEAT;
    if (eq(kind, "cmd") && (fields & (uint8_t)~URI) == (CMD | KEY)
        && (eq(command, "set-adopt") || eq(command, "adopt"))) return PAIRED;
    if (eq(kind, "setparam")) {
        if (fields == MGMT && (reply.key[0] || reply.gcm)) return PARAMETERS;
        if ((fields == (SYS | CFG) || fields == (SYS | CFG | MGMT)) &&
            !reply.key[0] && !eq(reply.version, "0")) return SETTINGS;
    }
    return BAD_REPLY;
}

#include "telemetry.h"

#define LAB_MAC "02:54:50:10:80:05"
#define LAB_IP "192.0.2.8"

__xdata telemetry_t telemetry;

static void emit_text(const __code char *text)
{
    while (*text)
        telemetry_out(*text++);
}

static void emit_bool(uint8_t value)
{
    emit_text(value ? "true" : "false");
}

static void emit_number(uint32_t value)
{
    uint8_t digits[10];
    uint8_t count = 0;

    do {
        uint32_t quotient = value / 10;
        digits[count++] = '0' + (uint8_t)(value - quotient * 10);
        value = quotient;
    } while (value);

    do {
        telemetry_out(digits[--count]);
    } while (count);
}

static void emit_link(uint8_t index, uint8_t mask)
{
    uint8_t up = telemetry.links & ~telemetry.disabled & mask;

    emit_text(",\"up\":");
    emit_bool(up);
    emit_text(",\"speed\":");
    emit_number(up ? telemetry.speed[index] : 0);
    emit_text(",\"full_duplex\":");
    emit_bool(up && (telemetry.full & mask));
}

static void emit_ports(void)
{
    uint8_t index;
    uint8_t mask = 1;

    emit_text(",\"port_table\":[");
    for (index = 0; index < 8; ++index, mask <<= 1) {
        if (index)
            telemetry_out(',');
        emit_text("{\"ifname\":\"eth");
        telemetry_out('0' + index);
        emit_text("\",\"name\":\"Port ");
        telemetry_out('1' + index);
        emit_text("\",\"port_idx\":");
        telemetry_out('1' + index);
        emit_text(",\"media\":\"GE\",\"enabled\":");
        emit_bool(!(telemetry.disabled & mask));
        emit_text(",\"is_uplink\":");
        emit_bool(telemetry.uplink == index + 1);
        emit_link(index, mask);
        telemetry_out('}');
    }
    telemetry_out(']');
}

static void emit_interfaces(void)
{
    uint8_t port = telemetry.uplink;
    uint8_t mask;

    emit_text(",\"ethernet_table\":[{\"mac\":\"" LAB_MAC
              "\",\"name\":\"eth0\",\"num_port\":8}]");
    if (port < 1 || port > 8)
        return;

    mask = (uint8_t)(1u << (port - 1));
    emit_text(",\"uplink\":\"eth");
    telemetry_out('0' + port - 1);
    emit_text("\",\"if_table\":[{\"name\":\"eth");
    telemetry_out('0' + port - 1);
    emit_text("\",\"ip\":\"" LAB_IP "\",\"mac\":\"" LAB_MAC
              "\",\"num_port\":8,\"enable\":");
    emit_bool(!(telemetry.disabled & mask));
    emit_link(port - 1, mask);
    emit_text("}]");
}

void telemetry_emit(void)
{
    uint8_t index;

    emit_text("{\"mac\":\"" LAB_MAC "\",\"serial\":\"025450108005\","
              "\"ip\":\"" LAB_IP "\",\"model\":\"US8\","
              "\"model_display\":\"TL-SG108PE LAB\",\"type\":\"usw\","
              "\"hostname\":\"tl-sg108pe-lab\",\"version\":\"7.4.1.16850\","
              "\"inform_url\":\"http://127.0.0.1:8080/inform\",\"uptime\":");
    emit_number(telemetry.uptime);
    emit_text(",\"time\":");
    emit_number(telemetry.now);
    emit_text(",\"cfgversion\":\"");
    for (index = 0; index < sizeof(telemetry.version) - 1 && telemetry.version[index]; ++index)
        telemetry_out(telemetry.version[index]);
    emit_text("\",\"default\":");
    emit_bool(!telemetry.adopted);
    emit_text(",\"_default_key\":");
    emit_bool(!telemetry.adopted);
    emit_text(",\"state\":");
    telemetry_out(telemetry.adopted ? '4' : '1');
    if (telemetry.adopted) {
        emit_ports();
        emit_interfaces();
    }
    telemetry_out('}');
}

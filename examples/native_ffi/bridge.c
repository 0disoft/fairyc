#include <stdint.h>

typedef struct {
    int64_t id, count, checksum;
} Packet;

Packet update(Packet packet, int32_t *value) {
    *value += 2;
    packet.checksum = packet.id + packet.count;
    return packet;
}

#define _GNU_SOURCE
#include <arpa/inet.h>
#include <errno.h>
#include <fcntl.h>
#include <linux/ion.h>
#include <linux/msm_ion.h>
#include <linux/videodev2.h>
#include <media/msm_cam_sensor.h>
#include <media/msm_camsensor_sdk.h>
#include <media/msmb_isp.h>
#include <media/msmb_ispif.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <sound/asound.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

#define MAX_WIDTH 1920
#define MAX_HEIGHT 1080
#define MAX_FRAME_BYTES (MAX_WIDTH * MAX_HEIGHT * 2)
#define NUM_ION_BUFS 4
#define LISTEN_PORT 8085
#define JPEG_CAP_BYTES (1024 * 1024)

struct pod_cci_xfer {
    uint16_t reg;
    uint16_t len;
    uint8_t data[12];
};

#define POD_CCI_RESET _IO('P', 1)
#define POD_CCI_READ  _IOWR('P', 2, struct pod_cci_xfer)
#define POD_CCI_WRITE _IOW('P', 3, struct pod_cci_xfer)

/* Multi-mode EDIDs for TC358840 ("OpenPod HDMI", 48 kHz stereo PCM audio) */
static const uint8_t EDID_1080P[256] = {
    0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00, 0x3e, 0x04, 0x96, 0x80, 0x01, 0x00, 0x00, 0x00,
    0x01, 0x24, 0x01, 0x03, 0x80, 0x46, 0x27, 0x78, 0x0a, 0xee, 0x91, 0xa3, 0x54, 0x4c, 0x99, 0x26,
    0x0f, 0x50, 0x54, 0x21, 0x08, 0x00, 0xd1, 0xc0, 0x81, 0xc0, 0x61, 0x40, 0x45, 0x40, 0x01, 0x01,
    0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x02, 0x3a, 0x80, 0x18, 0x71, 0x38, 0x2d, 0x40, 0x58, 0x2c,
    0x45, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1e, 0x00, 0x00, 0x00, 0xfc, 0x00, 0x4f, 0x70, 0x65,
    0x6e, 0x50, 0x6f, 0x64, 0x20, 0x48, 0x44, 0x4d, 0x49, 0x0a, 0x00, 0x00, 0x00, 0xfd, 0x00, 0x30,
    0x4b, 0x0f, 0x51, 0x11, 0x00, 0x0a, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x00, 0x00, 0x00, 0x10,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x26,
    0x02, 0x03, 0x16, 0xc1, 0x43, 0x90, 0x04, 0x01, 0x23, 0x09, 0x07, 0x07, 0x83, 0x01, 0x00, 0x00,
    0x65, 0x03, 0x0c, 0x00, 0x10, 0x00, 0x02, 0x3a, 0x80, 0x18, 0x71, 0x38, 0x2d, 0x40, 0x58, 0x2c,
    0x45, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1e, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x39,
};

static const uint8_t EDID_720P[256] = {
    0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00, 0x3e, 0x04, 0x96, 0x80, 0x01, 0x00, 0x00, 0x00,
    0x01, 0x24, 0x01, 0x03, 0x80, 0x46, 0x27, 0x78, 0x0a, 0xee, 0x91, 0xa3, 0x54, 0x4c, 0x99, 0x26,
    0x0f, 0x50, 0x54, 0x21, 0x08, 0x00, 0x81, 0xc0, 0x61, 0x40, 0x45, 0x40, 0x01, 0x01, 0x01, 0x01,
    0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x1d, 0x00, 0x72, 0x51, 0xd0, 0x1e, 0x20, 0x6e, 0x28,
    0x55, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1e, 0x00, 0x00, 0x00, 0xfc, 0x00, 0x4f, 0x70, 0x65,
    0x6e, 0x50, 0x6f, 0x64, 0x20, 0x48, 0x44, 0x4d, 0x49, 0x0a, 0x00, 0x00, 0x00, 0xfd, 0x00, 0x30,
    0x4b, 0x0f, 0x51, 0x11, 0x00, 0x0a, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x00, 0x00, 0x00, 0x10,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x8e,
    0x02, 0x03, 0x15, 0xc1, 0x42, 0x84, 0x01, 0x23, 0x09, 0x07, 0x07, 0x83, 0x01, 0x00, 0x00, 0x65,
    0x03, 0x0c, 0x00, 0x10, 0x00, 0x01, 0x1d, 0x00, 0x72, 0x51, 0xd0, 0x1e, 0x20, 0x6e, 0x28, 0x55,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1e, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x24,
};

static const uint8_t EDID_XGA[256] = {
    0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00, 0x3e, 0x04, 0x96, 0x80, 0x01, 0x00, 0x00, 0x00,
    0x01, 0x24, 0x01, 0x03, 0x80, 0x46, 0x27, 0x78, 0x0a, 0xee, 0x91, 0xa3, 0x54, 0x4c, 0x99, 0x26,
    0x0f, 0x50, 0x54, 0x21, 0x08, 0x00, 0x61, 0x40, 0x45, 0x40, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01,
    0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x64, 0x19, 0x00, 0x40, 0x41, 0x00, 0x26, 0x30, 0x18, 0x88,
    0x36, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x18, 0x00, 0x00, 0x00, 0xfc, 0x00, 0x4f, 0x70, 0x65,
    0x6e, 0x50, 0x6f, 0x64, 0x20, 0x48, 0x44, 0x4d, 0x49, 0x0a, 0x00, 0x00, 0x00, 0xfd, 0x00, 0x30,
    0x4b, 0x0f, 0x51, 0x11, 0x00, 0x0a, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x00, 0x00, 0x00, 0x10,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x83,
    0x02, 0x03, 0x14, 0xc1, 0x41, 0x01, 0x23, 0x09, 0x07, 0x07, 0x83, 0x01, 0x00, 0x00, 0x65, 0x03,
    0x0c, 0x00, 0x10, 0x00, 0x64, 0x19, 0x00, 0x40, 0x41, 0x00, 0x26, 0x30, 0x18, 0x88, 0x36, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x18, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x60,
};

static const uint8_t EDID_VGA[256] = {
    0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00, 0x3e, 0x04, 0x96, 0x80, 0x01, 0x00, 0x00, 0x00,
    0x01, 0x24, 0x01, 0x03, 0x80, 0x46, 0x27, 0x78, 0x0a, 0xee, 0x91, 0xa3, 0x54, 0x4c, 0x99, 0x26,
    0x0f, 0x50, 0x54, 0x20, 0x00, 0x00, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01,
    0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0xd6, 0x09, 0x80, 0xa0, 0x20, 0xe0, 0x2d, 0x10, 0x10, 0x60,
    0xa2, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x18, 0x00, 0x00, 0x00, 0xfc, 0x00, 0x4f, 0x70, 0x65,
    0x6e, 0x50, 0x6f, 0x64, 0x20, 0x48, 0x44, 0x4d, 0x49, 0x0a, 0x00, 0x00, 0x00, 0xfd, 0x00, 0x30,
    0x4b, 0x0f, 0x51, 0x11, 0x00, 0x0a, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x00, 0x00, 0x00, 0x10,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x8a,
    0x02, 0x03, 0x14, 0xc1, 0x41, 0x81, 0x23, 0x09, 0x07, 0x07, 0x83, 0x01, 0x00, 0x00, 0x65, 0x03,
    0x0c, 0x00, 0x10, 0x00, 0xd6, 0x09, 0x80, 0xa0, 0x20, 0xe0, 0x2d, 0x10, 0x10, 0x60, 0xa2, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x18, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xbc,
};

/* ---------- Built-in Baseline JPEG YCbCr 4:2:2 (UYVY) Encoder ---------- */

static const uint8_t ZIGZAG[64] = {
     0,  1,  5,  6, 14, 15, 27, 28,
     2,  4,  7, 13, 16, 26, 29, 42,
     3,  8, 12, 17, 25, 30, 41, 43,
     9, 11, 18, 24, 31, 40, 44, 53,
    10, 19, 23, 32, 39, 45, 52, 54,
    20, 22, 33, 38, 46, 51, 55, 60,
    21, 34, 37, 47, 50, 56, 59, 61,
    35, 36, 48, 49, 57, 58, 62, 63
};

static const uint8_t STD_LUMINANCE_QT[64] = {
    16, 11, 10, 16,  24,  40,  51,  61,
    12, 12, 14, 19,  26,  58,  60,  55,
    14, 13, 16, 24,  40,  57,  69,  56,
    14, 17, 22, 29,  51,  87,  80,  62,
    18, 22, 37, 56,  68, 109, 103,  77,
    24, 35, 55, 64,  81, 104, 113,  92,
    49, 64, 78, 87, 103, 121, 120, 101,
    72, 92, 95, 98, 112, 100, 103,  99
};

static const uint8_t STD_CHROMINANCE_QT[64] = {
    17, 18, 24, 47, 99, 99, 99, 99,
    18, 21, 26, 66, 99, 99, 99, 99,
    24, 26, 56, 99, 99, 99, 99, 99,
    47, 66, 99, 99, 99, 99, 99, 99,
    99, 99, 99, 99, 99, 99, 99, 99,
    99, 99, 99, 99, 99, 99, 99, 99,
    99, 99, 99, 99, 99, 99, 99, 99,
    99, 99, 99, 99, 99, 99, 99, 99
};

static const uint8_t BITS_DC_LUM[17] = { 0, 0,1,5,1,1,1,1,1,1,0,0,0,0,0,0,0 };
static const uint8_t VAL_DC_LUM[12]  = { 0,1,2,3,4,5,6,7,8,9,10,11 };
static const uint8_t BITS_DC_CHR[17] = { 0, 0,3,1,1,1,1,1,1,1,1,1,0,0,0,0,0 };
static const uint8_t VAL_DC_CHR[12]  = { 0,1,2,3,4,5,6,7,8,9,10,11 };

static const uint8_t BITS_AC_LUM[17] = { 0, 0,2,1,3,3,2,4,3,5,5,4,4,0,0,1,0x7d };
static const uint8_t VAL_AC_LUM[162] = {
    0x01,0x02,0x03,0x00,0x04,0x11,0x05,0x12,0x21,0x31,0x41,0x06,0x13,0x51,0x61,0x07,
    0x22,0x71,0x14,0x32,0x81,0x91,0xa1,0x08,0x23,0x42,0xb1,0xc1,0x15,0x52,0xd1,0xf0,
    0x24,0x33,0x62,0x72,0x82,0x09,0x0a,0x16,0x17,0x18,0x19,0x1a,0x25,0x26,0x27,0x28,
    0x29,0x2a,0x34,0x35,0x36,0x37,0x38,0x39,0x3a,0x43,0x44,0x45,0x46,0x47,0x48,0x49,
    0x4a,0x53,0x54,0x55,0x56,0x57,0x58,0x59,0x5a,0x63,0x64,0x65,0x66,0x67,0x68,0x69,
    0x6a,0x73,0x74,0x75,0x76,0x77,0x78,0x79,0x7a,0x83,0x84,0x85,0x86,0x87,0x88,0x89,
    0x8a,0x92,0x93,0x94,0x95,0x96,0x97,0x98,0x99,0x9a,0xa2,0xa3,0xa4,0xa5,0xa6,0xa7,
    0xa8,0xa9,0xaa,0xb2,0xb3,0xb4,0xb5,0xb6,0xb7,0xb8,0xb9,0xba,0xc2,0xc3,0xc4,0xc5,
    0xc6,0xc7,0xc8,0xc9,0xca,0xd2,0xd3,0xd4,0xd5,0xd6,0xd7,0xd8,0xd9,0xda,0xe1,0xe2,
    0xe3,0xe4,0xe5,0xe6,0xe7,0xe8,0xe9,0xea,0xf1,0xf2,0xf3,0xf4,0xf5,0xf6,0xf7,0xf8,
    0xf9,0xfa
};

static const uint8_t BITS_AC_CHR[17] = { 0, 0,2,1,2,4,4,3,4,7,5,4,4,0,1,2,0x77 };
static const uint8_t VAL_AC_CHR[162] = {
    0x00,0x01,0x02,0x03,0x11,0x04,0x05,0x21,0x31,0x06,0x12,0x41,0x51,0x07,0x61,0x71,
    0x13,0x22,0x32,0x81,0x08,0x14,0x42,0x91,0xa1,0xb1,0xc1,0x09,0x23,0x33,0x52,0xf0,
    0x15,0x62,0x72,0xd1,0x0a,0x16,0x24,0x34,0xe1,0x25,0xf1,0x17,0x18,0x19,0x1a,0x26,
    0x27,0x28,0x29,0x2a,0x35,0x36,0x37,0x38,0x39,0x3a,0x43,0x44,0x45,0x46,0x47,0x48,
    0x49,0x4a,0x53,0x54,0x55,0x56,0x57,0x58,0x59,0x5a,0x63,0x64,0x65,0x66,0x67,0x68,
    0x69,0x6a,0x73,0x74,0x75,0x76,0x77,0x78,0x79,0x7a,0x82,0x83,0x84,0x85,0x86,0x87,
    0x88,0x89,0x8a,0x92,0x93,0x94,0x95,0x96,0x97,0x98,0x99,0x9a,0xa2,0xa3,0xa4,0xa5,
    0xa6,0xa7,0xa8,0xa9,0xaa,0xb2,0xb3,0xb4,0xb5,0xb6,0xb7,0xb8,0xb9,0xba,0xc2,0xc3,
    0xc4,0xc5,0xc6,0xc7,0xc8,0xc9,0xca,0xd2,0xd3,0xd4,0xd5,0xd6,0xd7,0xd8,0xd9,0xda,
    0xe2,0xe3,0xe4,0xe5,0xe6,0xe7,0xe8,0xe9,0xea,0xf2,0xf3,0xf4,0xf5,0xf6,0xf7,0xf8,
    0xf9,0xfa
};

struct huff_sym {
    uint16_t code;
    uint8_t len;
};

static struct {
    uint8_t qy_zz[64];
    uint8_t qc_zz[64];
    int32_t qy_recip[64];
    int32_t qc_recip[64];
    struct huff_sym dc_lum[12];
    struct huff_sym dc_chr[12];
    struct huff_sym ac_lum[256];
    struct huff_sym ac_chr[256];
} g_jpg;

static void build_huff(const uint8_t *bits, const uint8_t *vals, struct huff_sym *tbl, int max_sym) {
    memset(tbl, 0, sizeof(struct huff_sym) * (size_t)max_sym);
    uint16_t code = 0;
    int k = 0;
    for (int len = 1; len <= 16; len++) {
        for (int i = 0; i < bits[len]; i++) {
            uint8_t sym = vals[k++];
            tbl[sym].code = code;
            tbl[sym].len = (uint8_t)len;
            code++;
        }
        code <<= 1;
    }
}

static void init_jpeg_tables(int quality) {
    if (quality < 1) quality = 1;
    if (quality > 100) quality = 100;
    int scale = (quality < 50) ? (5000 / quality) : (200 - quality * 2);
    for (int i = 0; i < 64; i++) {
        int qy = (STD_LUMINANCE_QT[i] * scale + 50) / 100;
        int qc = (STD_CHROMINANCE_QT[i] * scale + 50) / 100;
        if (qy < 1) qy = 1; else if (qy > 255) qy = 255;
        if (qc < 1) qc = 1; else if (qc > 255) qc = 255;
        g_jpg.qy_zz[ZIGZAG[i]] = (uint8_t)qy;
        g_jpg.qc_zz[ZIGZAG[i]] = (uint8_t)qc;
        g_jpg.qy_recip[i] = (1 << 20) / qy;
        g_jpg.qc_recip[i] = (1 << 20) / qc;
    }
    build_huff(BITS_DC_LUM, VAL_DC_LUM, g_jpg.dc_lum, 12);
    build_huff(BITS_DC_CHR, VAL_DC_CHR, g_jpg.dc_chr, 12);
    build_huff(BITS_AC_LUM, VAL_AC_LUM, g_jpg.ac_lum, 256);
    build_huff(BITS_AC_CHR, VAL_AC_CHR, g_jpg.ac_chr, 256);
}

struct jwriter {
    uint8_t *buf;
    size_t cap;
    size_t pos;
    uint32_t bitbuf;
    int bitcnt;
};

static inline void jput_byte(struct jwriter *w, uint8_t b) {
    if (w->pos < w->cap) w->buf[w->pos++] = b;
}

static inline void jput_stuffed(struct jwriter *w, uint8_t b) {
    jput_byte(w, b);
    if (b == 0xff) jput_byte(w, 0x00);
}

static inline void jput_bits(struct jwriter *w, uint32_t bits, int nbits) {
    w->bitbuf = (w->bitbuf << nbits) | (bits & ((1U << nbits) - 1U));
    w->bitcnt += nbits;
    while (w->bitcnt >= 8) {
        w->bitcnt -= 8;
        jput_stuffed(w, (uint8_t)((w->bitbuf >> w->bitcnt) & 0xffU));
    }
}

static inline void jflush_bits(struct jwriter *w) {
    if (w->bitcnt > 0) {
        int pad = 8 - w->bitcnt;
        jput_bits(w, (1U << pad) - 1U, pad);
    }
}

/* Fixed-point 8x8 FDCT (Loeffler-style integer cosine, output scaled by 8 relative to orthonormal DCT) */
static void fdct8x8(int32_t *data) {
    /* Pass 1: rows */
    int32_t *p = data;
    for (int i = 0; i < 8; i++, p += 8) {
        int32_t tmp0 = p[0] + p[7], tmp7 = p[0] - p[7];
        int32_t tmp1 = p[1] + p[6], tmp6 = p[1] - p[6];
        int32_t tmp2 = p[2] + p[5], tmp5 = p[2] - p[5];
        int32_t tmp3 = p[3] + p[4], tmp4 = p[3] - p[4];

        int32_t t10 = tmp0 + tmp3, t13 = tmp0 - tmp3;
        int32_t t11 = tmp1 + tmp2, t12 = tmp1 - tmp2;
        p[0] = t10 + t11;
        p[4] = t10 - t11;

        int32_t z1 = ((t12 + t13) * 181 + 128) >> 8; /* cos(pi/4) = 0.7071 */
        p[2] = t13 + z1;
        p[6] = t13 - z1;

        int32_t t10o = tmp4 + tmp5;
        int32_t t11o = tmp5 + tmp6;
        int32_t t12o = tmp6 + tmp7;
        int32_t z5 = ((t10o - t12o) * 98 + 128) >> 8;   /* 0.38268 */
        int32_t z2 = ((t10o * 139 + 128) >> 8) + z5;    /* 0.54119 */
        int32_t z4 = ((t12o * 334 + 128) >> 8) + z5;    /* 1.30656 */
        int32_t z3 = (t11o * 181 + 128) >> 8;           /* 0.70711 */

        int32_t z11 = tmp7 + z3, z13 = tmp7 - z3;
        p[5] = z13 + z2;
        p[3] = z13 - z2;
        p[1] = z11 + z4;
        p[7] = z11 - z4;
    }

    /* Pass 2: columns */
    for (int i = 0; i < 8; i++) {
        int32_t *c = data + i;
        int32_t tmp0 = c[0] + c[56], tmp7 = c[0] - c[56];
        int32_t tmp1 = c[8] + c[48], tmp6 = c[8] - c[48];
        int32_t tmp2 = c[16] + c[40], tmp5 = c[16] - c[40];
        int32_t tmp3 = c[24] + c[32], tmp4 = c[24] - c[32];

        int32_t t10 = tmp0 + tmp3, t13 = tmp0 - tmp3;
        int32_t t11 = tmp1 + tmp2, t12 = tmp1 - tmp2;
        c[0]  = t10 + t11;
        c[32] = t10 - t11;

        int32_t z1 = ((t12 + t13) * 181 + 128) >> 8;
        c[16] = t13 + z1;
        c[48] = t13 - z1;

        int32_t t10o = tmp4 + tmp5;
        int32_t t11o = tmp5 + tmp6;
        int32_t t12o = tmp6 + tmp7;
        int32_t z5 = ((t10o - t12o) * 98 + 128) >> 8;
        int32_t z2 = ((t10o * 139 + 128) >> 8) + z5;
        int32_t z4 = ((t12o * 334 + 128) >> 8) + z5;
        int32_t z3 = (t11o * 181 + 128) >> 8;

        int32_t z11 = tmp7 + z3, z13 = tmp7 - z3;
        c[40] = z13 + z2;
        c[24] = z13 - z2;
        c[8]  = z11 + z4;
        c[56] = z11 - z4;
    }
}

/* Note: above AAN/Loeffler pass scales basis by 1/(sqrt(2)*cos(k*pi/16)) on rows & cols! */
/* So let's use exact fixed-point AAN post-scaling per element: s[k] = 1/(2*sqrt(2)*cos(k*pi/16)), combined with quantizer! */
static const double AAN_SCALE[8] = {
    1.0, 1.3870398453, 1.3065629649, 1.1758756024,
    1.0, 0.7856949584, 0.5411961001, 0.2758993793
};

static int32_t g_qy_aan[64];
static int32_t g_qc_aan[64];

static void init_jpeg_encoder(int quality) {
    init_jpeg_tables(quality);
    for (int row = 0; row < 8; row++) {
        for (int col = 0; col < 8; col++) {
            int idx = row * 8 + col;
            double div = 8.0 * AAN_SCALE[row] * AAN_SCALE[col];
            double qy = (double)g_jpg.qy_zz[ZIGZAG[idx]] * div;
            double qc = (double)g_jpg.qc_zz[ZIGZAG[idx]] * div;
            g_qy_aan[idx] = (int32_t)((1LL << 22) / qy + 0.5);
            g_qc_aan[idx] = (int32_t)((1LL << 22) / qc + 0.5);
        }
    }
}

static const uint8_t IZIGZAG[64] = {
     0,  1,  8, 16,  9,  2,  3, 10,
    17, 24, 32, 25, 18, 11,  4,  5,
    12, 19, 26, 33, 40, 48, 41, 34,
    27, 20, 13,  6,  7, 14, 21, 28,
    35, 42, 49, 56, 57, 50, 43, 36,
    29, 22, 15, 23, 30, 37, 44, 51,
    58, 59, 52, 45, 38, 31, 39, 46,
    53, 60, 61, 54, 47, 55, 62, 63
};

static inline int bit_category(int v) {
    int a = v < 0 ? -v : v;
    int n = 0;
    while (a > 0) {
        n++;
        a >>= 1;
    }
    return n;
}

static void encode_block(struct jwriter *w, int32_t *blk, int32_t *prev_dc,
                         const int32_t *q_aan, const struct huff_sym *dc_tbl,
                         const struct huff_sym *ac_tbl) {
    fdct8x8(blk);

    int q[64];
    for (int i = 0; i < 64; i++) {
        int32_t v = blk[i];
        int32_t mul = q_aan[i];
        int32_t res = (v >= 0) ? ((int64_t)v * mul + (1 << 21)) >> 22
                               : -((((int64_t)(-v) * mul + (1 << 21)) >> 22));
        q[i] = (int)res;
    }

    int diff = q[0] - *prev_dc;
    *prev_dc = q[0];
    if (diff == 0) {
        jput_bits(w, dc_tbl[0].code, dc_tbl[0].len);
    } else {
        int cat = bit_category(diff);
        int32_t bits = diff > 0 ? diff : (diff - 1);
        jput_bits(w, dc_tbl[cat].code, dc_tbl[cat].len);
        jput_bits(w, (uint32_t)bits, cat);
    }

    int zero_run = 0;
    for (int zz = 1; zz < 64; zz++) {
        int ac = q[IZIGZAG[zz]];
        if (ac == 0) {
            zero_run++;
        } else {
            while (zero_run >= 16) {
                jput_bits(w, ac_tbl[0xf0].code, ac_tbl[0xf0].len);
                zero_run -= 16;
            }
            int cat = bit_category(ac);
            int sym = (zero_run << 4) | cat;
            int32_t bits = ac > 0 ? ac : (ac - 1);
            jput_bits(w, ac_tbl[sym].code, ac_tbl[sym].len);
            jput_bits(w, (uint32_t)bits, cat);
            zero_run = 0;
        }
    }
    if (zero_run > 0) {
        jput_bits(w, ac_tbl[0x00].code, ac_tbl[0x00].len);
    }
}

static void write_dht(struct jwriter *w, uint8_t tc_th, const uint8_t *bits, const uint8_t *vals, int nvals) {
    jput_byte(w, 0xff); jput_byte(w, 0xc4);
    uint16_t len = (uint16_t)(2 + 1 + 16 + nvals);
    jput_byte(w, (uint8_t)(len >> 8)); jput_byte(w, (uint8_t)(len & 0xff));
    jput_byte(w, tc_th);
    for (int i = 1; i <= 16; i++) jput_byte(w, bits[i]);
    for (int i = 0; i < nvals; i++) jput_byte(w, vals[i]);
}

static size_t encode_uyvy_to_jpeg(const uint8_t *uyvy, int w, int h, uint8_t *out, size_t cap) {
    struct jwriter jw = { .buf = out, .cap = cap, .pos = 0, .bitbuf = 0, .bitcnt = 0 };

    /* SOI + APP0 (JFIF) */
    static const uint8_t hdr_soi[] = {
        0xff, 0xd8,
        0xff, 0xe0, 0x00, 0x10, 'J','F','I','F',0, 1,1, 0, 0,1, 0,1, 0,0
    };
    for (size_t i = 0; i < sizeof(hdr_soi); i++) jput_byte(&jw, hdr_soi[i]);

    /* DQT 0 (Y) & DQT 1 (C) */
    jput_byte(&jw, 0xff); jput_byte(&jw, 0xdb); jput_byte(&jw, 0x00); jput_byte(&jw, 67); jput_byte(&jw, 0x00);
    for (int i = 0; i < 64; i++) jput_byte(&jw, g_jpg.qy_zz[i]);
    jput_byte(&jw, 0xff); jput_byte(&jw, 0xdb); jput_byte(&jw, 0x00); jput_byte(&jw, 67); jput_byte(&jw, 0x01);
    for (int i = 0; i < 64; i++) jput_byte(&jw, g_jpg.qc_zz[i]);

    /* SOF0: 4:2:2 (Y 2x1, Cb 1x1, Cr 1x1) */
    uint8_t sof0[] = {
        0xff, 0xc0, 0x00, 17, 8,
        (uint8_t)(h >> 8), (uint8_t)(h & 0xff),
        (uint8_t)(w >> 8), (uint8_t)(w & 0xff),
        3,
        1, 0x21, 0,
        2, 0x11, 1,
        3, 0x11, 1
    };
    for (size_t i = 0; i < sizeof(sof0); i++) jput_byte(&jw, sof0[i]);

    /* DHT */
    write_dht(&jw, 0x00, BITS_DC_LUM, VAL_DC_LUM, 12);
    write_dht(&jw, 0x10, BITS_AC_LUM, VAL_AC_LUM, 162);
    write_dht(&jw, 0x01, BITS_DC_CHR, VAL_DC_CHR, 12);
    write_dht(&jw, 0x11, BITS_AC_CHR, VAL_AC_CHR, 162);

    /* SOS */
    static const uint8_t sos[] = { 0xff, 0xda, 0x00, 12, 3, 1, 0x00, 2, 0x11, 3, 0x11, 0, 63, 0 };
    for (size_t i = 0; i < sizeof(sos); i++) jput_byte(&jw, sos[i]);

    int stride = w * 2;
    int32_t prev_y = 0, prev_cb = 0, prev_cr = 0;
    int32_t by0[64], by1[64], bcb[64], bcr[64];

    for (int my = 0; my < h; my += 8) {
        for (int mx = 0; mx < w; mx += 16) {
            for (int r = 0; r < 8; r++) {
                int sy = (my + r < h) ? (my + r) : (h - 1);
                const uint8_t *rowp = uyvy + sy * stride;
                int row8 = r * 8;
                for (int pair = 0; pair < 8; pair++) {
                    int x0 = mx + pair * 2;
                    if (x0 + 1 >= w) x0 = (w - 2) & ~1;
                    const uint8_t *px = rowp + x0 * 2;
                    uint8_t u = px[0], y0 = px[1], v = px[2], y1 = px[3];
                    if (pair < 4) {
                        by0[row8 + pair * 2]     = (int32_t)y0 - 128;
                        by0[row8 + pair * 2 + 1] = (int32_t)y1 - 128;
                    } else {
                        by1[row8 + (pair - 4) * 2]     = (int32_t)y0 - 128;
                        by1[row8 + (pair - 4) * 2 + 1] = (int32_t)y1 - 128;
                    }
                    bcb[row8 + pair] = (int32_t)u - 128;
                    bcr[row8 + pair] = (int32_t)v - 128;
                }
            }
            encode_block(&jw, by0, &prev_y,  g_qy_aan, g_jpg.dc_lum, g_jpg.ac_lum);
            encode_block(&jw, by1, &prev_y,  g_qy_aan, g_jpg.dc_lum, g_jpg.ac_lum);
            encode_block(&jw, bcb, &prev_cb, g_qc_aan, g_jpg.dc_chr, g_jpg.ac_chr);
            encode_block(&jw, bcr, &prev_cr, g_qc_aan, g_jpg.dc_chr, g_jpg.ac_chr);
        }
    }

    jflush_bits(&jw);
    jput_byte(&jw, 0xff); jput_byte(&jw, 0xd9);
    return jw.pos;
}

/* ---------- TC358840 CCI Helpers ---------- */

static int cci_rd(int fd, uint16_t reg, uint8_t *buf, uint16_t len) {
    struct pod_cci_xfer x = { .reg = reg, .len = len };
    if (ioctl(fd, POD_CCI_READ, &x) < 0) return -1;
    memcpy(buf, x.data, len);
    return 0;
}

static int cci_wr(int fd, uint16_t reg, const uint8_t *buf, uint16_t len) {
    struct pod_cci_xfer x = { .reg = reg, .len = len };
    memcpy(x.data, buf, len);
    return ioctl(fd, POD_CCI_WRITE, &x) < 0 ? -1 : 0;
}

static inline int wr8(int fd, uint16_t reg, uint8_t v) { return cci_wr(fd, reg, &v, 1); }
static inline int wr16(int fd, uint16_t reg, uint16_t v) {
    uint8_t b[2] = { (uint8_t)(v & 0xff), (uint8_t)(v >> 8) };
    return cci_wr(fd, reg, b, 2);
}
static inline int wr32(int fd, uint16_t reg, uint32_t v) {
    uint8_t b[4] = { (uint8_t)(v & 0xff), (uint8_t)(v >> 8), (uint8_t)(v >> 16), (uint8_t)(v >> 24) };
    return cci_wr(fd, reg, b, 4);
}
static inline uint8_t rd8(int fd, uint16_t reg) { uint8_t v = 0; cci_rd(fd, reg, &v, 1); return v; }
static inline uint16_t rd16(int fd, uint16_t reg) { uint8_t b[2] = {0}; cci_rd(fd, reg, b, 2); return (uint16_t)(b[0] | (b[1] << 8)); }

static int init_bridge_with_edid(int fd, const uint8_t *edid, size_t elen) {
    if (ioctl(fd, POD_CCI_RESET) < 0) {
        perror("POD_CCI_RESET");
        return -1;
    }
    wr16(fd, 0x0002, 0x3f00);
    usleep(5000);
    wr16(fd, 0x0002, 0x0000);
    wr16(fd, 0x0004, 0x8004);
    wr8(fd, 0x8544, 0x00); /* HPD low */

    /* 48 MHz refclk */
    wr8(fd, 0x8540, 0xc0); wr8(fd, 0x8541, 0x12);
    wr8(fd, 0x8630, 0x00); wr8(fd, 0x8631, 0x53); wr8(fd, 0x8632, 0x07);
    wr8(fd, 0x85ca, 0xe0); wr8(fd, 0x85cb, 0x01);
    wr8(fd, 0x85cc, 0x60); wr8(fd, 0x85cd, 0x0c);
    wr8(fd, 0x8a0c, 0xc0); wr8(fd, 0x8a0d, 0x12);
    wr8(fd, 0x8670, 0x02);
    wr32(fd, 0x8671, 0x020c49ba);
    wr32(fd, 0x8675, 0x01e1b089);

    /* PHY, Audio PLL, DDC IO */
    wr8(fd, 0x8410, 0x02); wr8(fd, 0x8411, 0x80); wr8(fd, 0x8412, 0x50);
    wr8(fd, 0x8414, 0xb2); usleep(1000); wr8(fd, 0x8414, 0xb3);
    wr8(fd, 0x8413, 0x3e); wr8(fd, 0x8413, 0x3f);
    wr8(fd, 0x84f0, 0x31);
    wr8(fd, 0x84f4, 0x01);

    /* Audio: 24-bit I2S out */
    wr8(fd, 0x8600, 0x00); wr8(fd, 0x8602, 0xf3); wr8(fd, 0x8603, 0x02);
    wr8(fd, 0x8604, 0x0c); wr8(fd, 0x8606, 0x05); wr8(fd, 0x8607, 0x00);
    wr8(fd, 0x8620, 0x22); wr8(fd, 0x8640, 0x01); wr8(fd, 0x8641, 0x65);
    wr8(fd, 0x8642, 0x07); wr8(fd, 0x8652, 0x62); wr8(fd, 0x8665, 0x10);

    /* UYVY output */
    wr8(fd, 0x8a00, 0x01); wr8(fd, 0x8a01, 0x14); wr8(fd, 0x8a02, 0x02); wr8(fd, 0x8a08, 0x31);
    wr8(fd, 0x8573, 0x01); wr8(fd, 0x8574, 0x08); wr8(fd, 0x8576, 0x02); wr8(fd, 0x8577, 0x01);

    /* EDID single-byte writes */
    wr8(fd, 0x85e0, 0x02);
    wr8(fd, 0x85e3, (uint8_t)(elen & 0xff));
    wr8(fd, 0x85e4, (uint8_t)((elen >> 8) & 0xff));
    for (size_t i = 0; i < elen; i++) {
        if (wr8(fd, (uint16_t)(0x8c00 + i), edid[i]) < 0) return -1;
    }

    /* 360 MHz DDR CSI-2 TX0 */
    wr16(fd, 0x0004, 0x8cd4);
    wr16(fd, 0x0002, 0x0200); usleep(1000); wr16(fd, 0x0002, 0x0000);
    wr32(fd, 0x0108, 0x00000001);
    wr32(fd, 0x02ac, 0x0000303b);
    wr32(fd, 0x02a0, 0x00000001); usleep(10000); wr32(fd, 0x02a0, 0x00000003);
    wr32(fd, 0x010c, 0x00000001);
    wr32(fd, 0x0118, 0x00000014);
    wr32(fd, 0x0120, 0x00001388);
    wr32(fd, 0x0254, 0x00000005); wr32(fd, 0x0258, 0x00230205); wr32(fd, 0x025c, 0x000c0007);
    wr32(fd, 0x0260, 0x00120006); wr32(fd, 0x0264, 0x00005a00); wr32(fd, 0x0268, 0x0000000e);
    wr32(fd, 0x026c, 0x000c0008); wr32(fd, 0x0270, 0x00000020); wr32(fd, 0x0274, 0x0000001f);
    wr32(fd, 0x011c, 0x00000001);

    wr16(fd, 0x5000, 0x0100); wr16(fd, 0x5080, 0x0100); wr16(fd, 0x500c, 0x0000);

    wr32(fd, 0x0150, 0x00000000); usleep(1000); wr32(fd, 0x0150, 0x00000020);
    wr8(fd, 0x857f, 0xc0);
    wr8(fd, 0x854a, 0x01);
    wr16(fd, 0x0004, 0x8cf5);
    wr16(fd, 0x0006, 0x0000);
    wr8(fd, 0x8543, 0x02);
    wr8(fd, 0x8544, 0x01);

    uint16_t chip = rd16(fd, 0x0000);
    fprintf(stderr, "pod-hdmi-daemon: TC358840 initialized CHIPID=0x%04x EDID=%zuB\n", chip, elen);
    return (chip == 0x0047 || chip == 0x4700) ? 0 : -1;
}

static void restart_csi_on_lock(int fd) {
    wr8(fd, 0x854a, 0x00);
    wr8(fd, 0x857f, 0xd0);
    wr16(fd, 0x0004, 0x8cd4);
    wr16(fd, 0x0002, 0x0200); usleep(1000); wr16(fd, 0x0002, 0x0000);
    wr32(fd, 0x0108, 0x00000001);
    wr32(fd, 0x02ac, 0x0000303b);
    wr32(fd, 0x02a0, 0x00000001); usleep(10000); wr32(fd, 0x02a0, 0x00000003);
    wr32(fd, 0x010c, 0x00000001);
    wr32(fd, 0x0118, 0x00000014);
    wr32(fd, 0x0120, 0x00001388);
    wr32(fd, 0x0254, 0x00000005); wr32(fd, 0x0258, 0x00230205); wr32(fd, 0x025c, 0x000c0007);
    wr32(fd, 0x0260, 0x00120006); wr32(fd, 0x0264, 0x00005a00); wr32(fd, 0x0268, 0x0000000e);
    wr32(fd, 0x026c, 0x000c0008); wr32(fd, 0x0270, 0x00000020); wr32(fd, 0x0274, 0x0000001f);
    wr32(fd, 0x011c, 0x00000001);
    wr16(fd, 0x5000, 0x0100); wr16(fd, 0x5080, 0x0100); wr16(fd, 0x500c, 0x0000);
    wr8(fd, 0x8a00, 0x01); wr8(fd, 0x8a01, 0x14); wr8(fd, 0x8a02, 0x02); wr8(fd, 0x8a08, 0x31);
    wr32(fd, 0x0150, 0x00000000); usleep(1000); wr32(fd, 0x0150, 0x00000020);
    wr8(fd, 0x857f, 0xc0);
    wr8(fd, 0x854a, 0x01);
    wr8(fd, 0x8608, 0x00);
    wr8(fd, 0x8620, 0x22);
    wr8(fd, 0x8640, 0x01);
    wr8(fd, 0x8600, 0x00);
    wr16(fd, 0x0004, 0x8cf5);
    wr16(fd, 0x0006, 0x0000);
}

/* ---------- ALSA Mixer Enable via controlC0 ---------- */

static void enable_quat_mi2s_mixer(void) {
    int cfd = open("/dev/snd/controlC0", O_RDWR);
    if (cfd < 0) {
        perror("open controlC0");
        return;
    }
    struct snd_ctl_elem_list list;
    memset(&list, 0, sizeof(list));
    if (ioctl(cfd, SNDRV_CTL_IOCTL_ELEM_LIST, &list) < 0 || list.count == 0) {
        close(cfd);
        return;
    }
    struct snd_ctl_elem_id *pids = calloc(list.count, sizeof(struct snd_ctl_elem_id));
    if (!pids) { close(cfd); return; }
    list.offset = 0;
    list.space = list.count;
    list.pids = pids;
    if (ioctl(cfd, SNDRV_CTL_IOCTL_ELEM_LIST, &list) == 0) {
        for (unsigned int i = 0; i < list.used; i++) {
            if (strcmp((const char *)pids[i].name, "MultiMedia1 Mixer QUAT_MI2S_TX") == 0) {
                struct snd_ctl_elem_value val;
                memset(&val, 0, sizeof(val));
                val.id = pids[i];
                val.value.integer.value[0] = 1;
                if (ioctl(cfd, SNDRV_CTL_IOCTL_ELEM_WRITE, &val) == 0) {
                    fprintf(stderr, "pod-hdmi-daemon: enabled MultiMedia1 Mixer QUAT_MI2S_TX (numid=%u)\n", pids[i].numid);
                } else {
                    perror("ELEM_WRITE MultiMedia1 Mixer QUAT_MI2S_TX");
                }
                break;
            }
        }
    }
    free(pids);
    close(cfd);
}

/* ---------- Shared Daemon State ---------- */

static pthread_mutex_t g_state_mu = PTHREAD_MUTEX_INITIALIZER;
static pthread_mutex_t g_cci_mu   = PTHREAD_MUTEX_INITIALIZER;
static pthread_mutex_t g_audio_mu = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t  g_cap_cv   = PTHREAD_COND_INITIALIZER;
static pthread_mutex_t g_stage_mu = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t  g_stage_cv = PTHREAD_COND_INITIALIZER;
static pthread_mutex_t g_jpg_mu   = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t  g_jpg_cv   = PTHREAD_COND_INITIALIZER;

static int  g_cci_fd = -1;
static bool g_available = false;
static bool g_locked = false;
static int  g_width = 1920;
static int  g_height = 1080;
static double g_fps = 0.0;
static bool g_audio_present = false;
static int  g_audio_rate = 48000;
static char g_edid_profile[32] = "1080p60-audio";
static bool g_tpg = false;
static bool g_reinit_req = false;
static bool g_cap_want = false;
static bool g_audio_busy = false;
static volatile sig_atomic_t g_shutdown = 0;
static int  g_cap_gen = 0;
static int  g_cap_w = 1920;
static int  g_cap_h = 1080;
static bool g_cap_tpg = false;
static int  g_active_mjpeg_clients = 0;

static uint8_t *g_stage_buf = NULL;
static int g_stage_w = 0;
static int g_stage_h = 0;
static bool g_stage_ready = false;

static uint8_t *g_jpeg_buf = NULL;
static size_t   g_jpeg_len = 0;
static uint64_t g_jpeg_seq = 0;

/* ---------- Continuous Camera V2 Capture Thread ---------- */

static int alloc_ion_buf(int ion_fd, size_t len, int *out_fd, void **out_ptr) {
    struct ion_allocation_data alloc = {
        .len = (len + 4095UL) & ~4095UL,
        .align = 4096,
        .heap_id_mask = ION_HEAP(ION_SYSTEM_HEAP_ID),
        .flags = 0,
    };
    if (ioctl(ion_fd, ION_IOC_ALLOC, &alloc) < 0) return -1;
    struct ion_fd_data share = { .handle = alloc.handle };
    if (ioctl(ion_fd, ION_IOC_SHARE, &share) < 0) return -1;
    void *ptr = mmap(NULL, alloc.len, PROT_READ | PROT_WRITE, MAP_SHARED, share.fd, 0);
    if (ptr == MAP_FAILED) { close(share.fd); return -1; }
    memset(ptr, 0, len);
    *out_fd = share.fd;
    *out_ptr = ptr;
    return 0;
}

static void *capture_thread(void *arg) {
    (void)arg;
    int ion_fd = open("/dev/ion", O_RDONLY);
    if (ion_fd < 0) {
        perror("open /dev/ion");
        return NULL;
    }
    int buf_fds[NUM_ION_BUFS];
    void *buf_ptrs[NUM_ION_BUFS];
    for (int i = 0; i < NUM_ION_BUFS; i++) {
        if (alloc_ion_buf(ion_fd, MAX_FRAME_BYTES, &buf_fds[i], &buf_ptrs[i]) < 0) {
            perror("alloc_ion_buf");
            return NULL;
        }
    }

    while (!g_shutdown) {
        int my_gen, w, h;
        bool use_tpg;
        bool teardown_sleep = false;

        pthread_mutex_lock(&g_state_mu);
        while (!g_cap_want && !g_shutdown) {
            pthread_cond_wait(&g_cap_cv, &g_state_mu);
        }
        if (g_shutdown) {
            pthread_mutex_unlock(&g_state_mu);
            break;
        }
        my_gen = g_cap_gen;
        w = g_cap_w;
        h = g_cap_h;
        use_tpg = g_cap_tpg;
        pthread_mutex_unlock(&g_state_mu);

        size_t fsize = (size_t)w * (size_t)h * 2;
        if (fsize > MAX_FRAME_BYTES) {
            usleep(200000);
            continue;
        }

        int csiphy_fd = open("/dev/v4l-subdev0", O_RDWR);
        int csid_fd   = open("/dev/v4l-subdev3", O_RDWR);
        int vfe_fd    = open("/dev/v4l-subdev8", O_RDWR | O_NONBLOCK);
        int ispif_fd  = open("/dev/v4l-subdev10", O_RDWR);
        if (csiphy_fd < 0 || csid_fd < 0 || vfe_fd < 0 || ispif_fd < 0) {
            perror("open camera_v2 subdevs");
            if (csiphy_fd >= 0) close(csiphy_fd);
            if (csid_fd >= 0) close(csid_fd);
            if (vfe_fd >= 0) close(vfe_fd);
            if (ispif_fd >= 0) close(ispif_fd);
            usleep(500000);
            continue;
        }

        /* Recover from any prior ungraceful process termination. */
        {
            struct ispif_cfg_data pre_icfg = { .cfg_type = ISPIF_STOP_IMMEDIATELY };
            ioctl(ispif_fd, VIDIOC_MSM_ISPIF_CFG, &pre_icfg);
            pre_icfg.cfg_type = ISPIF_RELEASE;
            ioctl(ispif_fd, VIDIOC_MSM_ISPIF_CFG, &pre_icfg);
            struct msm_camera_csid_params pre_csid_p = {0};
            struct csid_cfg_data pre_csid = { .cfgtype = CSID_RELEASE };
            pre_csid.cfg.csid_params = &pre_csid_p;
            ioctl(csid_fd, VIDIOC_MSM_CSID_IO_CFG, &pre_csid);
            struct msm_camera_csiphy_params pre_phy_p = { .lane_mask = 0x1f, .csid_core = 0 };
            struct csiphy_cfg_data pre_phy = { .cfgtype = CSIPHY_RELEASE };
            pre_phy.cfg.csiphy_params = &pre_phy_p;
            ioctl(csiphy_fd, VIDIOC_MSM_CSIPHY_IO_CFG, &pre_phy);
        }

        if (!use_tpg && g_cci_fd >= 0) {
            /* Place TC358840 CSI-2 TX0 into LP-11 before CSIPHY0 powers on. */
            pthread_mutex_lock(&g_cci_mu);
            wr8(g_cci_fd, 0x854a, 0x00);
            wr8(g_cci_fd, 0x857f, 0xd0);
            wr16(g_cci_fd, 0x0004, 0x8cd4);
            wr32(g_cci_fd, 0x0150, 0x00000000);
            pthread_mutex_unlock(&g_cci_mu);
            usleep(2000);
        }

        struct csiphy_cfg_data phy_cfg = { .cfgtype = CSIPHY_INIT };
        if (ioctl(csiphy_fd, VIDIOC_MSM_CSIPHY_IO_CFG, &phy_cfg) < 0) { perror("CSIPHY_INIT"); teardown_sleep = true; goto teardown_fd; }
        struct msm_camera_csiphy_params phy_p = {
            .lane_cnt = 4, .settle_cnt = 0x14, .lane_mask = 0x1f,
            .combo_mode = 0, .csid_core = 0, .csiphy_clk = 200000000,
            .csi_3phase = 0, .data_rate = 720000000ULL,
        };
        phy_cfg.cfgtype = CSIPHY_CFG;
        phy_cfg.cfg.csiphy_params = &phy_p;
        if (ioctl(csiphy_fd, VIDIOC_MSM_CSIPHY_IO_CFG, &phy_cfg) < 0) { perror("CSIPHY_CFG"); teardown_sleep = true; goto teardown_phy; }

        struct csid_cfg_data csid_cfg = { .cfgtype = CSID_INIT };
        if (ioctl(csid_fd, VIDIOC_MSM_CSID_IO_CFG, &csid_cfg) < 0) { perror("CSID_INIT"); teardown_sleep = true; goto teardown_phy; }
        if (use_tpg) {
            struct msm_camera_csid_testmode_parms tm = {
                .num_bytes_per_line = (uint32_t)(w * 2),
                .num_lines = (uint32_t)h,
                .h_blanking_count = 0x100,
                .v_blanking_count = 0x20,
                .payload_mode = 0,
            };
            csid_cfg.cfgtype = CSID_TESTMODE_CFG;
            csid_cfg.cfg.csid_testmode_params = &tm;
            if (ioctl(csid_fd, VIDIOC_MSM_CSID_IO_CFG, &csid_cfg) < 0) { perror("CSID_TESTMODE_CFG"); }
        }
        struct msm_camera_csid_vc_cfg vc0 = { .cid = 0, .dt = 0x1e, .decode_format = 0x0f };
        struct msm_camera_csid_vc_cfg *vc_list[1] = { &vc0 };
        struct msm_camera_csid_params csid_p = {
            .lane_cnt = 4, .lane_assign = 0x4320, .phy_sel = 0, .csi_clk = 200000000,
            .lut_params = { .num_cid = 1, .vc_cfg_a = { vc0 }, .vc_cfg = { vc_list[0] } },
        };
        csid_cfg.cfgtype = CSID_CFG;
        csid_cfg.cfg.csid_params = &csid_p;
        if (ioctl(csid_fd, VIDIOC_MSM_CSID_IO_CFG, &csid_cfg) < 0) { perror("CSID_CFG"); teardown_sleep = true; goto teardown_csid; }

        struct msm_vfe_smmu_attach_cmd smmu = {
            .security_mode = NON_SECURE_MODE,
            .iommu_attach_mode = IOMMU_ATTACH,
        };
        ioctl(vfe_fd, VIDIOC_MSM_ISP_SMMU_ATTACH, &smmu);

        struct msm_vfe_input_cfg in_cfg;
        memset(&in_cfg, 0, sizeof(in_cfg));
        in_cfg.input_src = VFE_RAW_0;
        in_cfg.input_pix_clk = 148500000;
        in_cfg.d.rdi_cfg.cid = 0;
        in_cfg.d.rdi_cfg.frame_based = 1;
        if (ioctl(vfe_fd, VIDIOC_MSM_ISP_INPUT_CFG, &in_cfg) < 0) { perror("ISP_INPUT_CFG"); teardown_sleep = true; goto teardown_csid; }

        uint32_t sid = ISP_NATIVE_BUF_BIT | 1;
        struct msm_isp_buf_request breq = {
            .session_id = 1, .stream_id = sid, .num_buf = NUM_ION_BUFS, .buf_type = ISP_PRIVATE_BUF,
        };
        if (ioctl(vfe_fd, VIDIOC_MSM_ISP_REQUEST_BUF, &breq) < 0) { perror("ISP_REQUEST_BUF"); teardown_sleep = true; goto teardown_csid; }

        for (int i = 0; i < NUM_ION_BUFS; i++) {
            struct msm_isp_qbuf_info qb;
            memset(&qb, 0, sizeof(qb));
            qb.handle = breq.handle;
            qb.buf_idx = i;
            qb.buffer.num_planes = 1;
            qb.buffer.planes[0].addr = buf_fds[i];
            qb.buffer.planes[0].offset = 0;
            qb.buffer.planes[0].length = (uint32_t)fsize;
            if (ioctl(vfe_fd, VIDIOC_MSM_ISP_ENQUEUE_BUF, &qb) < 0) { perror("ISP_ENQUEUE_BUF"); teardown_sleep = true; goto teardown_buf; }
        }

        struct msm_vfe_axi_stream_request_cmd sreq;
        memset(&sreq, 0, sizeof(sreq));
        sreq.session_id = 1;
        sreq.stream_id = sid;
        sreq.output_format = V4L2_PIX_FMT_UYVY;
        sreq.stream_src = RDI_INTF_0;
        sreq.frame_base = 1;
        sreq.buf_divert = 1; /* critical for continuous ring-buffer re-enqueue via dirty_buf=1 */
        sreq.plane_cfg[0].output_width = w;
        sreq.plane_cfg[0].output_height = h;
        sreq.plane_cfg[0].output_stride = w; /* pixels */
        sreq.plane_cfg[0].output_scan_lines = h;
        sreq.plane_cfg[0].output_plane_format = Y_PLANE;
        sreq.plane_cfg[0].csid_src = 0;
        sreq.plane_cfg[0].rdi_cid = 0;
        if (ioctl(vfe_fd, VIDIOC_MSM_ISP_REQUEST_STREAM, &sreq) < 0) { perror("ISP_REQUEST_STREAM"); teardown_sleep = true; goto teardown_buf; }

        struct msm_vfe_axi_stream_update_cmd ucmd;
        memset(&ucmd, 0, sizeof(ucmd));
        ucmd.num_streams = 1;
        ucmd.update_type = UPDATE_STREAM_ADD_BUFQ;
        ucmd.update_info[0].stream_handle = sreq.axi_stream_handle;
        ucmd.update_info[0].user_stream_id = sid;
        ioctl(vfe_fd, VIDIOC_MSM_ISP_UPDATE_STREAM, &ucmd);

        struct v4l2_event_subscription sub;
        memset(&sub, 0, sizeof(sub));
        sub.type = (1 << ISP_EVENT_MASK_INDEX_ERROR) |
                   (1 << ISP_EVENT_MASK_INDEX_IOMMU_P_FAULT) |
                   (1 << ISP_EVENT_MASK_INDEX_REG_UPDATE) |
                   (1 << ISP_EVENT_MASK_INDEX_SOF) |
                   (1 << ISP_EVENT_MASK_INDEX_BUF_DIVERT) |
                   (1 << ISP_EVENT_MASK_INDEX_BUF_DONE) |
                   (1 << ISP_EVENT_MASK_INDEX_REG_UPDATE_MISSING) |
                   (1 << ISP_EVENT_MASK_INDEX_PING_PONG_MISMATCH) |
                   (1 << ISP_EVENT_MASK_INDEX_BUF_FATAL_ERROR);
        ioctl(vfe_fd, VIDIOC_SUBSCRIBE_EVENT, &sub);

        struct msm_vfe_axi_stream_cfg_cmd scfg;
        memset(&scfg, 0, sizeof(scfg));
        scfg.num_streams = 1;
        scfg.stream_handle[0] = sreq.axi_stream_handle;
        scfg.cmd = START_STREAM;
        if (ioctl(vfe_fd, VIDIOC_MSM_ISP_CFG_STREAM, &scfg) < 0) { perror("ISP_CFG_STREAM START"); teardown_sleep = true; goto teardown_stream; }

        struct ispif_cfg_data icfg;
        memset(&icfg, 0, sizeof(icfg));
        icfg.cfg_type = ISPIF_SET_VFE_INFO;
        icfg.vfe_info.num_vfe = 2;
        icfg.vfe_info.info[0].id = 0; icfg.vfe_info.info[0].ver = 0x70000000;
        icfg.vfe_info.info[1].id = 1; icfg.vfe_info.info[1].ver = 0x70000000;
        ioctl(ispif_fd, VIDIOC_MSM_ISPIF_CFG, &icfg);

        memset(&icfg, 0, sizeof(icfg));
        icfg.cfg_type = ISPIF_INIT;
        icfg.csid_version = 0x30050000;
        if (ioctl(ispif_fd, VIDIOC_MSM_ISPIF_CFG, &icfg) < 0) { perror("ISPIF_INIT"); teardown_sleep = true; goto teardown_vfe; }

        memset(&icfg, 0, sizeof(icfg));
        icfg.cfg_type = ISPIF_CFG;
        icfg.params.num = 1;
        icfg.params.entries[0].vfe_intf = VFE0;
        icfg.params.entries[0].intftype = RDI0;
        icfg.params.entries[0].num_cids = 1;
        icfg.params.entries[0].cids[0] = CID0;
        icfg.params.entries[0].csid = CSID0;
        if (ioctl(ispif_fd, VIDIOC_MSM_ISPIF_CFG, &icfg) < 0) { perror("ISPIF_CFG"); teardown_sleep = true; goto teardown_ispif; }

        icfg.cfg_type = ISPIF_START_FRAME_BOUNDARY;
        if (ioctl(ispif_fd, VIDIOC_MSM_ISPIF_CFG, &icfg) < 0) { perror("ISPIF_START"); teardown_sleep = true; goto teardown_ispif; }

        enum msm_vfe_input_src ru_src = VFE_RAW_0;
        ioctl(vfe_fd, VIDIOC_MSM_ISP_REG_UPDATE_CMD, &ru_src);
        if (!use_tpg && g_cci_fd >= 0) {
            pthread_mutex_lock(&g_cci_mu);
            restart_csi_on_lock(g_cci_fd);
            uint16_t c0 = rd16(g_cci_fd, 0x0004);
            uint8_t sys = rd8(g_cci_fd, 0x8520);
            uint8_t mute = rd8(g_cci_fd, 0x857f);
            uint8_t init_end = rd8(g_cci_fd, 0x854a);
            pthread_mutex_unlock(&g_cci_mu);
            fprintf(stderr, "pod-hdmi-daemon: TC358840 CSI started CONFCTL0=0x%04x SYS=0x%02x MUTE=0x%02x INIT=0x%02x\n",
                    c0, sys, mute, init_end);
        }
        fprintf(stderr, "pod-hdmi-daemon: capture started %dx%d (%s)\n", w, h, use_tpg ? "TPG" : "LIVE");

        struct pollfd pfd = { .fd = vfe_fd, .events = POLLPRI };
        int dbg_ev = 0;
        while (!g_shutdown) {
            pthread_mutex_lock(&g_state_mu);
            bool still_ok = !g_shutdown && g_cap_want && (g_cap_gen == my_gen);
            bool has_clients = (g_active_mjpeg_clients > 0);
            pthread_mutex_unlock(&g_state_mu);
            if (!still_ok) break;

            int pr = poll(&pfd, 1, 200);
            if (pr <= 0) continue;

            struct v4l2_event ev;
            while (ioctl(vfe_fd, VIDIOC_DQEVENT, &ev) == 0) {
                struct msm_isp_event_data *ed = (struct msm_isp_event_data *)ev.u.data;
                if (dbg_ev < 24 || (ev.type == ISP_EVENT_BUF_DIVERT && (ed->frame_id % 30) == 0)) {
                    fprintf(stderr, "pod-hdmi-daemon: vfe ev=0x%x frame=%u idx=%d clients=%d\n",
                            ev.type, ed->frame_id, ed->u.buf_done.buf_idx, has_clients ? 1 : 0);
                    if (dbg_ev < 24) dbg_ev++;
                }
                if ((ev.type & 0xFFFFFF00U) == ISP_EVENT_SOF) {
                    ioctl(vfe_fd, VIDIOC_MSM_ISP_REG_UPDATE_CMD, &ru_src);
                } else if (ev.type == ISP_EVENT_BUF_DIVERT || ev.type == ISP_EVENT_BUF_DONE) {
                    int idx = ed->u.buf_done.buf_idx;
                    if (idx >= 0 && idx < NUM_ION_BUFS) {
                        if (has_clients) {
                            pthread_mutex_lock(&g_stage_mu);
                            if (!g_stage_ready) {
                                memcpy(g_stage_buf, buf_ptrs[idx], fsize);
                                g_stage_w = w;
                                g_stage_h = h;
                                g_stage_ready = true;
                                pthread_cond_signal(&g_stage_cv);
                            }
                            pthread_mutex_unlock(&g_stage_mu);
                        }
                        if (ev.type == ISP_EVENT_BUF_DIVERT) {
                            struct msm_isp_qbuf_info qb;
                            memset(&qb, 0, sizeof(qb));
                            qb.handle = breq.handle;
                            qb.buf_idx = idx;
                            qb.dirty_buf = 1;
                            qb.buffer.num_planes = 1;
                            qb.buffer.planes[0].addr = buf_fds[idx];
                            qb.buffer.planes[0].length = (uint32_t)fsize;
                            if (ioctl(vfe_fd, VIDIOC_MSM_ISP_ENQUEUE_BUF, &qb) < 0) {
                                perror("ISP_REQUEUE");
                            }
                        }
                    }
                } else if (ev.type != ISP_EVENT_REG_UPDATE) {
                    fprintf(stderr, "pod-hdmi-daemon: VFE other event 0x%x\n", ev.type);
                }
            }
        }

        icfg.cfg_type = ISPIF_STOP_IMMEDIATELY; ioctl(ispif_fd, VIDIOC_MSM_ISPIF_CFG, &icfg);
teardown_ispif:
        icfg.cfg_type = ISPIF_RELEASE; ioctl(ispif_fd, VIDIOC_MSM_ISPIF_CFG, &icfg);
teardown_vfe:
        scfg.cmd = STOP_IMMEDIATELY; ioctl(vfe_fd, VIDIOC_MSM_ISP_CFG_STREAM, &scfg);
teardown_stream:
        {
            struct msm_vfe_axi_stream_release_cmd srel = { .stream_handle = sreq.axi_stream_handle };
            ioctl(vfe_fd, VIDIOC_MSM_ISP_RELEASE_STREAM, &srel);
        }
teardown_buf:
        ioctl(vfe_fd, VIDIOC_MSM_ISP_RELEASE_BUF, &breq);
teardown_csid:
        {
            struct msm_camera_csid_params rel_csid = {0};
            csid_cfg.cfgtype = CSID_RELEASE; csid_cfg.cfg.csid_params = &rel_csid;
            ioctl(csid_fd, VIDIOC_MSM_CSID_IO_CFG, &csid_cfg);
        }
teardown_phy:
        {
            struct msm_camera_csiphy_params rel_phy = { .lane_mask = 0x1f, .csid_core = 0 };
            phy_cfg.cfgtype = CSIPHY_RELEASE; phy_cfg.cfg.csiphy_params = &rel_phy;
            ioctl(csiphy_fd, VIDIOC_MSM_CSIPHY_IO_CFG, &phy_cfg);
        }
teardown_fd:
        close(ispif_fd); close(vfe_fd); close(csid_fd); close(csiphy_fd);
        fprintf(stderr, "pod-hdmi-daemon: capture stopped cleanly\n");
        if (teardown_sleep && !g_shutdown) usleep(300000);
    }
    return NULL;
}

/* ---------- JPEG Encoder Thread ---------- */

static double now_sec(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (double)ts.tv_sec + (double)ts.tv_nsec * 1e-9;
}

static void *encoder_thread(void *arg) {
    (void)arg;
    uint8_t *local_uyvy = malloc(MAX_FRAME_BYTES);
    uint8_t *local_jpg  = malloc(JPEG_CAP_BYTES);
    if (!local_uyvy || !local_jpg) return NULL;

    double fps_t0 = now_sec();
    int fps_frames = 0;

    while (!g_shutdown) {
        int w, h;
        pthread_mutex_lock(&g_stage_mu);
        while (!g_stage_ready && !g_shutdown) {
            pthread_cond_wait(&g_stage_cv, &g_stage_mu);
        }
        if (g_shutdown) {
            pthread_mutex_unlock(&g_stage_mu);
            break;
        }
        w = g_stage_w;
        h = g_stage_h;
        memcpy(local_uyvy, g_stage_buf, (size_t)w * (size_t)h * 2);
        g_stage_ready = false;
        pthread_mutex_unlock(&g_stage_mu);

        size_t jlen = encode_uyvy_to_jpeg(local_uyvy, w, h, local_jpg, JPEG_CAP_BYTES);
        if (jlen > 0) {
            pthread_mutex_lock(&g_jpg_mu);
            memcpy(g_jpeg_buf, local_jpg, jlen);
            g_jpeg_len = jlen;
            g_jpeg_seq++;
            pthread_cond_broadcast(&g_jpg_cv);
            pthread_mutex_unlock(&g_jpg_mu);

            fps_frames++;
            double dt = now_sec() - fps_t0;
            if (dt >= 1.0) {
                pthread_mutex_lock(&g_state_mu);
                g_fps = (double)fps_frames / dt;
                pthread_mutex_unlock(&g_state_mu);
                fps_frames = 0;
                fps_t0 = now_sec();
            }
        }
    }
    return NULL;
}

/* ---------- TC358840 Monitor Thread ---------- */

static int fs_nibble_to_rate(uint8_t fs) {
    switch (fs & 0x0f) {
        case 0x0: return 44100;
        case 0x2: return 48000;
        case 0x3: return 32000;
        case 0x8: return 88200;
        case 0xa: return 96000;
        case 0xc: return 176400;
        case 0xe: return 192000;
        default:  return 48000;
    }
}

static void apply_current_edid_locked(void) {
    const uint8_t *ed = EDID_1080P;
    size_t elen = sizeof(EDID_1080P);
    if (strcmp(g_edid_profile, "720p60-audio") == 0) {
        ed = EDID_720P; elen = sizeof(EDID_720P);
    } else if (strcmp(g_edid_profile, "xga-1024x768") == 0) {
        ed = EDID_XGA; elen = sizeof(EDID_XGA);
    } else if (strcmp(g_edid_profile, "vga-640x480") == 0) {
        ed = EDID_VGA; elen = sizeof(EDID_VGA);
    }
    if (g_cci_fd >= 0) {
        pthread_mutex_lock(&g_cci_mu);
        bool ok = (init_bridge_with_edid(g_cci_fd, ed, elen) == 0);
        pthread_mutex_unlock(&g_cci_mu);
        g_available = ok;
    }
}

static void *monitor_thread(void *arg) {
    (void)arg;
    bool prev_cap = false;
    int prev_w = 0, prev_h = 0;
    bool prev_tpg = false;
    uint8_t prev_sys = 0xff;
    uint16_t prev_dbg_w = 0, prev_dbg_h = 0;

    while (!g_shutdown) {
        bool want_reinit = false;
        bool use_tpg = false;
        pthread_mutex_lock(&g_state_mu);
        want_reinit = g_reinit_req;
        g_reinit_req = false;
        use_tpg = g_tpg;
        pthread_mutex_unlock(&g_state_mu);

        if (want_reinit) {
            pthread_mutex_lock(&g_state_mu);
            g_cap_want = false;
            g_cap_gen++;
            g_locked = false;
            g_fps = 0.0;
            pthread_cond_broadcast(&g_cap_cv);
            pthread_mutex_unlock(&g_state_mu);
            prev_cap = false;
            usleep(250000);
            pthread_mutex_lock(&g_state_mu);
            apply_current_edid_locked();
            pthread_mutex_unlock(&g_state_mu);
            sleep(1);
            continue;
        }

        bool locked = false;
        int w = 0, h = 0;
        bool audio_ok = false;
        int audio_rate = 0;

        if (use_tpg) {
            locked = true;
            w = 1920;
            h = 1080;
        } else if (g_cci_fd >= 0 && g_available) {
            pthread_mutex_lock(&g_cci_mu);
            uint8_t sys = rd8(g_cci_fd, 0x8520);
            uint8_t au0 = rd8(g_cci_fd, 0x8523);
            uint8_t fs  = rd8(g_cci_fd, 0x8621);
            uint16_t hact = (uint16_t)((rd8(g_cci_fd, 0x8582) | (rd8(g_cci_fd, 0x8583) << 8)) & 0x1fff);
            uint16_t vact = (uint16_t)((rd8(g_cci_fd, 0x858c) | (rd8(g_cci_fd, 0x858d) << 8)) & 0x1fff);
            pthread_mutex_unlock(&g_cci_mu);
            if (sys != prev_sys || hact != prev_dbg_w || vact != prev_dbg_h) {
                fprintf(stderr, "pod-hdmi-daemon: TC358840 SYS_STATUS=0x%02x AU0=0x%02x FS=0x%x Active=%ux%u\n",
                        sys, au0, fs, hact, vact);
                prev_sys = sys;
                prev_dbg_w = hact;
                prev_dbg_h = vact;
            }
            if ((sys & 0x82) == 0x82 &&
                hact >= 640 && hact <= 1920 && (hact & 1) == 0 &&
                vact >= 480 && vact <= 1080 && (vact & 1) == 0) {
                locked = true;
                w = (int)hact;
                h = (int)vact;
                audio_ok = (au0 & 0x01) != 0;
                audio_rate = audio_ok ? fs_nibble_to_rate(fs) : 0;
            }
        }

        if (locked) {
            bool need_restart = (!prev_cap || w != prev_w || h != prev_h || use_tpg != prev_tpg);
            if (need_restart) {
                if (prev_cap) {
                    pthread_mutex_lock(&g_state_mu);
                    g_cap_want = false;
                    g_cap_gen++;
                    pthread_cond_broadcast(&g_cap_cv);
                    pthread_mutex_unlock(&g_state_mu);
                    usleep(250000);
                }
                if (!use_tpg && g_cci_fd >= 0) {
                    enable_quat_mi2s_mixer();
                }
                pthread_mutex_lock(&g_state_mu);
                g_locked = true;
                g_width = w;
                g_height = h;
                g_audio_present = audio_ok;
                g_audio_rate = audio_rate;
                g_cap_w = w;
                g_cap_h = h;
                g_cap_tpg = use_tpg;
                g_cap_gen++;
                g_cap_want = true;
                pthread_cond_broadcast(&g_cap_cv);
                pthread_mutex_unlock(&g_state_mu);
                prev_cap = true; prev_w = w; prev_h = h; prev_tpg = use_tpg;
            } else {
                pthread_mutex_lock(&g_state_mu);
                g_audio_present = audio_ok;
                g_audio_rate = audio_rate;
                pthread_mutex_unlock(&g_state_mu);
            }
        } else {
            if (prev_cap) {
                pthread_mutex_lock(&g_state_mu);
                g_locked = false;
                g_fps = 0.0;
                g_audio_present = false;
                g_audio_rate = 0;
                g_cap_want = false;
                g_cap_gen++;
                pthread_cond_broadcast(&g_cap_cv);
                pthread_mutex_unlock(&g_state_mu);
                prev_cap = false; prev_w = 0; prev_h = 0;
            } else {
                pthread_mutex_lock(&g_state_mu);
                g_fps = 0.0;
                pthread_mutex_unlock(&g_state_mu);
            }
        }

        usleep(500000);
    }
    return NULL;
}

/* ---------- HTTP Server (127.0.0.1:8085) ---------- */

static int write_all(int fd, const void *buf, size_t len) {
    const uint8_t *p = (const uint8_t *)buf;
    size_t sent = 0;
    while (sent < len) {
        ssize_t n = send(fd, p + sent, len - sent, MSG_NOSIGNAL);
        if (n <= 0) {
            if (errno == EINTR) continue;
            return -1;
        }
        sent += (size_t)n;
    }
    return 0;
}

static void send_json(int fd, int code, const char *body) {
    char hdr[256];
    int blen = (int)strlen(body);
    int hlen = snprintf(hdr, sizeof(hdr),
        "HTTP/1.1 %d OK\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n",
        code, blen);
    if (write_all(fd, hdr, (size_t)hlen) == 0) {
        write_all(fd, body, (size_t)blen);
    }
}

static void serve_mjpeg(int fd) {
    const char *hdr =
        "HTTP/1.1 200 OK\r\n"
        "Content-Type: multipart/x-mixed-replace; boundary=frame\r\n"
        "Cache-Control: no-store\r\n"
        "Connection: close\r\n\r\n";
    if (write_all(fd, hdr, strlen(hdr)) < 0) return;

    pthread_mutex_lock(&g_state_mu);
    g_active_mjpeg_clients++;
    pthread_mutex_unlock(&g_state_mu);

    uint8_t *frame = malloc(JPEG_CAP_BYTES);
    uint64_t last_seq = 0;
    if (frame) {
        while (!g_shutdown) {
            size_t flen = 0;
            pthread_mutex_lock(&g_jpg_mu);
            while (g_jpeg_seq == last_seq) {
                struct timespec ts;
                clock_gettime(CLOCK_REALTIME, &ts);
                ts.tv_sec += 1;
                int rc = pthread_cond_timedwait(&g_jpg_cv, &g_jpg_mu, &ts);
                if (rc == ETIMEDOUT) break;
            }
            if (g_jpeg_seq != last_seq && g_jpeg_len > 0) {
                flen = g_jpeg_len;
                memcpy(frame, g_jpeg_buf, flen);
                last_seq = g_jpeg_seq;
            }
            pthread_mutex_unlock(&g_jpg_mu);

            if (flen == 0) {
                /* Check if client socket closed via zero-byte MSG_PEEK or continue */
                char tmp;
                ssize_t pk = recv(fd, &tmp, 1, MSG_PEEK | MSG_DONTWAIT);
                if (pk == 0 || (pk < 0 && errno != EAGAIN && errno != EWOULDBLOCK)) break;
                pthread_mutex_lock(&g_state_mu);
                bool still_locked = g_locked;
                pthread_mutex_unlock(&g_state_mu);
                if (!still_locked) break;
                continue;
            }

            char phdr[128];
            int plen = snprintf(phdr, sizeof(phdr),
                "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %zu\r\n\r\n", flen);
            if (write_all(fd, phdr, (size_t)plen) < 0) break;
            if (write_all(fd, frame, flen) < 0) break;
            if (write_all(fd, "\r\n", 2) < 0) break;
        }
        free(frame);
    }

    pthread_mutex_lock(&g_state_mu);
    g_active_mjpeg_clients--;
    pthread_mutex_unlock(&g_state_mu);
}

static void set_hw_mask(struct snd_pcm_hw_params *p, int var, unsigned int bit) {
    struct snd_mask *m = &p->masks[var - SNDRV_PCM_HW_PARAM_FIRST_MASK];
    memset(m->bits, 0, sizeof(m->bits));
    m->bits[bit / 32] = 1U << (bit % 32);
}

static void set_hw_int(struct snd_pcm_hw_params *p, int var, unsigned int min, unsigned int max) {
    struct snd_interval *i = &p->intervals[var - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL];
    i->min = min; i->max = max; i->openmin = 0; i->openmax = 0; i->integer = 1; i->empty = 0;
}

static void serve_audio_pcm(int fd) {
    pthread_mutex_lock(&g_audio_mu);
    if (g_audio_busy) {
        pthread_mutex_unlock(&g_audio_mu);
        send_json(fd, 409, "{\"ok\":false,\"error\":\"audio busy\"}\n");
        return;
    }
    g_audio_busy = true;
    pthread_mutex_unlock(&g_audio_mu);

    enable_quat_mi2s_mixer();
    int pfd = open("/dev/snd/pcmC0D0c", O_RDONLY);
    if (pfd < 0) {
        pthread_mutex_lock(&g_audio_mu);
        g_audio_busy = false;
        pthread_mutex_unlock(&g_audio_mu);
        send_json(fd, 503, "{\"ok\":false,\"error\":\"pcm open failed\"}\n");
        return;
    }
    struct snd_pcm_hw_params hw;
    memset(&hw, 0, sizeof(hw));
    for (int i = 0; i < SNDRV_PCM_HW_PARAM_LAST_MASK - SNDRV_PCM_HW_PARAM_FIRST_MASK + 1; i++)
        memset(hw.masks[i].bits, 0xff, sizeof(hw.masks[i].bits));
    for (int i = 0; i < SNDRV_PCM_HW_PARAM_LAST_INTERVAL - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL + 1; i++) {
        hw.intervals[i].min = 0; hw.intervals[i].max = ~0U;
    }
    hw.rmask = ~0U;
    set_hw_mask(&hw, SNDRV_PCM_HW_PARAM_ACCESS, SNDRV_PCM_ACCESS_RW_INTERLEAVED);
    set_hw_mask(&hw, SNDRV_PCM_HW_PARAM_FORMAT, SNDRV_PCM_FORMAT_S16_LE);
    set_hw_mask(&hw, SNDRV_PCM_HW_PARAM_SUBFORMAT, SNDRV_PCM_SUBFORMAT_STD);
    set_hw_int(&hw, SNDRV_PCM_HW_PARAM_CHANNELS, 2, 2);
    set_hw_int(&hw, SNDRV_PCM_HW_PARAM_RATE, 48000, 48000);
    set_hw_int(&hw, SNDRV_PCM_HW_PARAM_PERIOD_SIZE, 960, 960);
    set_hw_int(&hw, SNDRV_PCM_HW_PARAM_PERIODS, 4, 4);

    if (ioctl(pfd, SNDRV_PCM_IOCTL_HW_PARAMS, &hw) < 0) {
        close(pfd);
        pthread_mutex_lock(&g_audio_mu);
        g_audio_busy = false;
        pthread_mutex_unlock(&g_audio_mu);
        send_json(fd, 500, "{\"ok\":false,\"error\":\"hw_params\"}\n");
        return;
    }
    struct snd_pcm_sw_params sw;
    memset(&sw, 0, sizeof(sw));
    sw.tstamp_mode = SNDRV_PCM_TSTAMP_NONE;
    sw.period_step = 1;
    sw.avail_min = 960;
    sw.start_threshold = 1;
    sw.stop_threshold = 960 * 4;
    if (ioctl(pfd, SNDRV_PCM_IOCTL_SW_PARAMS, &sw) < 0 || ioctl(pfd, SNDRV_PCM_IOCTL_PREPARE) < 0) {
        close(pfd);
        pthread_mutex_lock(&g_audio_mu);
        g_audio_busy = false;
        pthread_mutex_unlock(&g_audio_mu);
        send_json(fd, 500, "{\"ok\":false,\"error\":\"sw_params\"}\n");
        return;
    }

    const char *hdr =
        "HTTP/1.1 200 OK\r\n"
        "Content-Type: application/octet-stream\r\n"
        "Cache-Control: no-store\r\n"
        "Connection: close\r\n\r\n";
    if (write_all(fd, hdr, strlen(hdr)) < 0) {
        close(pfd);
        pthread_mutex_lock(&g_audio_mu);
        g_audio_busy = false;
        pthread_mutex_unlock(&g_audio_mu);
        return;
    }

    fprintf(stderr, "pod-hdmi-daemon: audio stream started\n");
    int16_t pcm[960 * 2];
    int periods = 0;
    int peak = 0;
    while (!g_shutdown) {
        pthread_mutex_lock(&g_state_mu);
        bool ok_audio = g_locked && !g_tpg && g_audio_present;
        pthread_mutex_unlock(&g_state_mu);
        if (!ok_audio) break;

        struct snd_xferi x = { .buf = pcm, .frames = 960 };
        if (ioctl(pfd, SNDRV_PCM_IOCTL_READI_FRAMES, &x) < 0) {
            if (errno == EPIPE) {
                ioctl(pfd, SNDRV_PCM_IOCTL_PREPARE);
                continue;
            }
            break;
        }
        if (x.result > 0) {
            if (periods < 50) {
                int ns = (int)x.result * 2;
                for (int i = 0; i < ns; i++) {
                    int v = pcm[i] < 0 ? -pcm[i] : pcm[i];
                    if (v > peak) peak = v;
                }
                periods++;
                if (periods == 50) {
                    fprintf(stderr, "pod-hdmi-daemon: audio 1s peak=%d\n", peak);
                }
            }
            if (write_all(fd, pcm, (size_t)x.result * 4) < 0) break;
        }
    }
    close(pfd);
    pthread_mutex_lock(&g_audio_mu);
    g_audio_busy = false;
    pthread_mutex_unlock(&g_audio_mu);
}

static void *client_thread(void *arg) {
    int fd = (int)(intptr_t)arg;
    struct timeval tv = { .tv_sec = 3, .tv_usec = 0 };
    setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));
    int nodelay = 1;
    setsockopt(fd, IPPROTO_TCP, TCP_NODELAY, &nodelay, sizeof(nodelay));

    char req[1024];
    ssize_t n = recv(fd, req, sizeof(req) - 1, 0);
    if (n <= 0) { close(fd); return NULL; }
    req[n] = '\0';

    char method[16] = {0}, path[256] = {0};
    sscanf(req, "%15s %255s", method, path);

    if (strncmp(path, "/status", 7) == 0) {
        char body[384];
        pthread_mutex_lock(&g_state_mu);
        snprintf(body, sizeof(body),
            "{\"available\":%s,\"locked\":%s,\"width\":%d,\"height\":%d,\"fps\":%.1f,"
            "\"audioPresent\":%s,\"audioRate\":%d,\"edid\":\"%s\",\"tpg\":%s}\n",
            g_available ? "true" : "false",
            g_locked ? "true" : "false",
            g_width, g_height, g_fps,
            g_audio_present ? "true" : "false",
            g_audio_rate,
            g_edid_profile,
            g_tpg ? "true" : "false");
        pthread_mutex_unlock(&g_state_mu);
        send_json(fd, 200, body);
    } else if (strncmp(path, "/stream.mjpg", 12) == 0) {
        serve_mjpeg(fd);
    } else if (strncmp(path, "/audio.pcm", 10) == 0) {
        serve_audio_pcm(fd);
    } else if (strncmp(path, "/edid", 5) == 0) {
        const char *q = strstr(path, "profile=");
        if (q) {
            q += 8;
            char prof[32] = {0};
            sscanf(q, "%31[^& ]", prof);
            if (strcmp(prof, "1080p60-audio") == 0 ||
                strcmp(prof, "720p60-audio") == 0 ||
                strcmp(prof, "xga-1024x768") == 0 ||
                strcmp(prof, "vga-640x480") == 0) {
                pthread_mutex_lock(&g_state_mu);
                snprintf(g_edid_profile, sizeof(g_edid_profile), "%s", prof);
                g_reinit_req = true;
                pthread_mutex_unlock(&g_state_mu);
            }
        }
        send_json(fd, 200, "{\"ok\":true}\n");
    } else if (strncmp(path, "/reinit", 7) == 0) {
        pthread_mutex_lock(&g_state_mu);
        g_reinit_req = true;
        pthread_mutex_unlock(&g_state_mu);
        send_json(fd, 200, "{\"ok\":true}\n");
    } else if (strncmp(path, "/tpg", 4) == 0) {
        bool en = (strstr(path, "enable=1") != NULL || strstr(path, "enable=true") != NULL);
        pthread_mutex_lock(&g_state_mu);
        g_tpg = en;
        pthread_mutex_unlock(&g_state_mu);
        send_json(fd, 200, "{\"ok\":true}\n");
    } else {
        send_json(fd, 404, "{\"error\":\"not found\"}\n");
    }

    close(fd);
    return NULL;
}

/* Built-in self-test: ./pod-hdmi-daemon --selftest-jpeg /tmp/out.jpg */
static int selftest_jpeg(const char *out_path) {
    int w = 1920, h = 1080;
    uint8_t *uyvy = malloc((size_t)w * (size_t)h * 2);
    uint8_t *jpg  = malloc(JPEG_CAP_BYTES);
    /* Draw 7 SMPTE-style UYVY vertical bars */
    static const uint8_t bars[7][3] = {
        {235, 128, 128}, /* White */
        {210,  16, 146}, /* Yellow */
        {170, 166,  16}, /* Cyan */
        {145,  54,  34}, /* Green */
        {106, 202, 222}, /* Magenta */
        { 81,  90, 240}, /* Red */
        { 41, 240, 110}, /* Blue */
    };
    for (int y = 0; y < h; y++) {
        uint8_t *row = uyvy + y * w * 2;
        for (int x = 0; x < w; x += 2) {
            int b = (x * 7) / w;
            row[x * 2 + 0] = bars[b][1];
            row[x * 2 + 1] = bars[b][0];
            row[x * 2 + 2] = bars[b][2];
            row[x * 2 + 3] = bars[b][0];
        }
    }
    double t0 = now_sec();
    size_t jlen = encode_uyvy_to_jpeg(uyvy, w, h, jpg, JPEG_CAP_BYTES);
    double dt_ms = (now_sec() - t0) * 1000.0;
    FILE *f = fopen(out_path, "wb");
    if (f) { fwrite(jpg, 1, jlen, f); fclose(f); }
    printf("JPEG self-test %dx%d -> %zu bytes in %.2f ms -> %s\n", w, h, jlen, dt_ms, out_path);
    free(uyvy);
    free(jpg);
    return (jlen > 1000) ? 0 : 1;
}

static void handle_sigterm(int sig) {
    (void)sig;
    g_shutdown = 1;
}

int main(int argc, char **argv) {
    setvbuf(stderr, NULL, _IONBF, 0);
    signal(SIGPIPE, SIG_IGN);
    struct sigaction sa;
    memset(&sa, 0, sizeof(sa));
    sa.sa_handler = handle_sigterm;
    sigaction(SIGINT, &sa, NULL);
    sigaction(SIGTERM, &sa, NULL);
    init_jpeg_encoder(78);

    if (argc >= 3 && strcmp(argv[1], "--selftest-jpeg") == 0) {
        return selftest_jpeg(argv[2]);
    }

    g_stage_buf = malloc(MAX_FRAME_BYTES);
    g_jpeg_buf  = malloc(JPEG_CAP_BYTES);
    if (!g_stage_buf || !g_jpeg_buf) {
        fprintf(stderr, "OOM allocating frame buffers\n");
        return 1;
    }

    g_cci_fd = open("/dev/pod_hdmi_cci", O_RDWR);
    if (g_cci_fd < 0) {
        perror("open /dev/pod_hdmi_cci");
    } else {
        pthread_mutex_lock(&g_state_mu);
        apply_current_edid_locked();
        pthread_mutex_unlock(&g_state_mu);
    }
    enable_quat_mi2s_mixer();

    pthread_t th_cap, th_enc, th_mon;
    pthread_create(&th_cap, NULL, capture_thread, NULL);
    pthread_create(&th_enc, NULL, encoder_thread, NULL);
    pthread_create(&th_mon, NULL, monitor_thread, NULL);

    int srv = socket(AF_INET, SOCK_STREAM, 0);
    int opt = 1;
    setsockopt(srv, SOL_SOCKET, SO_REUSEADDR, &opt, sizeof(opt));
    struct sockaddr_in addr = {
        .sin_family = AF_INET,
        .sin_port = htons(LISTEN_PORT),
        .sin_addr.s_addr = htonl(INADDR_LOOPBACK),
    };
    if (bind(srv, (struct sockaddr *)&addr, sizeof(addr)) < 0 || listen(srv, 16) < 0) {
        perror("bind/listen 127.0.0.1:8085");
        return 1;
    }
    fprintf(stderr, "pod-hdmi-daemon listening on 127.0.0.1:%d\n", LISTEN_PORT);

    while (!g_shutdown) {
        struct pollfd pfd = { .fd = srv, .events = POLLIN };
        int pr = poll(&pfd, 1, 200);
        if (pr <= 0) continue;
        int cfd = accept(srv, NULL, NULL);
        if (cfd < 0) {
            if (errno == EINTR) continue;
            break;
        }
        pthread_t th;
        pthread_attr_t attr;
        pthread_attr_init(&attr);
        pthread_attr_setdetachstate(&attr, PTHREAD_CREATE_DETACHED);
        if (pthread_create(&th, &attr, client_thread, (void *)(intptr_t)cfd) != 0) {
            close(cfd);
        }
        pthread_attr_destroy(&attr);
    }

    fprintf(stderr, "pod-hdmi-daemon shutting down...\n");
    close(srv);
    pthread_mutex_lock(&g_state_mu);
    g_cap_want = false;
    pthread_cond_broadcast(&g_cap_cv);
    pthread_mutex_unlock(&g_state_mu);
    pthread_mutex_lock(&g_stage_mu);
    pthread_cond_broadcast(&g_stage_cv);
    pthread_mutex_unlock(&g_stage_mu);
    pthread_join(th_cap, NULL);
    return 0;
}

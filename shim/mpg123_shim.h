/*
 * mpg123_shim: the interface DeskSafe calls in mpg123.wasm (ABI 1), the
 * same shape as wazero-libflac's flac_shim (DeskSafe SPEC-audio RG-9).
 *
 * The module decodes one MPEG audio stream (Layer I, II or III) at a time,
 * pulled frame by frame, with gapless playback: the encoder delay and
 * padding named in a LAME/Xing header are left out, as players do. It has
 * no file system: it reads the stream through one imported function,
 *
 *   env.ds_read(buf, len) -> n   n > 0 bytes read, 0 at the end, -1 to abort
 *
 * which the host implements (DeskSafe passes the audio region, no tags).
 *
 *   ds_open()     0, or < 0 when no MPEG audio is found
 *   ds_info()     pointer to a ds_info, valid after ds_open
 *   ds_decode()   frames in the next block (interleaved float32, nominally in
 *                 [-1, 1] but MP3 may exceed it) at ds_buffer(), 0 at the
 *                 end, < 0 on error
 *   ds_close()    always DS_MD5_NONE (MP3 has no checksum of the audio);
 *                 frees everything, so ds_open can start the next stream
 *   ds_errors()   0: mpg123 skips damaged frames and resynchronises without
 *                 reporting them
 *   ds_error()    a short message after a failure
 */
#ifndef MPG123_SHIM_H
#define MPG123_SHIM_H

#include <stdint.h>

#define DS_ABI_VERSION 1
#define DS_MD5_NONE 2

/* 24 bytes, little endian, no padding. */
typedef struct {
  int32_t sample_rate;
  int32_t channels;
  int32_t bits_per_sample; /* 0: MP3 has no fixed sample size */
  int32_t md5_present;     /* always 0 */
  int64_t total_samples;   /* per channel, gapless; 0 when unknown */
} ds_info;

#endif

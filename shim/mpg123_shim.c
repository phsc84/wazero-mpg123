/* mpg123_shim: see mpg123_shim.h. */
#include "mpg123_shim.h"

#include <string.h>

#include "mpg123.h"

#define EXPORT(name) __attribute__((export_name(name)))

__attribute__((import_module("env"), import_name("ds_read")))
extern int32_t ds_read(void *buf, int32_t len);

/* One MPEG frame holds at most 1152 samples of 2 channels. */
static float buffer[1152 * 2];
static ds_info info;
static const char *message = "";
static mpg123_handle *mh;
static int handle; /* the iohandle passed to the reader; its value is unused */

static int on_read(void *h, void *buf, size_t n, size_t *got) {
  (void)h;
  int32_t want = n > 0x7fffffff ? 0x7fffffff : (int32_t)n;
  int32_t k = ds_read(buf, want);
  if (k < 0) {
    message = "aborted";
    return -1;
  }
  *got = (size_t)k;
  return 0;
}

static void release(void) {
  if (mh) {
    mpg123_close(mh);
    mpg123_delete(mh);
  }
  mh = NULL;
}

static int32_t fail(const char *m) {
  if (!*message) message = m;
  return -1;
}

EXPORT("ds_abi_version") int32_t ds_abi_version(void) { return DS_ABI_VERSION; }
EXPORT("ds_info") ds_info *ds_info_ptr(void) { return &info; }
EXPORT("ds_buffer") float *ds_buffer(void) { return buffer; }
EXPORT("ds_errors") int32_t ds_errors(void) { return 0; }
EXPORT("ds_error") const char *ds_error(void) { return message; }

EXPORT("ds_open") int32_t ds_open(void) {
  release();
  memset(&info, 0, sizeof info);
  message = "";
  int err = MPG123_OK;
  mh = mpg123_new(NULL, &err);
  if (!mh) return fail("out of memory");
  mpg123_param2(mh, MPG123_FLAGS, MPG123_GAPLESS | MPG123_QUIET | MPG123_FORCE_FLOAT | MPG123_NO_PEEK_END, 0);
  mpg123_format_none(mh);
  const long *rates;
  size_t count;
  mpg123_rates(&rates, &count);
  for (size_t i = 0; i < count; i++) mpg123_format(mh, rates[i], MPG123_MONO | MPG123_STEREO, MPG123_ENC_FLOAT_32);
  if (mpg123_reader64(mh, on_read, NULL, NULL) != MPG123_OK || mpg123_open_handle64(mh, &handle) != MPG123_OK) {
    release();
    return fail("decoder init failed");
  }
  /* Read up to the first frame: it announces the format. */
  int64_t num;
  unsigned char *audio;
  size_t bytes;
  int rc = mpg123_decode_frame64(mh, &num, &audio, &bytes);
  if (rc != MPG123_NEW_FORMAT) {
    release();
    return fail(rc == MPG123_DONE ? "no MPEG audio found" : "not an MPEG audio stream");
  }
  long rate;
  int ch, enc;
  mpg123_getformat(mh, &rate, &ch, &enc);
  info.sample_rate = (int32_t)rate;
  info.channels = ch;
  int64_t len = mpg123_length64(mh);
  info.total_samples = len > 0 ? len : 0;
  return 0;
}

EXPORT("ds_decode") int32_t ds_decode(void) {
  if (!mh) return fail("not open");
  for (;;) {
    int64_t num;
    unsigned char *audio;
    size_t bytes;
    int rc = mpg123_decode_frame64(mh, &num, &audio, &bytes);
    if (rc == MPG123_DONE) return 0;
    if (rc == MPG123_NEW_FORMAT) {
      long rate;
      int ch, enc;
      mpg123_getformat(mh, &rate, &ch, &enc);
      if (rate != info.sample_rate || ch != info.channels) return fail("the format changes within the stream");
      continue;
    }
    if (rc != MPG123_OK) return fail(*message ? message : mpg123_strerror(mh));
    if (bytes == 0) continue;
    size_t floats = bytes / sizeof(float);
    if (floats > sizeof buffer / sizeof buffer[0]) return fail("frame too large");
    memcpy(buffer, audio, floats * sizeof(float));
    return (int32_t)(floats / (size_t)info.channels);
  }
}

EXPORT("ds_close") int32_t ds_close(void) {
  release();
  return DS_MD5_NONE;
}

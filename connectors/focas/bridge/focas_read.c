/* Only the customer's licensed header/library define the actual vendor ABI.
 * No FANUC headers or binaries are redistributed with this connector. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <ctype.h>
#include <errno.h>
#ifdef _WIN32
#include <windows.h>
#endif
#ifndef FOCAS_HEADER
#define FOCAS_HEADER "fwlib32.h"
#endif
#include FOCAS_HEADER

static void json_string(const char *s, size_t n) {
    size_t start = 0, end = n;
    while (start < end && (s[start] == ' ' || s[start] == '\0')) ++start;
    while (end > start && (s[end-1] == ' ' || s[end-1] == '\0')) --end;
    putchar('"');
    for (size_t i = start; i < end; ++i) {
        unsigned char c = (unsigned char)s[i];
        if (c == '"' || c == '\\') { putchar('\\'); putchar(c); }
        else if (c < 32 || c >= 127) printf("\\u%04x", (unsigned)c);
        else putchar(c);
    }
    putchar('"');
}
static int number(const char *s, long low, long high, long *out) {
    char *end;
    errno = 0;
    long n = strtol(s, &end, 10);
    if (errno || !*s || *end || n < low || n > high) return 0;
    *out = n;
    return 1;
}
int main(int argc, char **argv) {
    unsigned short handle = 0;
    short rc = 0, close_rc;
    long port, timeout, path;
    const char *failed = NULL;
    ODBSYS sys;
    ODBST status;
    ODBACT spindle, feed;
    int collect;
    if (argc != 6 || (strcmp(argv[1], "discover") && strcmp(argv[1], "collect")) ||
        !number(argv[3], 1, 65535, &port) || !number(argv[4], 1, 10, &timeout) || !number(argv[5], 1, 10, &path)) {
        fprintf(stderr, "usage: focas-read discover|collect HOST PORT TIMEOUT_SECONDS PATH\n");
        return 2;
    }
    collect = !strcmp(argv[1], "collect");
    memset(&sys, 0, sizeof(sys)); memset(&status, 0, sizeof(status));
    memset(&spindle, 0, sizeof(spindle)); memset(&feed, 0, sizeof(feed));
    /* All calls execute on this one OS thread; FOCAS handles are thread-affine. */
    rc = cnc_allclibhndl3(argv[2], (unsigned short)port, timeout, &handle);
    if (rc) { fprintf(stderr, "cnc_allclibhndl3 returned %d\n", (int)rc); return 3; }
#define READ_CALL(name, args) do { rc = name args; if (rc) { failed = #name; goto cleanup; } } while (0)
    READ_CALL(cnc_setpath, (handle, (short)path));
    READ_CALL(cnc_sysinfo, (handle, &sys));
    if (collect) {
        READ_CALL(cnc_statinfo, (handle, &status));
        READ_CALL(cnc_acts, (handle, &spindle));
        READ_CALL(cnc_actf, (handle, &feed));
    }
cleanup:
    close_rc = cnc_freelibhndl(handle);
    if (failed) { fprintf(stderr, "%s returned %d\n", failed, (int)rc); return 4; }
    if (close_rc) { fprintf(stderr, "cnc_freelibhndl returned %d\n", (int)close_rc); return 4; }
    /* Emit only complete snapshots, after every required call and cleanup succeeded. */
    printf("{\"protocol\":\"focas-read/1\",\"path\":%ld,\"system\":{\"cnc_type\":", path);
    json_string(sys.cnc_type, sizeof(sys.cnc_type));
    printf(",\"mt_type\":"); json_string(sys.mt_type, sizeof(sys.mt_type));
    printf(",\"series\":"); json_string(sys.series, sizeof(sys.series));
    printf(",\"version\":"); json_string(sys.version, sizeof(sys.version));
    printf(",\"axes\":"); json_string(sys.axes, sizeof(sys.axes));
    printf("}");
    if (collect) {
        printf(",\"status\":{\"mode\":%d,\"run\":%d,\"motion\":%d,\"mstb\":%d,\"emergency\":%d,\"alarm\":%d,\"edit\":%d}",
            (int)status.aut, (int)status.run, (int)status.motion, (int)status.mstb, (int)status.emergency, (int)status.alarm, (int)status.edit);
        printf(",\"spindle_speed_raw\":%ld,\"feedrate_raw\":%ld", (long)spindle.data, (long)feed.data);
    }
    puts("}");
    return 0;
}

/* Deterministic vendor-call simulator: never opens sockets or accesses equipment. */
#include "fwlib_test.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
static const char *scenario(void) { const char *s = getenv("FOCAS_TEST_SCENARIO"); return s ? s : ""; }
static short trace(const char *name, unsigned short h) {
    const char *p = getenv("FOCAS_TEST_TRACE");
    if (p) { FILE *f = fopen(p, "a"); if (f) { fprintf(f, "%s\n", name); fclose(f); } }
    if (h != 42) return -8;
    return !strcmp(scenario(), name) ? -16 : 0;
}
short cnc_allclibhndl3(const char *host, unsigned short port, long timeout, unsigned short *h) {
    short rc = trace("cnc_allclibhndl3", 42);
    if (!strcmp(scenario(), "slow")) sleep(10);
    if (strcmp(host,"cnc.example") && strcmp(host,"2001:db8::1")) return -16;
    if (port != 8193 || timeout != 1) return -16;
    *h = 42;
    return rc;
}
short cnc_setpath(unsigned short h, short path) { return path == 1 || path == 2 ? trace("cnc_setpath",h) : 11; }
short cnc_sysinfo(unsigned short h, ODBSYS *s) {
    short rc = trace("cnc_sysinfo", h);
    memcpy(s->cnc_type,"30",2); memcpy(s->mt_type," M",2); memcpy(s->series,"B123",4); memcpy(s->version,"0001",4); memcpy(s->axes,"03",2);
    if (!strcmp(scenario(),"escape")) memcpy(s->series,"B\"\\\n",4);
    return rc;
}
short cnc_statinfo(unsigned short h, ODBST *s) { short rc=trace("cnc_statinfo",h); s->aut=1; s->run=3; s->motion=1; return rc; }
short cnc_acts(unsigned short h, ODBACT *s) { s->data=2500; return trace("cnc_acts",h); }
short cnc_actf(unsigned short h, ODBACT *s) { s->data=1250; return trace("cnc_actf",h); }
short cnc_freelibhndl(unsigned short h) { return trace("cnc_freelibhndl",h); }

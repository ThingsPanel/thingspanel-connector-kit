/* Authored test double, NOT a FANUC header and NOT ABI compatibility evidence. */
#ifndef FOCAS_TEST_H
#define FOCAS_TEST_H
#include <stdint.h>
typedef struct { short addinfo, max_axis; char cnc_type[2], mt_type[2], series[4], version[4], axes[2]; } ODBSYS;
typedef struct { short hdck, tmmode, aut, run, motion, mstb, emergency, alarm, edit; } ODBST;
typedef struct { short dummy[2]; int32_t data; } ODBACT;
short cnc_allclibhndl3(const char *, unsigned short, long, unsigned short *);
short cnc_setpath(unsigned short, short);
short cnc_sysinfo(unsigned short, ODBSYS *);
short cnc_statinfo(unsigned short, ODBST *);
short cnc_acts(unsigned short, ODBACT *);
short cnc_actf(unsigned short, ODBACT *);
short cnc_freelibhndl(unsigned short);
#endif

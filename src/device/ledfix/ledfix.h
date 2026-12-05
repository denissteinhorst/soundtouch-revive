/* ledfix – Umrechnung der LED-Nachrichten von Rhino (siehe ledfix.c). */
#ifndef LEDFIX_H
#define LEDFIX_H

#define LEDFIX_WORDS 22   /* 88 Byte */
#define LEDFIX_FULL 63    /* höchste Helligkeit für Dauerlicht */
#define LEDFIX_DIM_MAX 10 /* Rhino „gedimmt“ (Standby: 5) */
#define LEDFIX_DIM 12     /* gedimmtes Orange links im Standby */
#define LEDFIX_SCALE 4    /* nur für ledfix.conf („I“) */
#define LEDFIX_CH_MAX 6   /* ledfix.conf ohne „!“: Kanäle 0–6 */
#define LEDFIX_CH_COUNT 8

/* Kanäle des LED-Prozessors (am SoundTouch 10 zugeordnet, 05.12.2026) */
#define LEDFIX_CH_LEFT_WHITE 0
#define LEDFIX_CH_LEFT_AMBER 1
#define LEDFIX_CH_RIGHT_WHITE 3
#define LEDFIX_CH_RIGHT_AMBER 4

#define LEDFIX_ALL (-1)       /* „*“ in ledfix.conf */
#define LEDFIX_ORIG (-1000)   /* „i“ */
#define LEDFIX_SCALED (-1001) /* „I“ */

void ledfix_transform(int w[LEDFIX_WORDS]);
int ledfix_conf(const char *buf, int n, int w[LEDFIX_WORDS]);

#endif

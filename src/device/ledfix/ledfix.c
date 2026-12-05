/*
 * ledfix – LD_PRELOAD-Bibliothek für Rhino (SoundTouch 10, LED-Steuerung).
 *
 * Rhino schickt jede LED-Einstellung als 88-Byte-Nachricht (22 × int32 LE) an den LED-Prozessor
 * (/dev/rpmsg_pru31): [Kanal, Modus, 1, Helligkeit, Musterdaten …]. Modus 0 = aus, 1 = an
 * (Helligkeit 0–63), 2 = Muster (Stufen, Wiederholungen, Pegel/Dauer-Paare), 3 = eigenes Muster.
 *
 * Kanäle (am Gerät zugeordnet): 0 links weiß, 1 links orange, 2/5/7 Bluetooth, 3 rechts weiß,
 * 4 rechts orange, 6 AUX. Die weißen LEDs links und rechts sind auf dem ST10 kaum sichtbar (etwa
 * 5 % der anderen, unabhängig von Modus und Pegel), die orangen leuchten hell. Deshalb:
 *   links:  die WLAN-Anzeige von Rhino (Kanal 0) erscheint orange auf Kanal 1: eingeschaltet in
 *           voller Helligkeit, im Standby gedimmt (Rhino: Helligkeit 5), solange WLAN verbunden ist;
 *   rechts: „Gerät läuft“ von Rhino (Kanal 3) erscheint orange auf Kanal 4, aber nur, wenn weder
 *           Bluetooth noch AUX aktiv ist (also beim Radio).
 * Eigene Orange-Meldungen von Rhino auf Kanal 1/4 (Fehler, Einrichtung) haben Vorrang.
 * Rhino schickt nach jedem Ereignis alle Kanäle in der Reihenfolge 0,1,2,5,7,6,3,4.
 *
 * Diese Bibliothek fängt write() ab und schreibt nur diese Nachrichten um, alles andere geht
 * unverändert per Systemaufruf durch.
 *
 * Ohne libc-Abhängigkeiten (das Gerät hat glibc 2.15): Systemaufrufe direkt, nur __errno_location
 * wird aus der libc des Geräts benutzt. Die Umrechnung ist eine reine Funktion und wird auf dem
 * Rechner mit ledfix_test.c geprüft.
 */

#include "ledfix.h"

/* Zustand aus den letzten Nachrichten von Rhino */
static int left[LEDFIX_WORDS];  /* linke LED (orange), abgeleitet aus WLAN weiß */
static int right[LEDFIX_WORDS]; /* rechte LED (orange), abgeleitet aus rechts weiß */
static int bt[LEDFIX_CH_COUNT]; /* Kanal an (Bluetooth 2/5/7, AUX 6) */

static int is_on(const int *w)
{
	return w[1] != 0 && !(w[1] == 1 && w[3] <= 0);
}

static void copy_msg(int *dst, const int *src)
{
	int i;
	for (i = 0; i < LEDFIX_WORDS; i++) {
		dst[i] = src[i];
	}
}

static void off_msg(int *w, int ch)
{
	int i;
	for (i = 0; i < LEDFIX_WORDS; i++) {
		w[i] = 0;
	}
	w[0] = ch;
	w[2] = 1;
}

/* abgeleitete Nachricht auf einen anderen Kanal legen; Dauerlicht in voller Helligkeit, Boses
 * „gedimmt“ (Standby, Helligkeit ≤ LEDFIX_DIM_MAX) als LEDFIX_DIM */
static void derive(int *dst, const int *src, int ch)
{
	copy_msg(dst, src);
	dst[0] = ch;
	if (dst[1] == 1 && dst[3] > 0) {
		dst[3] = dst[3] <= LEDFIX_DIM_MAX ? LEDFIX_DIM : LEDFIX_FULL;
	}
}

void ledfix_transform(int w[LEDFIX_WORDS])
{
	int ch = w[0];

	if (ch < 0 || ch >= LEDFIX_CH_COUNT) {
		return;
	}
	if (left[2] == 0) { /* erster Aufruf: Ausgangszustand „aus“ */
		off_msg(left, LEDFIX_CH_LEFT_AMBER);
		off_msg(right, LEDFIX_CH_RIGHT_AMBER);
	}
	switch (ch) {
	case LEDFIX_CH_LEFT_WHITE:
		/* WLAN-Anzeige (an, gedimmt im Standby, blinkend) orange und hell statt weiß und kaum sichtbar */
		derive(left, w, LEDFIX_CH_LEFT_AMBER);
		copy_msg(w, left);
		break;
	case LEDFIX_CH_LEFT_AMBER:
		/* eigene Orange-Meldungen von Rhino haben Vorrang, sonst die WLAN-Anzeige */
		if (!is_on(w)) {
			copy_msg(w, left);
		}
		break;
	case LEDFIX_CH_RIGHT_WHITE:
		/* „läuft“ nur beim Radio: nicht bei Bluetooth oder AUX */
		if (is_on(w) && !bt[2] && !bt[5] && !bt[7] && !bt[6]) {
			derive(right, w, LEDFIX_CH_RIGHT_AMBER);
		} else {
			off_msg(right, LEDFIX_CH_RIGHT_AMBER);
		}
		copy_msg(w, right);
		break;
	case LEDFIX_CH_RIGHT_AMBER:
		if (!is_on(w)) {
			copy_msg(w, right);
		}
		break;
	default:
		bt[ch] = is_on(w);
		break;
	}
}

/*
 * ledfix_conf wendet eine Versuchs-Einstellung an (siehe conf_apply): Zeilen "<Kanal oder *> <w1> …",
 * Werte Zahl, "i" (Helligkeit von Rhino) oder "I" (× 4, höchstens 255). Normale Zeilen gelten nur
 * für Dauerlicht (Modus 1), Zeilen mit „!“ vor dem Kanal für jede Nachricht dieses Kanals (zum
 * Zuordnen der Kanäle). Die erste passende Zeile ersetzt w[1…]; Rückgabe 1 bei Treffer.
 */
int ledfix_conf(const char *buf, int n, int w[LEDFIX_WORDS])
{
	int tmp[LEDFIX_WORDS];
	int i, pos = 0, tok = 0, have = 0, val = 0, line_ch = -2, force = 0;
	int solid = w[0] >= 0 && w[0] <= LEDFIX_CH_MAX && w[1] == 1 && w[3] > 0;

	for (i = 0; i <= n; i++) {
		char c = i < n ? buf[i] : '\n';
		if (c == ' ' || c == '\t' || c == '\n' || c == '\r') {
			if (have) {
				if (tok == 0) {
					line_ch = val;
				} else if (pos < LEDFIX_WORDS - 1) {
					tmp[++pos] = val;
				}
				tok++;
				have = 0;
				val = 0;
			}
			if (c == '\n') {
				if (pos > 0 && (line_ch == LEDFIX_ALL || line_ch == w[0]) && (force || solid)) {
					int j, inten = w[3];
					for (j = 1; j < LEDFIX_WORDS; j++) {
						int v = j <= pos ? tmp[j] : 0;
						if (v == LEDFIX_ORIG) {
							v = inten;
						} else if (v == LEDFIX_SCALED) {
							v = inten * LEDFIX_SCALE > LEDFIX_FULL ? LEDFIX_FULL : inten * LEDFIX_SCALE;
						}
						w[j] = v;
					}
					return 1;
				}
				tok = 0;
				pos = 0;
				line_ch = -2;
				force = 0;
			}
		} else if (c == '!' && tok == 0 && !have) {
			force = 1; /* Zeile gilt für jede Nachricht dieses Kanals, auch „aus“ */
		} else if (c == '*') {
			val = LEDFIX_ALL;
			have = 1;
		} else if (c == 'i') {
			val = LEDFIX_ORIG;
			have = 1;
		} else if (c == 'I') {
			val = LEDFIX_SCALED;
			have = 1;
		} else if (c >= '0' && c <= '9' && val >= 0) {
			val = val * 10 + (c - '0');
			have = 1;
		}
	}
	return 0;
}

#ifndef LEDFIX_HOST_TEST

typedef unsigned int size_t;
typedef int ssize_t;

extern int *__errno_location(void);

static long sys3(long n, long a, long b, long c)
{
	register long r7 __asm__("r7") = n;
	register long r0 __asm__("r0") = a;
	register long r1 __asm__("r1") = b;
	register long r2 __asm__("r2") = c;
	__asm__ volatile("svc 0" : "+r"(r0) : "r"(r7), "r"(r1), "r"(r2) : "memory");
	return r0;
}

#define NR_WRITE 4
#define NR_OPEN 5
#define NR_CLOSE 6
#define NR_READLINK 85
#define O_WRONLY_APPEND_CREAT (01 | 02000 | 0100)

/* Protokoll der ersten LOG_MAX Nachrichten an den LED-Prozessor (roh, hex), nur im RAM */
#define LOG_MAX 300
static const char log_path[] = "/var/volatile/strev/ledfix.log";
static int log_count;

static void log_msg(const void *b, size_t n, int transformed)
{
	static const char hex[] = "0123456789abcdef";
	char line[2 * 256 + 8];
	const unsigned char *s = b;
	size_t i, p = 0;
	long fd;

	if (log_count >= LOG_MAX) {
		return;
	}
	log_count++;
	line[p++] = transformed ? '*' : ' ';
	for (i = 0; i < n && i < 256; i++) {
		line[p++] = hex[s[i] >> 4];
		line[p++] = hex[s[i] & 15];
	}
	line[p++] = '\n';
	fd = sys3(NR_OPEN, (long)log_path, O_WRONLY_APPEND_CREAT, 0600);
	if (fd >= 0) {
		sys3(NR_WRITE, fd, (long)line, (long)p);
		sys3(NR_CLOSE, fd, 0, 0);
	}
}

static const char led_dev[] = "/dev/rpmsg_pru31";

/* is_led prüft über /proc/self/fd, ob fd der LED-Kanal ist (nur bei 88-Byte-Schreibvorgängen). */
static int is_led(int fd)
{
	char path[32] = "/proc/self/fd/";
	char buf[sizeof(led_dev)];
	char digits[12];
	int n = 0, i, p = 14;
	long r;

	if (fd < 0) {
		return 0;
	}
	do {
		digits[n++] = (char)('0' + fd % 10);
		fd /= 10;
	} while (fd > 0 && n < 11);
	while (n > 0) {
		path[p++] = digits[--n];
	}
	path[p] = 0;
	r = sys3(NR_READLINK, (long)path, (long)buf, sizeof(buf));
	if (r != (long)sizeof(led_dev) - 1) {
		return 0;
	}
	for (i = 0; i < (int)sizeof(led_dev) - 1; i++) {
		if (buf[i] != led_dev[i]) {
			return 0;
		}
	}
	return 1;
}

#define NR_READ 3

/*
 * Laufzeit-Einstellung für Versuche (/var/volatile/strev/ledfix.conf, nur im RAM): Zeilen
 * "<Kanal oder *> <w1> <w2> …" ersetzen für Dauerlicht (Modus 1) die Wörter ab w[1]; Werte sind
 * Zahlen, "i" (Helligkeit von Rhino) oder "I" (Helligkeit × 4, höchstens 255). Ohne Datei gilt
 * ledfix_transform.
 */
static const char conf_path[] = "/var/volatile/strev/ledfix.conf";

static int conf_apply(int w[LEDFIX_WORDS])
{
	char buf[1024];
	long fd, n;

	fd = sys3(NR_OPEN, (long)conf_path, 0, 0);
	if (fd < 0) {
		return 0;
	}
	n = sys3(NR_READ, fd, (long)buf, sizeof(buf));
	sys3(NR_CLOSE, fd, 0, 0);
	if (n <= 0) {
		return 0;
	}
	return ledfix_conf(buf, (int)n, w);
}

ssize_t write(int fd, const void *b, size_t n)
{
	long r;

	if (n != LEDFIX_WORDS * 4 && n <= 256 && is_led(fd)) {
		log_msg(b, n, 0);
		r = sys3(NR_WRITE, fd, (long)b, (long)n);
	} else if (n == LEDFIX_WORDS * 4 && is_led(fd)) {
		int w[LEDFIX_WORDS];
		const unsigned char *s = b;
		unsigned char *d = (unsigned char *)w;
		size_t i;
		for (i = 0; i < n; i++) {
			d[i] = s[i];
		}
		log_msg(b, n, 0);
		if (!conf_apply(w)) {
			ledfix_transform(w);
		}
		log_msg(w, n, 1);
		r = sys3(NR_WRITE, fd, (long)w, (long)n);
	} else {
		r = sys3(NR_WRITE, fd, (long)b, (long)n);
	}
	if (r < 0 && r > -4096) {
		*__errno_location() = (int)-r;
		return -1;
	}
	return (ssize_t)r;
}

#endif

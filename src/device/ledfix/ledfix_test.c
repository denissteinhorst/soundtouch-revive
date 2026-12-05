/* Test der Umrechnung auf dem Rechner: cc -DLEDFIX_HOST_TEST ledfix.c ledfix_test.c && ./a.out */
#include <stdio.h>
#include <string.h>
#include "ledfix.h"

static int fails;

/* send schickt eine Nachricht von Rhino durch ledfix und liefert das Ergebnis */
static int out[LEDFIX_WORDS];
static void send(int ch, int mode, int intensity)
{
	memset(out, 0, sizeof(out));
	out[0] = ch;
	out[1] = mode;
	out[2] = 1;
	out[3] = intensity;
	if (mode == 2) {
		out[4] = 2;
		out[5] = 65535;
		out[6] = 255;
		out[7] = 350;
	}
	ledfix_transform(out);
}

static void expect(const char *name, int ch, int mode, int intensity)
{
	if (out[0] != ch || out[1] != mode || out[3] != intensity) {
		printf("FEHLER %s: Kanal %d Modus %d Helligkeit %d (erwartet %d %d %d)\n", name, out[0], out[1], out[3], ch, mode, intensity);
		fails++;
	}
}

/* eine vollständige Aktualisierung wie von Rhino (Reihenfolge 0,1,2,5,7,6,3,4) */
static void refresh(int wifi, int bt, int aux, int on, int *left, int *right)
{
	send(0, wifi ? 1 : 0, wifi);
	left[0] = out[0], left[1] = out[1], left[2] = out[3];
	send(1, 0, 0);
	left[0] = out[0], left[1] = out[1], left[2] = out[3];
	send(2, bt ? 2 : 0, bt ? 63 : 0);
	send(5, 0, 0);
	send(7, 0, 0);
	send(6, aux ? 3 : 0, aux ? 63 : 0);
	send(3, on ? 1 : 0, on ? 63 : 0);
	right[0] = out[0], right[1] = out[1], right[2] = out[3];
	send(4, 0, 0);
	right[0] = out[0], right[1] = out[1], right[2] = out[3];
}

static void check(const char *name, const int *got, int ch, int mode, int intensity)
{
	if (got[0] != ch || got[1] != mode || got[2] != intensity) {
		printf("FEHLER %s: Kanal %d Modus %d Helligkeit %d (erwartet %d %d %d)\n", name, got[0], got[1], got[2], ch, mode, intensity);
		fails++;
	}
}

int main(void)
{
	int l[3], r[3];

	/* Standby mit WLAN (Rhino: WLAN weiß gedimmt 5): links orange hell, rechts aus */
	refresh(5, 0, 0, 0, l, r);
	check("Standby links gedimmt", l, 1, 1, LEDFIX_DIM);
	check("Standby rechts", r, 4, 0, 0);
	/* Radio: links an, rechts orange */
	refresh(63, 0, 0, 1, l, r);
	check("Radio links", l, 1, 1, 63);
	check("Radio rechts", r, 4, 1, 63);
	/* Bluetooth: rechts aus */
	refresh(63, 1, 0, 1, l, r);
	check("BT rechts", r, 4, 0, 0);
	/* AUX: rechts aus */
	refresh(63, 0, 1, 1, l, r);
	check("AUX rechts", r, 4, 0, 0);
	/* kein WLAN: links aus */
	refresh(0, 0, 0, 1, l, r);
	check("ohne WLAN links", l, 1, 0, 0);
	check("ohne WLAN, Radio rechts", r, 4, 1, 63);

	/* Teilaktualisierung: WLAN blinkt beim Verbinden → links orange blinkend */
	send(0, 2, 63);
	expect("WLAN blinkt links", 1, 2, 63);
	if (out[7] != 350) {
		printf("FEHLER Muster nicht übernommen\n");
		fails++;
	}
	/* Rhino-eigenes Orange links (z. B. Einrichtung) hat Vorrang */
	send(1, 2, 63);
	expect("Rhino orange links", 1, 2, 63);
	/* Rhino-eigenes Orange rechts (z. B. ohne Quelle) hat Vorrang */
	send(4, 1, 63);
	expect("Rhino orange rechts", 4, 1, 63);
	/* Kanal-weiß-Nachrichten gehen nie mehr als weiß raus */
	send(0, 1, 63);
	expect("links weiß umgelenkt", 1, 1, 63);
	send(3, 1, 63);
	expect("rechts weiß umgelenkt", 4, 1, 63);
	/* unbekannte Kanäle unverändert */
	send(9, 1, 63);
	expect("Kanal 9", 9, 1, 63);

	/* Versuchs-Einstellung */
	{
		int w[LEDFIX_WORDS] = {0, 1, 1, 63};
		const char *c1 = "* 3 1 i 0 65535\n";
		if (!ledfix_conf(c1, (int)strlen(c1), w) || w[1] != 3 || w[3] != 63 || w[4] != 0 || w[5] != 65535 || w[6] != 0) {
			printf("FEHLER conf *\n");
			fails++;
		}
		int x[LEDFIX_WORDS] = {5, 0, 1, 0};
		const char *c3 = "5 1 1 63\n";
		if (ledfix_conf(c3, (int)strlen(c3), x)) {
			printf("FEHLER conf ohne ! auf aus\n");
			fails++;
		}
		const char *c4 = "!5 1 1 63\n";
		if (!ledfix_conf(c4, (int)strlen(c4), x) || x[1] != 1 || x[3] != 63) {
			printf("FEHLER conf mit !\n");
			fails++;
		}
	}
	printf(fails ? "%d Fehler\n" : "OK\n", fails);
	return fails != 0;
}

package auth

import (
	"crypto/sha512"
	"strconv"
)

// SHA512Crypt implementiert crypt(3) "$6$" nach der Spezifikation von Ulrich Drepper
// (https://www.akkadia.org/drepper/SHA-crypt.txt). Benötigt für /etc/shadow, weil
// BusyBox cryptpw das Salt bei "rounds=" auf 2 Zeichen kürzt.
// rounds <= 0 bedeutet Standard (5000, ohne "rounds=" im Ergebnis).
func SHA512Crypt(password, salt string, rounds int) string {
	const defaultRounds = 5000
	explicit := rounds > 0
	if !explicit {
		rounds = defaultRounds
	}
	if rounds < 1000 {
		rounds = 1000
	}
	if rounds > 999_999_999 {
		rounds = 999_999_999
	}
	if len(salt) > 16 {
		salt = salt[:16]
	}
	p, s := []byte(password), []byte(salt)

	hb := sha512.New()
	hb.Write(p)
	hb.Write(s)
	hb.Write(p)
	b := hb.Sum(nil)

	ha := sha512.New()
	ha.Write(p)
	ha.Write(s)
	cnt := len(p)
	for ; cnt > 64; cnt -= 64 {
		ha.Write(b)
	}
	ha.Write(b[:cnt])
	for i := len(p); i > 0; i >>= 1 {
		if i&1 != 0 {
			ha.Write(b)
		} else {
			ha.Write(p)
		}
	}
	a := ha.Sum(nil)

	hdp := sha512.New()
	for i := 0; i < len(p); i++ {
		hdp.Write(p)
	}
	dp := hdp.Sum(nil)
	pp := repeat(dp, len(p))

	hds := sha512.New()
	for i := 0; i < 16+int(a[0]); i++ {
		hds.Write(s)
	}
	ds := hds.Sum(nil)
	sp := repeat(ds, len(s))

	for r := 0; r < rounds; r++ {
		hc := sha512.New()
		if r&1 != 0 {
			hc.Write(pp)
		} else {
			hc.Write(a)
		}
		if r%3 != 0 {
			hc.Write(sp)
		}
		if r%7 != 0 {
			hc.Write(pp)
		}
		if r&1 != 0 {
			hc.Write(a)
		} else {
			hc.Write(pp)
		}
		a = hc.Sum(nil)
	}

	out := []byte("$6$")
	if explicit {
		out = append(out, "rounds="+strconv.Itoa(rounds)+"$"...)
	}
	out = append(out, s...)
	out = append(out, '$')
	order := [][3]int{
		{0, 21, 42}, {22, 43, 1}, {44, 2, 23}, {3, 24, 45}, {25, 46, 4}, {47, 5, 26}, {6, 27, 48},
		{28, 49, 7}, {50, 8, 29}, {9, 30, 51}, {31, 52, 10}, {53, 11, 32}, {12, 33, 54}, {34, 55, 13},
		{56, 14, 35}, {15, 36, 57}, {37, 58, 16}, {59, 17, 38}, {18, 39, 60}, {40, 61, 19}, {62, 20, 41},
	}
	for _, o := range order {
		out = b64from24(out, a[o[0]], a[o[1]], a[o[2]], 4)
	}
	out = b64from24(out, 0, 0, a[63], 2)
	return string(out)
}

const cryptB64 = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

func b64from24(out []byte, b2, b1, b0 byte, n int) []byte {
	w := uint(b2)<<16 | uint(b1)<<8 | uint(b0)
	for ; n > 0; n-- {
		out = append(out, cryptB64[w&0x3f])
		w >>= 6
	}
	return out
}

func repeat(src []byte, n int) []byte {
	out := make([]byte, 0, n)
	for len(out) < n {
		k := n - len(out)
		if k > len(src) {
			k = len(src)
		}
		out = append(out, src[:k]...)
	}
	return out
}

// SaltChars ist das Alphabet für crypt-Salts.
const SaltChars = cryptB64

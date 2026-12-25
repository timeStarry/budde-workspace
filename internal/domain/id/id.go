package id

import (
	"crypto/rand"
	"encoding/binary"
	"math/big"
	"sync"
	"time"
)

const (
	crockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	base62Alphabet    = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

var (
	mu       sync.Mutex
	lastMs   uint64
	lastRand [10]byte
)

// NewULID generates a lexicographically sortable, monotonic 26-character ULID.
func NewULID() string {
	return NewULIDAt(time.Now().UTC())
}

// NewULIDAt generates a monotonic ULID anchored at the provided timestamp.
func NewULIDAt(t time.Time) string {
	ms := uint64(t.UnixMilli())

	mu.Lock()
	var rnd [10]byte
	if ms == lastMs {
		rnd = lastRand
		for i := len(rnd) - 1; i >= 0; i-- {
			rnd[i]++
			if rnd[i] != 0 {
				break
			}
		}
	} else {
		if _, err := rand.Read(rnd[:]); err != nil {
			mu.Unlock()
			panic("crypto/rand failed: " + err.Error())
		}
		lastMs = ms
	}
	lastRand = rnd
	mu.Unlock()

	var raw [16]byte
	binary.BigEndian.PutUint16(raw[0:2], uint16(ms>>32))
	binary.BigEndian.PutUint32(raw[2:6], uint32(ms))
	copy(raw[6:16], rnd[:])

	return encodeBase32(raw)
}

// NewShortCode generates a cryptographically random Base62 short code of length n.
func NewShortCode(n int) string {
	if n <= 0 {
		n = 12
	}
	max := big.NewInt(int64(len(base62Alphabet)))
	out := make([]byte, n)
	for i := range n {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		out[i] = base62Alphabet[idx.Int64()]
	}
	return string(out)
}

func encodeBase32(b [16]byte) string {
	var out [26]byte
	// Timestamp (48 bits -> 10 chars)
	out[0] = crockfordAlphabet[(b[0]&224)>>5]
	out[1] = crockfordAlphabet[b[0]&31]
	out[2] = crockfordAlphabet[(b[1]&248)>>3]
	out[3] = crockfordAlphabet[((b[1]&7)<<2)|((b[2]&192)>>6)]
	out[4] = crockfordAlphabet[(b[2]&62)>>1]
	out[5] = crockfordAlphabet[((b[2]&1)<<4)|((b[3]&240)>>4)]
	out[6] = crockfordAlphabet[((b[3]&15)<<1)|((b[4]&128)>>7)]
	out[7] = crockfordAlphabet[(b[4]&124)>>2]
	out[8] = crockfordAlphabet[((b[4]&3)<<3)|((b[5]&224)>>5)]
	out[9] = crockfordAlphabet[b[5]&31]
	// Randomness (80 bits -> 16 chars)
	out[10] = crockfordAlphabet[(b[6]&248)>>3]
	out[11] = crockfordAlphabet[((b[6]&7)<<2)|((b[7]&192)>>6)]
	out[12] = crockfordAlphabet[(b[7]&62)>>1]
	out[13] = crockfordAlphabet[((b[7]&1)<<4)|((b[8]&240)>>4)]
	out[14] = crockfordAlphabet[((b[8]&15)<<1)|((b[9]&128)>>7)]
	out[15] = crockfordAlphabet[(b[9]&124)>>2]
	out[16] = crockfordAlphabet[((b[9]&3)<<3)|((b[10]&224)>>5)]
	out[17] = crockfordAlphabet[b[10]&31]
	out[18] = crockfordAlphabet[(b[11]&248)>>3]
	out[19] = crockfordAlphabet[((b[11]&7)<<2)|((b[12]&192)>>6)]
	out[20] = crockfordAlphabet[(b[12]&62)>>1]
	out[21] = crockfordAlphabet[((b[12]&1)<<4)|((b[13]&240)>>4)]
	out[22] = crockfordAlphabet[((b[13]&15)<<1)|((b[14]&128)>>7)]
	out[23] = crockfordAlphabet[(b[14]&124)>>2]
	out[24] = crockfordAlphabet[((b[14]&3)<<3)|((b[15]&224)>>5)]
	out[25] = crockfordAlphabet[b[15]&31]
	return string(out[:])
}

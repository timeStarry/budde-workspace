package fracindex

import (
	"errors"
	"strings"
)

const (
	// Alphabet is strictly ordered by ASCII byte value for direct SQL ORDER BY sort_order ASC.
	Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	base     = 62
	// MaxKeyLen triggers sibling layer rebalancing when exceeded.
	MaxKeyLen = 48
)

var (
	ErrInvalidOrder = errors.New("fracindex: invalid key order (lower >= upper)")
	ErrInvalidChar  = errors.New("fracindex: key contains non-base62 character")
)

func digitIndex(c byte) (int, error) {
	idx := strings.IndexByte(Alphabet, c)
	if idx < 0 {
		return 0, ErrInvalidChar
	}
	return idx, nil
}

// Between returns a Base62 key strictly between lower and upper (a < result < b).
// Empty lower means start-of-list; empty upper means end-of-list.
func Between(lower, upper string) (string, error) {
	if lower != "" && upper != "" && lower >= upper {
		return "", ErrInvalidOrder
	}
	var out []byte
	for i := 0; ; i++ {
		lo := 0
		if i < len(lower) {
			d, err := digitIndex(lower[i])
			if err != nil {
				return "", err
			}
			lo = d
		}
		hi := base - 1
		if upper != "" {
			if i < len(upper) {
				d, err := digitIndex(upper[i])
				if err != nil {
					return "", err
				}
				hi = d
			} else {
				return "", ErrInvalidOrder
			}
		}

		if lo == hi {
			out = append(out, Alphabet[lo])
			continue
		}
		if hi-lo > 1 {
			mid := lo + (hi-lo)/2
			out = append(out, Alphabet[mid])
			return string(out), nil
		}
		// hi - lo == 1: keep lo digit and continue digging into next position with unbounded hi.
		out = append(out, Alphabet[lo])
		upper = ""
	}
}

// Rebalance generates n evenly spaced, short Base62 keys in strictly ascending order.
func Rebalance(n int) []string {
	keys := make([]string, 0, n)
	prev := ""
	for range n {
		next, err := Between(prev, "")
		if err != nil {
			panic(err)
		}
		keys = append(keys, next)
		prev = next
	}
	// If sequential generation grew too long for large n, assign fixed-width base62 slots.
	if len(keys) > 0 && len(keys[len(keys)-1]) > 4 {
		width := 1
		cap := base
		for cap <= n {
			cap *= base
			width++
		}
		step := cap / (n + 1)
		if step < 1 {
			step = 1
		}
		for i := range n {
			keys[i] = encodeFixed((i+1)*step, width)
		}
	}
	return keys
}

func encodeFixed(v, width int) string {
	buf := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		buf[i] = Alphabet[v%base]
		v /= base
	}
	return string(buf)
}

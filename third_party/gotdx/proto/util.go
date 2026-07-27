package proto

import (
	"strings"
	"unicode"
)

func Utf8ToGbk(text []byte) string {

	// K-line requests use numeric codes and do not require decoding names. Keep
	// this local vendored adapter dependency-free for offline desktop builds.
	result := strings.ReplaceAll(string(text), string([]byte{0x00}), "")
	return strings.TrimFunc(result, func(r rune) bool {
		return unicode.IsControl(r)
	})
}

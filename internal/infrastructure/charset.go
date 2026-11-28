package infrastructure

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	unicodeencoding "golang.org/x/text/encoding/unicode"
)

var fallbackEncodings = []encoding.Encoding{
	japanese.ShiftJIS,
	japanese.EUCJP,
	japanese.ISO2022JP,
	simplifiedchinese.GB18030,
	traditionalchinese.Big5,
}

func detectResponseEncoding(prefix []byte, contentType string) encoding.Encoding {
	detected, name, certain := charset.DetermineEncoding(prefix, contentType)
	normalizedName := strings.ToLower(name)

	if certain {
		return detected
	}
	if normalizedName == "utf-8" {
		if utf8.Valid(prefix) {
			return detected
		}
		return chooseFallbackEncoding(prefix)
	}
	if normalizedName != "" && normalizedName != "windows-1252" {
		return detected
	}
	if utf8.Valid(prefix) {
		return unicodeencoding.UTF8
	}
	return chooseFallbackEncoding(prefix)
}

func chooseFallbackEncoding(prefix []byte) encoding.Encoding {
	var bestEncoding encoding.Encoding = charmap.Windows1252
	bestScore := scoreEncoding(prefix, bestEncoding)

	for _, candidate := range fallbackEncodings {
		score := scoreEncoding(prefix, candidate)
		if score > bestScore {
			bestEncoding = candidate
			bestScore = score
		}
	}

	return bestEncoding
}

func scoreEncoding(prefix []byte, candidate encoding.Encoding) int {
	decoded, decodeError := candidate.NewDecoder().Bytes(prefix)
	if decodeError != nil {
		return -1
	}

	score := 0
	replacementCount := 0
	controlCount := 0
	cjkCount := 0
	printableCount := 0

	for _, character := range string(decoded) {
		switch {
		case character == utf8.RuneError:
			replacementCount++
		case character < 0x20 && character != '\n' && character != '\r' && character != '\t':
			controlCount++
		case unicode.IsPrint(character):
			printableCount++
			if unicode.In(character, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				cjkCount++
			}
		}
	}

	score += cjkCount * 4
	score += printableCount
	score -= replacementCount * 50
	score -= controlCount * 20

	return score
}

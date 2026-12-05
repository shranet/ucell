package ucell

import (
	"regexp"
	"strconv"
	"unicode"
	"unicode/utf8"
)

// Code - Check topgan muammo. Xatolar (IsError) - shablon qabul qilinmaydi;
// ogohlantirişlar - Памятка tavsiyasi buzilgan, moderator hal qiladi
// ("Каждое отступление от правил возможно ... при согласовании модератором").
type Code int

const (
	// ErrEmpty - tozalangandan keyin shablonda hech narsa qolmaydi.
	ErrEmpty Code = iota + 1
	// ErrUnknownVariable - Памятка da yöq özgaruvçi: %D, %W, %d{2,5},
	// %d{1,0}, %w{1,} va h.k. (ular matn bölib qoladi).
	ErrUnknownVariable
	// ErrRange - %w{1,n} da n > 20 yoki %w{1,1} ("значение n должно быть
	// не более 20. Переменную %w{1,1} использовать нельзя"), %d{1,n} da
	// n > 100 (kutubxona çegarasi).
	ErrRange
	// ErrAdjacent - ikki özgaruvçi orasida probel ham, matn ham yöq
	// (%d%d, %d.%d): qayerda biri tugab, ikkinçisi boşlanişi noma'lum.
	ErrAdjacent
	// WarnGlued - özgaruvçidan oldin yoki keyin probel yöq, harf/raqam
	// yopişgan (salom%d): Памятка 11, 12-band.
	WarnGlued
	// WarnWordsPlus - %w+ asossiz işlatilmasin: Памятка 3-5-band.
	WarnWordsPlus
	// WarnGroupsInRow - guruhli özgaruvçilar (%w+, %d+, %w{1,n}, %d{1,n})
	// ketma-ket: Памятка 7-band.
	WarnGroupsInRow
)

var codeNames = map[Code]string{
	ErrEmpty:           "empty",
	ErrUnknownVariable: "unknown_variable",
	ErrRange:           "range",
	ErrAdjacent:        "adjacent",
	WarnGlued:          "glued",
	WarnWordsPlus:      "words_plus",
	WarnGroupsInRow:    "groups_in_row",
}

func (c Code) String() string { return codeNames[c] }

// IsError - shablonni rad etadigan muammo.
func (c Code) IsError() bool { return c < WarnGlued }

// Problem - muammo va u tegişli özgaruvçi (ErrEmpty da böş).
type Problem struct {
	Code     Code
	Variable string
}

// maxWordsRange - %w{1,n} da n ning eng kattasi (Памятка).
const maxWordsRange = 20

// variableToken - % dan boşlanadigan özgaruvçi nomzodi: %d, %w (katta harf
// ham), + yoki {...} bilan.
var variableToken = regexp.MustCompile(`%[dwDW](\+|\{[^{}%\s]*\}?)?`)

type variable struct {
	text       string
	start, end int
	group      bool
}

// Check - shablonni Памятка qoidalari böyiça tekşiradi. Muammo yöq - nil.
func Check(tpl string) []Problem {
	var problems []Problem
	if CleanTemplate(tpl) == "" {
		problems = append(problems, Problem{Code: ErrEmpty})
	}

	var vars []variable
	for _, m := range variableToken.FindAllStringIndex(tpl, -1) {
		v := variable{text: tpl[m[0]:m[1]], start: m[0], end: m[1]}
		code, group := checkVariable(v.text)
		if code != 0 {
			problems = append(problems, Problem{Code: code, Variable: v.text})
		}
		if v.text == "%w+" {
			problems = append(problems, Problem{Code: WarnWordsPlus, Variable: v.text})
		}
		v.group = group
		vars = append(vars, v)
	}

	for i, v := range vars {
		gapBefore, gapAfter := tpl[:v.start], tpl[v.end:]
		if i > 0 {
			gapBefore = tpl[vars[i-1].end:v.start]
		}
		if i < len(vars)-1 {
			gapAfter = tpl[v.end:vars[i+1].start]
		}

		if i > 0 && !between(gapBefore) {
			problems = append(problems, Problem{Code: ErrAdjacent, Variable: vars[i-1].text + gapBefore + v.text})
			continue
		}
		if isWordRune(keptRuneBefore(gapBefore)) || isWordRune(keptRuneAfter(gapAfter)) {
			problems = append(problems, Problem{Code: WarnGlued, Variable: v.text})
		}
		if i > 0 && v.group && vars[i-1].group && !hasWordRune(gapBefore) {
			problems = append(problems, Problem{Code: WarnGroupsInRow, Variable: vars[i-1].text + gapBefore + v.text})
		}
	}
	return problems
}

// checkVariable - özgaruvçi Памятка dagi şakllardan birimi; group -
// guruhli (bir neçta söz/son).
func checkVariable(v string) (code Code, group bool) {
	if v[1] == 'D' || v[1] == 'W' {
		return ErrUnknownVariable, false
	}
	switch {
	case len(v) == 2:
		return 0, false
	case v[2:] == "+":
		return 0, true
	}

	m := rangeVariable.FindStringSubmatch(v)
	if m == nil || m[0] != v {
		return ErrUnknownVariable, false
	}
	n, err := strconv.Atoi(m[2])
	switch {
	case err != nil || n < 1:
		return ErrUnknownVariable, false
	case m[1] == "w" && (n == 1 || n > maxWordsRange), n > maxRange:
		return ErrRange, n > 1
	}
	return 0, n > 1
}

// between - ikki özgaruvçi orasidagi matn ularni ajratadimi: probel yoki
// harf/raqam bor (faqat öçadigan belgilar - ajratmaydi).
func between(s string) bool {
	for _, r := range s {
		if isWordRune(r) || unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

func hasWordRune(s string) bool {
	for _, r := range s {
		if isWordRune(r) {
			return true
		}
	}
	return false
}

// keptRuneBefore - s oxiridan öçmaydigan (CleanMessage da qoladigan) birinçi
// belgi: harf/raqam, probel uçun ' ', yöq bölsa 0.
func keptRuneBefore(s string) rune {
	for len(s) > 0 {
		r, size := utf8.DecodeLastRuneInString(s)
		if kept := keptRune(r); kept != 0 {
			return kept
		}
		s = s[:len(s)-size]
	}
	return 0
}

func keptRuneAfter(s string) rune {
	for _, r := range s {
		if kept := keptRune(r); kept != 0 {
			return kept
		}
	}
	return 0
}

func keptRune(r rune) rune {
	switch {
	case isWordRune(r):
		return r
	case unicode.IsSpace(r):
		return ' '
	}
	return 0
}

package ucell

// Qoidalar manbai - Ucell "Памятка по сбору шаблонов" (ru/uz, smsdocs/ucell):
//   - %w - harf, raqam va/yoki maxsus belgilarning uzluksiz töplami;
//   - %d - raqam va/yoki maxsus belgilarning uzluksiz töplami;
//   - %w+, %d+ - probel (bir yoki bir neçta) bilan ajratilgan sözlar/sonlar;
//   - %w{1,n}, %d{1,n} - şunday 1..n ta söz/son;
//   - shablon yuklanganda undan hamma tiniş belgilari va boşi/oxiridagi
//     ortiqça probellar kesiladi;
//   - SMS boşida yoki oxirida ortiqça probel bölsa - shablonga mos EMAS.
//
// Şundan: shablon ham, SMS ham bir xil tozalanadi (CleanMessage) - tiniş va
// maxsus belgilar öçadi, faqat harf, raqam va probel qoladi. Shunda %d -
// raqamlar, %w - harf/raqamlar, shablondagi oddiy matn esa SMS dagi bilan
// tiniş belgilarisiz solişturiladi.

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// CleanMessage - matnni shablonga solişturiş uçun tozalaydi:
//   - HTML entity lar oçiladi (&amp; -> &);
//   - har qanday böşliq belgisi (probel, \n, \r, \t, NBSP, ...) - söz ajratuvçi;
//   - harf (istalgan alifbo: ö ş ğ ç, ё ў қ ғ ҳ ham) va raqamdan boşqa hamma
//     belgi (tiniş va maxsus belgilar, emoji, ʻ ʼ kabi modifikator harflar)
//     öçadi, ular sözni bölmaydi: "o'zbek", "oʻzbek" -> "ozbek";
//   - sözlar orasida bitta probel, boşida va oxirida probel yöq.
func CleanMessage(message string) string {
	message = html.UnescapeString(message)

	var b strings.Builder
	b.Grow(len(message))
	space := false
	for _, r := range message {
		switch {
		case isWordRune(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		case unicode.IsSpace(r):
			space = true
		}
	}
	return b.String()
}

// isWordRune - tozalangan matnda qoladigan belgi: harf yoki raqam. ʻ ʼ
// (Lm - modifikator harflar) apostrof örnida yoziladi - tiniş belgisi kabi
// öçadi, aks holda "oʻzbek" va "o'zbek" har xil bölib qoladi.
func isWordRune(r rune) bool {
	return (unicode.IsLetter(r) && !unicode.Is(unicode.Lm, r)) || unicode.IsNumber(r)
}

// IsMatch - message shablon regexiga (CreateRegexp) mosmi. Boşida yoki
// oxirida böşliq belgisi bor SMS mos emas (Памятка, "Примечание" 2).
func IsMatch(r *regexp.Regexp, message string) bool {
	if hasEdgeSpace(message) {
		return false
	}
	return r.MatchString(CleanMessage(message))
}

func hasEdgeSpace(s string) bool {
	return strings.TrimFunc(s, unicode.IsSpace) != s
}

// CleanTemplate - shablonni CleanMessage qoidasi bilan tozalaydi, lekin
// %d, %d+, %d{1,n}, %w, %w+, %w{1,n} (n 1..100) larni saqlab, ularni
// %d{1,1}, %d{1,0}, %d{1,n} (w uçun ham) körinişiga keltiradi; qolgan
// matn regexp.QuoteMeta bilan ekranlanadi.
func CleanTemplate(tpl string) string {
	cleanTpl := CleanMessage(tplToKeys.Replace(tpl))
	return tplFromKeys.Replace(regexp.QuoteMeta(cleanTpl))
}

// maxRange - %d{1,n}, %w{1,n} da n ning eng kattasi (kattasi özgaruvçi
// emas, matn bölib qoladi - Check xato beradi).
const maxRange = 100

// tplToKeys, tplFromKeys - CleanTemplate almaştiriş jadvallari, bir marta
// quriladi. Kalit - CleanMessage dan özgarmay ötadigan [a-z0-9] satr,
// prefiksi jarayon boşida tanlanadi: shablon matnida uçramaydi.
var tplToKeys, tplFromKeys = newTemplateReplacers(fmt.Sprintf("ucelltpl%d", time.Now().UnixNano()))

func newTemplateReplacers(prefix string) (toKeys, fromKeys *strings.Replacer) {
	var oldnew, newold []string
	add := func(old, key, pattern string) {
		oldnew = append(oldnew, old, prefix+key)
		newold = append(newold, prefix+key, pattern)
	}

	// uzuni avval: "%d{1,10}" "%d{1,1}" dan, "%d{1,1}" "%d" dan oldin
	for i := maxRange; i >= 1; i-- {
		add(fmt.Sprintf("%%w{1,%d}", i), fmt.Sprintf("range%dw", i), fmt.Sprintf("%%w{1,%d}", i))
		add(fmt.Sprintf("%%d{1,%d}", i), fmt.Sprintf("range%dd", i), fmt.Sprintf("%%d{1,%d}", i))
	}

	add("%w+", "plusw", "%w{1,0}")
	add("%d+", "plusd", "%d{1,0}")
	add("%w", "w", "%w{1,1}")
	add("%d", "d", "%d{1,1}")

	return strings.NewReplacer(oldnew...), strings.NewReplacer(newold...)
}

// Regex CleanMessage dan ötgan matnga qöllanadi: unda faqat harf, raqam va
// sözlar orasida bitta probel bor. Şuning uçun söz (%w) - probelgaça hamma
// narsa: [\p{L}\p{N}]+ bilan bir xil, lekin kompilyatsiyasi ancha arzon.
const (
	patternWord  = `[^ ]+`
	patternDigit = `[0-9]+`
)

var regexReplaces = strings.NewReplacer(
	"%d{1,1}", patternDigit,
	"%d{1,0}", patternDigit+"( "+patternDigit+")*",
	"%w{1,1}", patternWord,
	"%w{1,0}", patternWord+"( "+patternWord+")*",
)

// rangeVariable - %d{1,n}, %w{1,n} (n >= 2; {1,1} va {1,0} regexReplaces da).
var rangeVariable = regexp.MustCompile(`%([dw])\{1,([0-9]+)\}`)

// replaceRanges - %d{1,n}, %w{1,n} ni regexga almaştiradi. Undan keyin
// probelsiz suffiks kelsa (%d{1,3}som), u oxirgi söz/sondan probel bilan
// ajratiladi: "1 2 3 som" (yopişgan prefiks esa birinçi sözga yopişadi).
func replaceRanges(tpl string) string {
	var b strings.Builder
	last := 0
	for _, m := range rangeVariable.FindAllStringSubmatchIndex(tpl, -1) {
		b.WriteString(tpl[last:m[0]])
		pattern := patternDigit
		if tpl[m[2]] == 'w' {
			pattern = patternWord
		}
		n, _ := strconv.Atoi(tpl[m[4]:m[5]])
		fmt.Fprintf(&b, "%s( %s){0,%d}", pattern, pattern, n-1)
		if m[1] < len(tpl) && tpl[m[1]] != ' ' {
			b.WriteByte(' ')
		}
		last = m[1]
	}
	b.WriteString(tpl[last:])
	return b.String()
}

// CreateRegexp - shablondan regex (katta-kiçik harf farqsiz). U
// CleanMessage dan ötgan matnga qöllanadi - IsMatch şuni qiladi.
func CreateRegexp(tpl string) *regexp.Regexp {
	tpl = replaceRanges(regexReplaces.Replace(CleanTemplate(tpl)))
	return regexp.MustCompile("(?i)^" + tpl + "$")
}

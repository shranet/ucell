package ucell

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
)

// v1.0.2 (legacy v2 işlatadigan versiya) - yangisi Памятка ga moslangan
// joylardan tashqari bir xil ekanini tekşiriş uçun, özgarişsiz nusxa.
var (
	v102WhiteSpace     = regexp.MustCompile(`\p{Z}+`)
	v102NonLatinCyr    = regexp.MustCompile(`[^a-zA-Zа-яА-Я0-9 ]+`)
	v102SpaceReplacer  = strings.NewReplacer("\n", " ", "\r", " ")
	v102RegexReplaces  = strings.NewReplacer("%d{1,1}", "[0-9]+", "%d{1,0}", "[0-9]+( [0-9]+)*", "%w{1,1}", "[a-zа-я0-9]+", "%w{1,0}", "[a-zа-я0-9]+( [a-zа-я0-9]+)*")
	v102WithSuffix     = regexp.MustCompile("%[dw]{1,([0-9]+)}[^ ]")
	v102Others         = regexp.MustCompile("%[dw]{1,([0-9]+)}")
	v102CompatibleRune = regexp.MustCompile(`^[a-zA-Zа-яА-Я0-9 \n\r\p{P}\p{S}]*$`)
)

func cleanMessageV102(message string) string {
	message = html.UnescapeString(message)
	message = v102SpaceReplacer.Replace(message)
	message = v102NonLatinCyr.ReplaceAllString(message, "")
	return strings.Trim(v102WhiteSpace.ReplaceAllString(message, " "), " ")
}

func cleanTemplateV102(tpl string) string {
	prefix := fmt.Sprintf("ucelltpl%d", time.Now().UnixMilli())
	var oldnew, newold []string
	add := func(old, key, pattern string) {
		oldnew = append(oldnew, old, prefix+key)
		newold = append(newold, prefix+key, pattern)
	}
	for i := 100; i >= 2; i-- {
		add(fmt.Sprintf("%%w{1,%d}", i), fmt.Sprintf("range%dw", i), fmt.Sprintf("%%w{1,%d}", i))
		add(fmt.Sprintf("%%d{1,%d}", i), fmt.Sprintf("range%dd", i), fmt.Sprintf("%%d{1,%d}", i))
	}
	add("%w+", "plusw", "%w{1,0}")
	add("%d+", "plusd", "%d{1,0}")
	add("%w", "w", "%w{1,1}")
	add("%d", "d", "%d{1,1}")
	cleanTpl := cleanMessageV102(strings.NewReplacer(oldnew...).Replace(tpl))
	return strings.NewReplacer(newold...).Replace(regexp.QuoteMeta(cleanTpl))
}

func createRegexpV102(tpl string) *regexp.Regexp {
	replace := func(addSpace bool) func(v string) string {
		return func(v string) string {
			n := strings.Split(v, ",")[1]
			suffix := ""
			if addSpace {
				suffix = " " + string(v[len(v)-1])
				n = n[:len(n)-2]
			} else {
				n = n[:len(n)-1]
			}
			nn, _ := strconv.Atoi(n)
			if v[1] == 'w' {
				return fmt.Sprintf("[a-zа-я0-9]+( [a-zа-я0-9]+){0,%d}", nn-1) + suffix
			}
			return fmt.Sprintf("[0-9]+( [0-9]+){0,%d}", nn-1) + suffix
		}
	}
	tpl = v102RegexReplaces.Replace(cleanTemplateV102(tpl))
	tpl = v102WithSuffix.ReplaceAllStringFunc(tpl, replace(true))
	tpl = v102Others.ReplaceAllStringFunc(tpl, replace(false))
	return regexp.MustCompile("(?i)^" + tpl + "$")
}

// v102Compatible - s da Памятка ga moslab özgartirilgan joylar yöq: harflar
// faqat lotin/kirill (ё siz), böşliq - faqat probel, \n, \r (tab, NBSP -
// v1.0.2 da öçadi, sözlarni qöşib yuboradi), %d{1,1}/%w{1,1} (v1.0.2 da buziladi) va kirillça
// suffiksli oraliq (v1.0.2 da bayt böyiça kesiladi) yöq.
func v102Compatible(s string) bool {
	u := html.UnescapeString(s)
	for _, r := range u {
		if r == 'ё' || r == 'Ё' || unicode.Is(unicode.Lm, r) {
			return false
		}
	}
	return v102CompatibleRune.MatchString(u) && !strings.Contains(u, "{1,1}") && !regexp.MustCompile(`\}[^\x00-\x7f]`).MatchString(u)
}

var paritySeeds = []string{
	"", "%", "%d", "%w", "%d+", "%w+", "%d{1,0}", "%d{1,2}", "%w{1,100}", "%w{1,101}",
	"%d{2,5}", "%D", "%W+", "salom%ddunyo", "salom%d+dunyo", "salom%d{1,3}dunyo", "%d{1,3}%d{1,2}",
	"Kod: %d. &amp; &#37;d %%d", "  a\n\rb  %w  ", "{1,5} %d{1,5 %w{,3}",
	"Hurmatli mijoz! Sizning %w+ raqamli buyurtmangiz %d{1,3} som. Kod: %d. Tel: %d+",
}

func checkParity(t *testing.T, tpl, msg string) {
	t.Helper()
	if !v102Compatible(tpl) || slices.ContainsFunc(Check(tpl), func(p Problem) bool { return p.Code == ErrAdjacent }) {
		return // yonma-yon özgaruvçilar: v1.0.2 da regex buziladi, Check rad etadi
	}
	if got, want := CleanTemplate(tpl), cleanTemplateV102(tpl); got != want {
		t.Fatalf("CleanTemplate(%q) = %q, v1.0.2: %q", tpl, got, want)
	}
	if !v102Compatible(msg) || hasEdgeSpace(msg) {
		return
	}
	if got, want := CleanMessage(msg), cleanMessageV102(msg); got != want {
		t.Fatalf("CleanMessage(%q) = %q, v1.0.2: %q", msg, got, want)
	}
	if got, want := IsMatch(CreateRegexp(tpl), msg), createRegexpV102(tpl).MatchString(cleanMessageV102(msg)); got != want {
		t.Fatalf("shablon %q, SMS %q: %v, v1.0.2: %v", tpl, msg, got, want)
	}
}

// tests/ dagi hamma shablon va SMS (ok, no), çegaraviy holatlar: Памятка
// ga moslangan joylardan tashqari v1.0.2 bilan bir xil.
func TestParityV102(t *testing.T) {
	for _, tds := range testsData {
		for _, td := range tds {
			checkParity(t, td.Tpl, td.Ok)
			checkParity(t, td.Tpl, td.No)
		}
	}
	for _, tpl := range paritySeeds {
		for _, msg := range paritySeeds {
			checkParity(t, tpl, msg)
		}
	}
}

func FuzzParityV102(f *testing.F) {
	for _, tpl := range paritySeeds {
		f.Add(tpl, "salom 12 dunyo")
	}
	f.Fuzz(checkParity)
}

const benchTemplate = "Hurmatli mijoz! Sizning %w+ raqamli buyurtmangiz %d{1,3} som. Kod: %d. Tel: %d+"

func BenchmarkCreateRegexp(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		CreateRegexp(benchTemplate)
	}
}

func BenchmarkCleanMessage(b *testing.B) {
	m := "Hurmatli mijoz! Sizning AB12 raqamli buyurtmangiz 150 000 som. Kod: 1234. Tel: 998 90 123 45 67"
	b.ReportAllocs()
	for b.Loop() {
		CleanMessage(m)
	}
}

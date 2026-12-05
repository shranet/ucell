package ucell

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// Yangi kod Памятка ga moslangan joylardan tashqari v1.0.2 (helpers_legacy.go)
// bilan bir xil ekanini tekşiradi.

var v102CompatibleRune = regexp.MustCompile(`^[a-zA-Zа-яА-Я0-9 \n\r\p{P}\p{S}]*$`)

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
	if got, want := CleanTemplate(tpl), CleanTemplateLegacy(tpl); got != want {
		t.Fatalf("CleanTemplate(%q) = %q, v1.0.2: %q", tpl, got, want)
	}
	if !v102Compatible(msg) || hasEdgeSpace(msg) {
		return
	}
	if got, want := CleanMessage(msg), CleanMessageLegacy(msg); got != want {
		t.Fatalf("CleanMessage(%q) = %q, v1.0.2: %q", msg, got, want)
	}
	if got, want := IsMatch(CreateRegexp(tpl), msg), CreateRegexpLegacy(tpl).MatchString(CleanMessageLegacy(msg)); got != want {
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

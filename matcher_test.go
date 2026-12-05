package ucell

import (
	"math/rand"
	"os"
	"regexp"
	"runtime"
	"testing"
	"time"
)

// regexMatch - etalon: memdb dagi kabi, id tartibida birinçi mos shablon.
func regexMatch(res []*regexp.Regexp, ids []int64, message string) (int64, bool) {
	for i, r := range res {
		if IsMatch(r, message) {
			return ids[i], true
		}
	}
	return 0, false
}

func checkMatcher(t *testing.T, tpls []string, msg string) {
	t.Helper()
	var mts []MatcherTemplate
	var res []*regexp.Regexp
	var ids []int64
	for i, tpl := range tpls {
		mts = append(mts, MatcherTemplate{ID: int64(i + 1), UserID: 1, Text: tpl})
		res = append(res, CreateRegexp(tpl))
		ids = append(ids, int64(i+1))
	}
	gotID, got := NewMatcher(mts).Match(1, msg)
	wantID, want := regexMatch(res, ids, msg)
	if got != want || gotID != wantID {
		t.Fatalf("shablonlar %q, SMS %q: Matcher %d %v, regex %d %v", tpls, msg, gotID, got, wantID, want)
	}
}

// tests/ dagi har fayl - bitta mijoz, uning hamma ok/no SMS lari.
func TestMatcherParityCorpus(t *testing.T) {
	for _, tds := range testsData {
		var mts []MatcherTemplate
		var res []*regexp.Regexp
		var ids []int64
		for i, td := range tds {
			mts = append(mts, MatcherTemplate{ID: int64(i + 1), UserID: 7, Text: td.Tpl})
			res = append(res, td.r)
			ids = append(ids, int64(i+1))
		}
		m := NewMatcher(mts)
		for _, td := range tds {
			for _, msg := range []string{td.Ok, td.No} {
				gotID, got := m.Match(7, msg)
				wantID, want := regexMatch(res, ids, msg)
				if got != want || gotID != wantID {
					t.Fatalf("SMS %q: Matcher %d %v, regex %d %v", msg, gotID, got, wantID, want)
				}
			}
		}
	}
	for _, tpl := range paritySeeds {
		for _, msg := range paritySeeds {
			checkMatcher(t, []string{tpl}, msg)
		}
	}
}

func FuzzMatcherParity(f *testing.F) {
	for _, tpl := range paritySeeds {
		f.Add(tpl, "Kod %d", "salom 12 dunyo")
	}
	f.Add("KOD %w", "kod %d", "Kod 12")
	f.Add("salom%d{1,3}dunyo", "x %w+ y", "salom1 2 dunyo")
	for _, tpl := range []string{"&amp%d x", "&#37;d %w", "%d{1,0} a", "%d{1,1000}", "%d{1,01}", "%d{1,100}x",
		"a%db%dc", "pre%w+suf", "pre%w{1,3}suf", "pre%d+suf z", "%W %D", "Kod %d&nbsp;%w"} {
		f.Add(tpl, "%w %d", "pre1 2 3suf z")
	}
	f.Fuzz(func(t *testing.T, tpl1, tpl2, msg string) {
		checkMatcher(t, []string{tpl1, tpl2}, msg)
	})
}

// UCELL_88K=1 go test -run TestMatcher88k -v . - 88k shablonda regex va
// Matcher: yig'iş vaqti, xotira, SMS tekşiriş tezligi.
func TestMatcher88k(t *testing.T) {
	if os.Getenv("UCELL_88K") == "" {
		t.Skip("UCELL_88K=1")
	}
	var corpus []*testData
	for _, tds := range testsData {
		corpus = append(corpus, tds...)
	}

	// prod: 87 995 shablon, 6 143 mijoz, eng kattasi 1 717, 99% <= 123
	const total = 87995
	sizes := []int{1717}
	for i := 0; i < 60; i++ {
		sizes = append(sizes, 123)
	}
	rnd := rand.New(rand.NewSource(1))
	for left := total - 1717 - 60*123; left > 0; {
		n := 1 + rnd.Intn(25)
		if n > left {
			n = left
		}
		sizes = append(sizes, n)
		left -= n
	}

	type tplRef struct {
		user int32
		td   *testData
	}
	var mts []MatcherTemplate
	var refs []tplRef
	for u, n := range sizes {
		for j := 0; j < n; j++ {
			td := corpus[len(mts)%len(corpus)]
			mts = append(mts, MatcherTemplate{ID: int64(len(mts) + 1), UserID: int32(u + 1), Text: td.Tpl})
			refs = append(refs, tplRef{int32(u + 1), td})
		}
	}
	t.Logf("shablon=%d mijoz=%d", len(mts), len(sizes))

	heap := func() uint64 {
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}

	// regex (hozirgi memdb)
	h0 := heap()
	start := time.Now()
	userRes := map[int32][]*regexp.Regexp{}
	userIDs := map[int32][]int64{}
	for _, mt := range mts {
		userRes[mt.UserID] = append(userRes[mt.UserID], CreateRegexp(mt.Text))
		userIDs[mt.UserID] = append(userIDs[mt.UserID], mt.ID)
	}
	reBuild := time.Since(start)
	reHeap := heap() - h0

	// Matcher
	h0 = heap()
	start = time.Now()
	m := NewMatcher(mts)
	mBuild := time.Since(start)
	mHeap := heap() - h0
	t.Logf("yig'iş:  regex %v, %d MB | Matcher %v, %d MB (lug'at %d söz, DP shablon %d)",
		reBuild.Round(time.Millisecond), reHeap>>20, mBuild.Round(time.Millisecond), mHeap>>20, len(m.dict), len(m.tpls))

	// SMS lar: har shablonning ok va no SMS i, öz mijoziga
	type sms struct {
		user int32
		text string
	}
	var big, all []sms
	for i := 0; i < len(refs); i += 7 {
		r := refs[i]
		for _, text := range []string{r.td.Ok, r.td.No} {
			all = append(all, sms{r.user, text})
			if r.user == 1 {
				big = append(big, sms{r.user, text})
			}
		}
	}
	// faqat mos kelmaydigan (eng yomon holat - hamma nomzod tekşiriladi)
	var bigNo []sms
	for _, s := range big {
		if _, ok := regexMatch(userRes[s.user], userIDs[s.user], s.text); !ok {
			bigNo = append(bigNo, s)
		}
	}

	measure := func(name string, list []sms) {
		mismatch := 0
		for _, s := range list {
			a, aok := m.Match(s.user, s.text)
			b, bok := regexMatch(userRes[s.user], userIDs[s.user], s.text)
			if a != b || aok != bok {
				mismatch++
			}
		}
		start := time.Now()
		for _, s := range list {
			regexMatch(userRes[s.user], userIDs[s.user], s.text)
		}
		re := time.Since(start) / time.Duration(len(list))
		start = time.Now()
		for r := 0; r < 10; r++ {
			for _, s := range list {
				m.Match(s.user, s.text)
			}
		}
		mt := time.Since(start) / time.Duration(10*len(list))
		t.Logf("%-28s SMS=%-6d regex %-10v Matcher %-8v (x%.0f) farq=%d", name, len(list), re.Round(10*time.Nanosecond), mt.Round(10*time.Nanosecond), float64(re)/float64(mt), mismatch)
	}
	allocs := testing.AllocsPerRun(1000, func() { m.Match(all[0].user, all[0].text) })
	t.Logf("Match allokatsiya: %.1f", allocs)
	measure("hamma mijozlar", all)
	measure("1717 shablonli mijoz", big)
	measure("1717, faqat mos kelmaydigan", bigNo)
}

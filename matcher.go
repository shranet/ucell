package ucell

// Matcher - shablonlarni regexsiz, söz darajasida solişturadi. Natija
// IsMatch(CreateRegexp(tpl), sms) bilan bir xil (matcher_test.go: parity
// testlari va fuzz).
//
//   - Shablon bitta ötişda sözlarga bölinadi (parseTemplate): aniq söz
//     (lug'atdagi raqami) yoki %d/%w özgaruvçi (1..max ta söz, yopişgan
//     prefiks/suffiks bilan).
//   - Har mijoz uçun: özgaruvçisiz shablonlar - matn böyiça map; qolganlari
//     mijozda eng kam uçraydigan aniq sözi böyiça guruh.
//   - SMS: tozalanadi, sözlarga bölinadi; nomzodlar id tartibida DP bilan
//     tekşiriladi: har (element, pozitsiya) bir marta - eksponensial emas.
//   - Bitta sözda ikki va undan ortiq özgaruvçi (%d%d, a%db%dc) - regex
//     (prod da yöq).
//
// Katta-kiçik harf (?i) dagi kabi: harf unicode.SimpleFold orbitasining eng
// kiçik belgisiga keltiriladi (K, k, K bir xil).

import (
	"cmp"
	"html"
	"math"
	"math/bits"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// MatcherTemplate - Matcher ga yuklanadigan shablon.
type MatcherTemplate struct {
	ID     int64
	UserID int32
	Text   string
}

const (
	elemLit uint8 = iota
	elemDigit
	elemWord
)

// unbounded - %d+, %w+ (max) va çegarasiz söz soni (maxTok).
const unbounded = math.MaxUint16

// elem - shablon elementi, 8 bayt. Har element kamida 1 söz oladi.
// ref: elemLit - lug'atdagi söz; özgaruvçi - Matcher.glues dagi
// prefiks/suffiks (0 - yopişmagan).
type elem struct {
	kind uint8
	max  uint16
	ref  uint32
}

type glue struct{ prefix, suffix string }

type compiled struct {
	id     int64
	off    uint32 // Matcher.elems dagi boşi
	n      uint16
	minTok uint16
	maxTok uint16
	re     *regexp.Regexp // bitta sözda bir neçta özgaruvçi
}

type userIndex struct {
	exact    map[string]int64   // özgaruvçisiz: tozalangan matn -> eng kiçik id
	byAnchor map[uint32][]int32 // aniq söz -> shablonlar (id tartibida)
	always   []int32            // aniq sözi yöq yoki regex
}

// Matcher - hamma mijozlarning shablonlari. Yaratilgandan keyin faqat
// öqiladi, bir neçta goroutine dan xavfsiz.
type Matcher struct {
	dict  map[string]uint32
	elems []elem
	glues []glue
	tpls  []compiled
	users map[int32]*userIndex
	pool  sync.Pool
}

// NewMatcher - shablonlardan Matcher yasaydi.
func NewMatcher(tpls []MatcherTemplate) *Matcher {
	sorted := slices.Clone(tpls)
	slices.SortFunc(sorted, func(a, b MatcherTemplate) int {
		return cmp.Or(cmp.Compare(a.UserID, b.UserID), cmp.Compare(a.ID, b.ID))
	})

	m := &Matcher{
		dict:  make(map[string]uint32),
		glues: make([]glue, 1),
		users: make(map[int32]*userIndex),
	}
	m.pool.New = func() any { return new(scratch) }

	var p templateParser
	freq := map[uint32]int{}
	for start := 0; start < len(sorted); {
		end := start + 1
		for end < len(sorted) && sorted[end].UserID == sorted[start].UserID {
			end++
		}
		m.addUser(sorted[start:end], &p, freq)
		start = end
	}
	return m
}

// addUser - bitta mijozning shablonlari (id tartibida).
func (m *Matcher) addUser(tpls []MatcherTemplate, p *templateParser, freq map[uint32]int) {
	u := &userIndex{exact: map[string]int64{}, byAnchor: map[uint32][]int32{}}
	m.users[tpls[0].UserID] = u

	first := int32(len(m.tpls))
	for _, t := range tpls {
		if key, exact := m.compile(p, t); exact {
			if _, ok := u.exact[key]; !ok {
				u.exact[key] = t.ID
			}
		}
	}

	// anchor - shablonning shu mijozda eng kam uçraydigan aniq sözi:
	// nomzodlar röyxati qisqa böladi
	clear(freq)
	added := m.tpls[first:]
	for i := range added {
		for _, e := range m.elemsOf(&added[i]) {
			if e.kind == elemLit {
				freq[e.ref]++
			}
		}
	}
	for i := range added {
		anchor, best := uint32(0), 0
		for _, e := range m.elemsOf(&added[i]) {
			if e.kind == elemLit && (anchor == 0 || freq[e.ref] < best) {
				anchor, best = e.ref, freq[e.ref]
			}
		}
		idx := first + int32(i)
		if anchor == 0 {
			u.always = append(u.always, idx)
		} else {
			u.byAnchor[anchor] = append(u.byAnchor[anchor], idx)
		}
	}
}

func (m *Matcher) elemsOf(c *compiled) []elem {
	return m.elems[c.off : c.off+uint32(c.n)]
}

func (m *Matcher) word(s []byte) uint32 {
	if id, ok := m.dict[string(s)]; ok {
		return id
	}
	id := uint32(len(m.dict) + 1)
	m.dict[string(s)] = id
	return id
}

// compile - özgaruvçisiz shablon uçun (key, true); qolganlari m.tpls ga
// qöşiladi.
func (m *Matcher) compile(p *templateParser, t MatcherTemplate) (string, bool) {
	words, ok := p.parse(t.Text)
	if !ok {
		m.tpls = append(m.tpls, compiled{id: t.ID, maxTok: unbounded, re: CreateRegexp(t.Text)})
		return "", false
	}
	if p.vars == 0 {
		return string(p.joined()), true
	}

	c := compiled{id: t.ID, off: uint32(len(m.elems))}
	for _, w := range words {
		if !w.hasVar {
			m.elems = append(m.elems, elem{kind: elemLit, max: 1, ref: m.word(w.prefix)})
			continue
		}
		e := elem{kind: w.kind, max: w.max}
		prefix, suffix := w.prefix, w.suffix
		// %x{1,n} (n >= 2) dan keyingi suffiks - alohida söz (replaceRanges)
		var rest []byte
		if w.max >= 2 && w.max != unbounded && len(suffix) > 0 {
			rest, suffix = suffix, nil
		}
		if len(prefix) > 0 || len(suffix) > 0 {
			e.ref = uint32(len(m.glues))
			m.glues = append(m.glues, glue{prefix: string(prefix), suffix: string(suffix)})
		}
		m.elems = append(m.elems, e)
		if rest != nil {
			m.elems = append(m.elems, elem{kind: elemLit, max: 1, ref: m.word(rest)})
		}
	}
	c.n = uint16(uint32(len(m.elems)) - c.off)

	minTok, maxTok := 0, 0
	for _, e := range m.elemsOf(&c) {
		minTok++
		maxTok += int(e.max)
	}
	c.minTok, c.maxTok = uint16(min(minTok, unbounded)), uint16(min(maxTok, unbounded))
	m.tpls = append(m.tpls, c)
	return "", false
}

// tplWord - tozalangan shablon sözi: fold qilingan matn va (bölsa) bitta
// özgaruvçi; özgaruvçigaça - prefix, keyin - suffix.
type tplWord struct {
	prefix, suffix []byte
	hasVar         bool
	kind           uint8
	max            uint16
}

// templateParser - CleanTemplate + özgaruvçilarni ajratiş, bitta ötişda.
// Buferlari qayta işlatiladi (bir goroutine).
type templateParser struct {
	words []tplWord
	vars  int
	space bool
	buf   []byte
}

// parse - shablon sözlari; bitta sözda ikki özgaruvçi bölsa false.
//
// CleanTemplate bilan bir xil qoida: özgaruvçi xom matnda topiladi
// (%w{1,n}, %d{1,n} - n 1..maxRange, nolsiz; %w+, %d+; %w, %d), qolgan
// matn HTML entity lardan oçiladi va CleanMessage qoidasi bilan tozalanadi;
// özgaruvçi harf kabi - yonidagi harflarga yopişadi.
func (p *templateParser) parse(text string) ([]tplWord, bool) {
	p.words, p.vars, p.space = p.words[:0], 0, false
	lit := 0
	for i := 0; i+1 < len(text); {
		if text[i] != '%' || (text[i+1] != 'd' && text[i+1] != 'w') {
			i++
			continue
		}
		p.literal(text[lit:i])
		kind, max, size := parseVariable(text[i:])
		if !p.variable(kind, max) {
			return nil, false
		}
		i += size
		lit = i
	}
	p.literal(text[lit:])
	return p.words, true
}

func parseVariable(s string) (kind uint8, max uint16, size int) {
	kind = elemDigit
	if s[1] == 'w' {
		kind = elemWord
	}
	rest := s[2:]
	if strings.HasPrefix(rest, "+") {
		return kind, unbounded, 3
	}
	if strings.HasPrefix(rest, "{1,") && len(rest) > 3 && rest[3] != '0' {
		n, j := 0, 3
		for j < len(rest) && j < 6 && '0' <= rest[j] && rest[j] <= '9' {
			n = n*10 + int(rest[j]-'0')
			j++
		}
		if j > 3 && j < len(rest) && rest[j] == '}' && n <= maxRange {
			return kind, uint16(n), 2 + j + 1
		}
	}
	return kind, 1, 2
}

func (p *templateParser) literal(s string) {
	if strings.IndexByte(s, '&') >= 0 {
		s = html.UnescapeString(s)
	}
	for _, r := range s {
		switch {
		case isWordRune(r):
			w := p.current()
			if w.hasVar {
				w.suffix = utf8.AppendRune(w.suffix, foldRune(r))
			} else {
				w.prefix = utf8.AppendRune(w.prefix, foldRune(r))
			}
		case unicode.IsSpace(r):
			p.space = true
		}
	}
}

func (p *templateParser) variable(kind uint8, max uint16) bool {
	w := p.current()
	if w.hasVar {
		return false
	}
	w.hasVar, w.kind, w.max = true, kind, max
	p.vars++
	return true
}

// current - joriy söz; oldin böşliq bölgan bölsa yangisi boşlanadi.
func (p *templateParser) current() *tplWord {
	if len(p.words) == 0 || p.space {
		p.space = false
		if len(p.words) < cap(p.words) {
			p.words = p.words[:len(p.words)+1]
			w := &p.words[len(p.words)-1]
			*w = tplWord{prefix: w.prefix[:0], suffix: w.suffix[:0]}
		} else {
			p.words = append(p.words, tplWord{})
		}
	}
	return &p.words[len(p.words)-1]
}

// joined - özgaruvçisiz shablon matni: sözlar bitta probel bilan.
func (p *templateParser) joined() []byte {
	p.buf = p.buf[:0]
	for i, w := range p.words {
		if i > 0 {
			p.buf = append(p.buf, ' ')
		}
		p.buf = append(p.buf, w.prefix...)
	}
	return p.buf
}

// scratch - bitta Match çaqiruvi uçun buferlar.
type scratch struct {
	buf   []byte   // tozalangan, fold qilingan SMS, sözlar orasida bitta probel
	ends  []int    // söz oxiri (buf dagi)
	ids   []uint32 // söz -> lug'at raqami (0 - lug'atda yöq)
	digit []bool   // söz faqat 0-9 dan iborat
	cands []int32
	cur   []uint64
	next  []uint64
}

func (s *scratch) token(i int) []byte {
	start := 0
	if i > 0 {
		start = s.ends[i-1] + 1
	}
	return s.buf[start:s.ends[i]]
}

// Match - mijozning SMS ga mos eng kiçik id li shablonini qaytaradi.
func (m *Matcher) Match(userID int32, message string) (int64, bool) {
	if hasEdgeSpace(message) {
		return 0, false
	}
	u := m.users[userID]
	if u == nil {
		return 0, false
	}

	s := m.pool.Get().(*scratch)
	defer m.pool.Put(s)
	m.tokenize(s, message)

	best := int64(-1)
	if id, ok := u.exact[string(s.buf)]; ok {
		best = id
	}

	s.cands = s.cands[:0]
	for _, id := range s.ids {
		if id != 0 {
			s.cands = append(s.cands, u.byAnchor[id]...)
		}
	}
	s.cands = append(s.cands, u.always...)
	slices.Sort(s.cands)

	n := len(s.ids)
	prev := int32(-1)
	for _, ci := range s.cands {
		if ci == prev {
			continue
		}
		prev = ci
		c := &m.tpls[ci]
		if best >= 0 && c.id >= best {
			break
		}
		if n < int(c.minTok) || (c.maxTok != unbounded && n > int(c.maxTok)) {
			continue
		}
		if m.match(c, s) {
			best = c.id
			break
		}
	}
	if best < 0 {
		return 0, false
	}
	return best, true
}

// tokenize - CleanMessage + fold, bitta ötişda.
func (m *Matcher) tokenize(s *scratch, message string) {
	if strings.IndexByte(message, '&') >= 0 {
		message = html.UnescapeString(message)
	}
	s.buf, s.ends, s.ids, s.digit = s.buf[:0], s.ends[:0], s.ids[:0], s.digit[:0]
	space, digit := false, true
	for i := 0; i < len(message); {
		r, size := rune(message[i]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeRuneInString(message[i:])
		}
		i += size
		if !isWordRuneFast(r) {
			space = space || isSpaceFast(r)
			continue
		}
		if space && len(s.buf) > 0 {
			s.ends = append(s.ends, len(s.buf))
			s.digit = append(s.digit, digit)
			s.buf = append(s.buf, ' ')
			digit = true
		}
		space = false
		digit = digit && '0' <= r && r <= '9'
		s.buf = utf8.AppendRune(s.buf, foldRune(r))
	}
	if len(s.buf) > 0 {
		s.ends = append(s.ends, len(s.buf))
		s.digit = append(s.digit, digit)
	}
	for i := range s.ends {
		s.ids = append(s.ids, m.dict[string(s.token(i))])
	}
}

// match - DP: s.cur - shu elementgaça yetib kelinadigan SMS pozitsiyalari.
func (m *Matcher) match(c *compiled, s *scratch) bool {
	if c.re != nil {
		return c.re.Match(s.buf)
	}
	n := len(s.ids)
	words := (n + 1 + 63) / 64
	s.cur, s.next = resize(s.cur, words), resize(s.next, words)
	s.cur[0] = 1

	for _, e := range m.elemsOf(c) {
		clear(s.next)
		var g glue
		if e.kind != elemLit && e.ref != 0 {
			g = m.glues[e.ref]
		}
		empty := true
		for w, word := range s.cur {
			for word != 0 {
				i := w*64 + bits.TrailingZeros64(word)
				word &= word - 1
				if step(s, e, g, i, n) {
					empty = false
				}
			}
		}
		if empty {
			return false
		}
		s.cur, s.next = s.next, s.cur
	}
	return s.cur[n/64]&(1<<(n%64)) != 0
}

// step - i pozitsiyadan e element yetkazadigan pozitsiyalarni s.next ga
// yozadi; birorta bölsa true.
func step(s *scratch, e elem, g glue, i, n int) bool {
	maxK := min(n-i, int(e.max))
	if maxK <= 0 {
		return false
	}
	switch {
	case e.kind == elemLit:
		if s.ids[i] != e.ref {
			return false
		}
		setBit(s.next, i+1)
		return true

	case e.ref == 0 && e.kind == elemWord: // istalgan 1..maxK söz
		setRange(s.next, i+1, i+maxK)
		return true

	case e.ref == 0: // elemDigit: raqamli sözlar ketma-ketligi
		k := 0
		for k < maxK && s.digit[i+k] {
			k++
		}
		if k == 0 {
			return false
		}
		setRange(s.next, i+1, i+k)
		return true
	}

	// yopişgan: birinçi söz prefix bilan, oxirgisi suffix bilan boşlanadi
	found := false
	for k := 1; k <= maxK; k++ {
		tok := s.token(i + k - 1)
		if k == 1 {
			if tokenOK(tok, e.kind, g.prefix, g.suffix) {
				setBit(s.next, i+1)
				found = true
			}
			if !tokenOK(tok, e.kind, g.prefix, "") {
				break
			}
			continue
		}
		if tokenOK(tok, e.kind, "", g.suffix) {
			setBit(s.next, i+k)
			found = true
		}
		if !s.digit[i+k-1] && e.kind == elemDigit {
			break
		}
	}
	return found
}

// tokenOK - söz prefix + (bös emas özak) + suffix, özak elementning sinfida.
func tokenOK(tok []byte, kind uint8, prefix, suffix string) bool {
	if len(tok) <= len(prefix)+len(suffix) ||
		string(tok[:len(prefix)]) != prefix || string(tok[len(tok)-len(suffix):]) != suffix {
		return false
	}
	if kind == elemDigit {
		for _, b := range tok[len(prefix) : len(tok)-len(suffix)] {
			if b < '0' || b > '9' {
				return false
			}
		}
	}
	return true
}

func setBit(b []uint64, p int) { b[p/64] |= 1 << (p % 64) }

// setRange - lo..hi (ikkalasi ham) bitlari.
func setRange(b []uint64, lo, hi int) {
	for w := lo / 64; w <= hi/64; w++ {
		mask := ^uint64(0)
		if w == lo/64 {
			mask &= ^uint64(0) << (lo % 64)
		}
		if w == hi/64 {
			mask &= ^uint64(0) >> (63 - hi%64)
		}
		b[w] |= mask
	}
}

func resize(b []uint64, n int) []uint64 {
	if cap(b) < n {
		return make([]uint64, n)
	}
	b = b[:n]
	clear(b)
	return b
}

// asciiWord, asciiSpace - isWordRune va unicode.IsSpace ning ASCII uçun
// jadvali (SMS larning köpi ASCII, unicode jadvallari qimmat).
var asciiWord, asciiSpace = func() (word, space [utf8.RuneSelf]bool) {
	for r := range rune(utf8.RuneSelf) {
		word[r], space[r] = isWordRune(r), unicode.IsSpace(r)
	}
	return
}()

func isWordRuneFast(r rune) bool {
	if r < utf8.RuneSelf {
		return asciiWord[r]
	}
	return isWordRune(r)
}

func isSpaceFast(r rune) bool {
	if r < utf8.RuneSelf {
		return asciiSpace[r]
	}
	return unicode.IsSpace(r)
}

// foldRune - harfni SimpleFold orbitasining eng kiçik belgisiga keltiradi:
// (?i) da teng belgilar - bir xil natija.
func foldRune(r rune) rune {
	if r < utf8.RuneSelf {
		if 'a' <= r && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}
	low := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		low = min(low, f)
	}
	return low
}

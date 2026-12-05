package ucell

// v1.0.2 dagi solişturiş, özgarişsiz (faqat nomlarga Legacy qöşilgan).
// Yangi kod (helpers.go) deploydan keyin muammo bersa, qaytariş uçun:
// CleanMessage -> CleanMessageLegacy, CreateRegexp -> CreateRegexpLegacy.
// Farqlari README.md da; parity_test.go ikkalasini solişturadi.

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var whiteSpaceRegexLegacy = regexp.MustCompile(`\p{Z}+`)
var nonLatinCyrillicRegexLegacy = regexp.MustCompile(`[^a-zA-Zа-яА-Я0-9 ]+`)
var spaceReplacerLegacy = strings.NewReplacer(
	"\n", " ",
	"\r", " ",
)

var regexReplacesLegacy = strings.NewReplacer(
	"%d{1,1}", "[0-9]+",
	"%d{1,0}", "[0-9]+( [0-9]+)*",
	"%w{1,1}", "[a-zа-я0-9]+",
	"%w{1,0}", "[a-zа-я0-9]+( [a-zа-я0-9]+)*",
)

var withSuffixLegacy = regexp.MustCompile("%[dw]{1,([0-9]+)}[^ ]")
var othersLegacy = regexp.MustCompile("%[dw]{1,([0-9]+)}")

func CleanMessageLegacy(message string) string {
	message = html.UnescapeString(message)
	message = spaceReplacerLegacy.Replace(message)
	message = nonLatinCyrillicRegexLegacy.ReplaceAllString(message, "")

	return strings.Trim(whiteSpaceRegexLegacy.ReplaceAllString(message, " "), " ")
}

func CleanTemplateLegacy(tpl string) string {
	prefix := fmt.Sprintf("ucelltpl%d", time.Now().UnixMilli())

	tplKey := func(key string) string {
		return prefix + key
	}

	oldnew := []string{}
	newold := []string{}

	addOldNew := func(old, new, pattern string) {
		oldnew = append(oldnew, old)
		oldnew = append(oldnew, new)

		newold = append(newold, new)
		newold = append(newold, pattern)
	}

	for i := 100; i >= 2; i-- {
		addOldNew(fmt.Sprintf("%%w{1,%d}", i), tplKey(fmt.Sprintf("range%dw", i)),
			fmt.Sprintf("%%w{1,%d}", i))
		addOldNew(fmt.Sprintf("%%d{1,%d}", i), tplKey(fmt.Sprintf("range%dd", i)),
			fmt.Sprintf("%%d{1,%d}", i))
	}

	addOldNew("%w+", tplKey("plusw"), "%w{1,0}")
	addOldNew("%d+", tplKey("plusd"), "%d{1,0}")
	addOldNew("%w", tplKey("w"), "%w{1,1}")
	addOldNew("%d", tplKey("d"), "%d{1,1}")

	cleanTpl := CleanMessageLegacy(strings.NewReplacer(oldnew...).Replace(tpl))
	return strings.NewReplacer(newold...).Replace(regexp.QuoteMeta(cleanTpl))
}

func regexReplaceFunctionLegacy(addSpace bool) func(v string) string {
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

func CreateRegexpLegacy(tpl string) *regexp.Regexp {
	tpl = regexReplacesLegacy.Replace(CleanTemplateLegacy(tpl))

	tpl = withSuffixLegacy.ReplaceAllStringFunc(tpl, regexReplaceFunctionLegacy(true))
	tpl = othersLegacy.ReplaceAllStringFunc(tpl, regexReplaceFunctionLegacy(false))

	return regexp.MustCompile("(?i)^" + tpl + "$")
}

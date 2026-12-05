package ucell

import (
	"slices"
	"testing"
)

// Памятка dagi misollar va qoidalar: shablon - SMS - mosmi.
func TestMatchRules(t *testing.T) {
	for _, c := range []struct {
		name, tpl, msg string
		want           bool
	}{
		// Памятка misollari
		{"ru misol", "Поступление %d р карта %d остаток %d р", "Поступление 100 р карта *1234 остаток 15 р", true},
		{"otp uz", "Forest mobile ilovasiga kirish uchun kod %d.", "Forest mobile ilovasiga kirish uchun kod 482910.", true},
		{"otp ru", "Код для входа в мобильное приложение Forest: %d.", "Код для входа в мобильное приложение Forest: 482910.", true},
		{"testbank S", "%w raqamli kartangizdan kredit bo'yicha to'lovni amalga oshirish uchun Testbank ilovasidagi tasdiqlash kodi - %w. USHBU KODNI HECH KIMGA AYTMANG.",
			"8600***1234 raqamli kartangizdan kredit bo'yicha to'lovni amalga oshirish uchun Testbank ilovasidagi tasdiqlash kodi - 482910. USHBU KODNI HECH KIMGA AYTMANG.", true},
		{"testbank S <#>", "<#> Testbank kod podtverjdeniya oplati: %w NIKOMU NE PEREDAVAYTE KOD! Ego prosyat tol'ko moshenniki. %w",
			"<#> Testbank kod podtverjdeniya oplati: 4829 NIKOMU NE PEREDAVAYTE KOD! Ego prosyat tol'ko moshenniki. FA+9qCX9VSu", true},
		{"testbank T", "Pogashenie kredita ID %w Testbank %d{1,4} Kredit ID %w summa %d{1,8} UZS USPESHNO",
			"Pogashenie kredita ID 77812 Testbank 12.05.2024 14:30 Kredit ID 77812 summa 1 250 000 UZS USPESHNO", true},
		{"testbank uz ‘", "Kreditni to‘lash ID %w Testbank %d{1,4} Kredit ID %w summa %d{1,8} UZS MUVAFFAQIYATLI",
			"Kreditni to'lash ID 77812 Testbank 12.05.2024 Kredit ID 77812 summa 1 250 000 UZS MUVAFFAQIYATLI", true},
		{"tinkoff", "%d %d, Карта: %d, выдача наличных, %w+, сумма %d %w, остаток %d %w",
			"12.05 14:30, Карта: *1234, выдача наличных, ATM Тинькофф Москва, сумма 5000 RUB, остаток 15000 RUB", true},
		{"ozon", "Код доступа %d", "Код доступа 1234", true},

		// %d - raqam va maxsus belgilar, harf emas
		{"%d harf", "Kod %d", "Kod 12a4", false},
		{"%d sana", "Sana %d", "Sana 12.05.2024", true},
		{"%d faqat belgi", "Kod %d tayyor", "Kod - tayyor", false}, // "-" öçadi, son qolmaydi
		// %w - harf, raqam, belgi; istalgan alifbo
		{"%w havola", "Batafsil: %w", "Batafsil: https://bank.uz/a?b=1", true},
		{"%w özbek", "Salom %w", "Salom Ğayrat", true},
		{"%w ikki söz", "Salom %w", "Salom Ali Vali", false},
		// %d{1,n}, %w{1,n}
		{"%d{1,3} 3", "Tel %d{1,3}", "Tel 90 123 45", true},
		{"%d{1,3} 4", "Tel %d{1,3}", "Tel 90 123 45 67", false},
		{"%w{1,2} 2", "Ism %w{1,2} xush", "Ism Ali Vali xush", true},
		{"%w{1,2} 3", "Ism %w{1,2} xush", "Ism Ali Vali G'ani xush", false},
		{"%d{1,1}", "Kod %d{1,1}", "Kod 1234", true},
		// %w+, %d+
		{"%w+", "Sabab: %w+. Uzr", "Sabab: server ishlamayapti. Uzr", true},
		{"%d+", "Kartalar %d+ bloklandi", "Kartalar 1234 5678 9012 bloklandi", true},

		// tiniş belgilari va probellar
		{"tiniş yöq", "Kod: %d.", "Kod 1234", true},
		{"ortiqça tiniş", "Kod %d", "Kod: 1234!!!", true},
		{"ichki ortiqça probel", "Kod %d tayyor", "Kod   1234 \n tayyor", true},
		{"tab - probel", "Kod %d tayyor", "Kod\t1234\ttayyor", true},
		{"boşida probel", "Kod %d", " Kod 1234", false},
		{"oxirida probel", "Kod %d", "Kod 1234 ", false},
		{"oxirida \\n", "Kod %d", "Kod 1234\n", false},
		{"shablon çeti probel", "  Kod %d  ", "Kod 1234", true},
		{"katta-kiçik harf", "KOD %d", "kod 1234", true},

		// harflar: istalgan alifbo saqlanadi, apostroflar öçadi
		{"ö ş", "Şartnoma %d imzolandi", "Şartnoma 15 imzolandi", true},
		{"ş ≠ s", "Şartnoma %d imzolandi", "Sartnoma 15 imzolandi", false},
		{"ё ≠ е", "Ёлка %d", "Елка 5", false},
		{"ў қ", "Тўлов қабул қилинди %d", "Тўлов қабул қилинди 5000", true},
		{"o' = oʻ = o‘", "oʻzbek tili %d", "o'zbek tili 5", true},
		{"o‘ = o'", "o‘zbek %d", "oʻzbek 5", true},
		{"html entity", "A &amp; B %d", "A & B 5", true},
		{"böş", "Kod %d", "", false},
	} {
		if got := IsMatch(CreateRegexp(c.tpl), c.msg); got != c.want {
			t.Errorf("%s: shablon %q, SMS %q: %v, kutilgan %v", c.name, c.tpl, c.msg, got, c.want)
		}
	}
}

// Yopişgan prefiks/suffiks (Памятка tavsiya qilmaydi, legacy shablonlarda bor).
func TestMatchGlued(t *testing.T) {
	for _, c := range []struct {
		tpl, msg string
		want     bool
	}{
		{"salom%ddunyo", "salom123dunyo", true},
		{"salom%ddunyo", "salom 123 dunyo", false},
		{"salom%d+dunyo", "salom123 456dunyo", true},
		{"salom%d{1,3}dunyo", "salom123 456 dunyo", true},
		{"jami %d{1,3}сўм", "jami 1 250 сўм", true},
		{"jami %w{1,2}руб", "jami bir ming руб", true},
	} {
		if got := IsMatch(CreateRegexp(c.tpl), c.msg); got != c.want {
			t.Errorf("shablon %q, SMS %q: %v, kutilgan %v", c.tpl, c.msg, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	type p = Problem
	for _, c := range []struct {
		tpl  string
		want []Problem
	}{
		{"Kod %d", nil},
		{"Forest mobile ilovasiga kirish uchun kod %d.", nil},
		{"Pogashenie kredita ID %w Testbank %d{1,4} Kredit ID %w summa %d{1,8} UZS USPESHNO", nil},
		{"Kod (%d), summa: %d{1,3}.", nil},
		{"Sana %d{1,1}", nil},
		{"Ism %w{1,20}", nil},
		{"50% chegirma %d", nil},

		{"", []Problem{{Code: ErrEmpty}}},
		{"!!! ...", []Problem{{Code: ErrEmpty}}},
		{"Kod %D", []Problem{{ErrUnknownVariable, "%D"}}},
		{"Kod %W+", []Problem{{ErrUnknownVariable, "%W+"}}},
		{"Kod %d{2,5}", []Problem{{ErrUnknownVariable, "%d{2,5}"}}},
		{"Kod %d{1,0}", []Problem{{ErrUnknownVariable, "%d{1,0}"}}},
		{"Kod %d{1,", []Problem{{ErrUnknownVariable, "%d{1,"}}},
		{"Kod %w{,3}", []Problem{{ErrUnknownVariable, "%w{,3}"}}},
		{"Ism %w{1,1}", []Problem{{ErrRange, "%w{1,1}"}}},
		{"Ism %w{1,21}", []Problem{{ErrRange, "%w{1,21}"}}},
		{"Tel %d{1,101}", []Problem{{ErrRange, "%d{1,101}"}}},
		{"Kod %d%d", []Problem{{ErrAdjacent, "%d%d"}}},
		{"Kod %d.%w", []Problem{{ErrAdjacent, "%d.%w"}}},

		{"salom%d dunyo", []Problem{{WarnGlued, "%d"}}},
		{"salom %ddunyo", []Problem{{WarnGlued, "%d"}}},
		{"Kod %d tayyor %w+", []Problem{{WarnWordsPlus, "%w+"}}},
		{"Sabab %w+ %d+", []Problem{{WarnWordsPlus, "%w+"}, {WarnGroupsInRow, "%w+ %d+"}}},
		{"Sana %d{1,3}, %w{1,2}", []Problem{{WarnGroupsInRow, "%d{1,3}, %w{1,2}"}}},
		{"Sana %d{1,3} va %w{1,2}", nil},
	} {
		if got := Check(c.tpl); !slices.Equal(got, c.want) {
			t.Errorf("Check(%q) = %v, kutilgan %v", c.tpl, got, c.want)
		}
	}
	if !ErrRange.IsError() || WarnGlued.IsError() || ErrAdjacent.String() != "adjacent" {
		t.Error("Code.IsError/String")
	}
}

// Check xatosiz qabul qilgan shablonning regexi ham panic siz yasaladi.
func FuzzCheck(f *testing.F) {
	for _, tpl := range paritySeeds {
		f.Add(tpl)
	}
	f.Fuzz(func(t *testing.T, tpl string) {
		_ = Check(tpl)
		_ = CreateRegexp(tpl)
	})
}

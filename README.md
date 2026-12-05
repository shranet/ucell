# ucell

SMS matnini operator (Ucell) shablonlariga solişturiş kutubxonasi. Qoidalar
manbai - Ucell "Памятка по сбору шаблонов" (ru/uz).

## Özgaruvçilar

| Özgaruvçi | Ma'nosi |
|---|---|
| `%d` | raqam va/yoki maxsus belgilarning uzluksiz töplami (`1234`, `*1234`, `12.05.2024`) |
| `%d+` | probel bilan ajratilgan sonlar ketma-ketligi |
| `%d{1,n}` | 1..n ta son (n ≤ 100) |
| `%w` | harf, raqam va/yoki maxsus belgilarning uzluksiz töplami (`Ali`, `RU-436`, havola) |
| `%w+` | probel bilan ajratilgan sözlar ketma-ketligi (Памятка: asossiz işlatilmasin) |
| `%w{1,n}` | 1..n ta söz (n ≤ 20; `%w{1,1}` - mumkin emas) |

Özgaruvçidan oldin va keyin probel qöyiladi (Памятка 11, 12-band).

## Solişturiş

- Shablon ham, SMS ham bir xil tozalanadi (`CleanMessage`): HTML entity lar
  oçiladi, tiniş va maxsus belgilar (`ʻ ʼ ‘` apostroflar ham) öçadi, har
  qanday böşliq (`\n`, `\t`, NBSP) - söz ajratuvçi, ortiqça probellar
  qisqaradi. Harflar istalgan alifboda qoladi (`ö ş ğ ç`, `ё ў қ ғ ҳ`).
- Katta-kiçik harf farq qilmaydi.
- **SMS boşida yoki oxirida böşliq bölsa - shablonga mos emas** (Памятка,
  "Примечание" 2). Buni `IsMatch` tekşiradi.

```go
r := ucell.CreateRegexp("Код для входа в приложение Forest: %d.")
ucell.IsMatch(r, "Код для входа в приложение Forest: 482910.") // true
ucell.IsMatch(r, "Код для входа в приложение Forest: 482910. ") // false - oxirida probel
```

## Shablonni tekşiriş

`Check(tpl)` - Памятка ga zid joylar:

- xato (`Code.IsError`), shablon qabul qilinmaydi: `ErrEmpty`,
  `ErrUnknownVariable` (`%D`, `%d{2,5}`, ...), `ErrRange` (`%w{1,1}`,
  `%w{1,21}`), `ErrAdjacent` (`%d%d`);
- ogohlantiriş, moderator hal qiladi: `WarnGlued` (`salom%d`),
  `WarnWordsPlus` (`%w+`), `WarnGroupsInRow` (`%w+ %d+`).

## v1.0.2 dan farqi

- Qoidalar Памятка ga moslandi: boşqa alifbo harflari (`ö ş ё ў ...`)
  öçmaydi; tab va NBSP - böşliq; boşida/oxirida böşliqli SMS mos emas;
  `%d{1,1}` işlaydi; kirillça suffiksli oraliq (`%d{1,3}сўм`) buzilmaydi.
  Qolgan hamma holatda natija v1.0.2 bilan bir xil (`parity_test.go`, fuzz).
- v1.0.2 kodi özgarişsiz `helpers_legacy.go` da: deploydan keyin muammo
  bölsa, `CleanMessage` -> `CleanMessageLegacy`, `CreateRegexp` ->
  `CreateRegexpLegacy` bilan qaytariladi.
- `UcellTemplate` (daraxt) izohga olindi: orqaga qaytiş tufayli
  eksponensial vaqt oladi.
- `CreateRegexp` ~8 marta tez (105 → 13 µs), `CleanMessage` ~6 marta.

```
go test -race ./...
go test -run=^$ -fuzz=FuzzParityV102 -fuzztime=60s .
go test -run=^$ -bench . -benchmem .
```

package core

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Catalog is what the apps render. Its JSON shape is the same data.json the web prototype reads.
type Catalog struct {
	// Version changes when the catalog gains data an unchanged set of files would not show (see CatalogVersion).
	Version     int        `json:"version"`
	PriceDate   string     `json:"priceDate"`
	GeneratedAt string     `json:"generatedAt"`
	Stores      []Store    `json:"stores"`
	Skipped     []string   `json:"skipped"`
	Areas       []Area     `json:"areas"`
	Categories  []Category `json:"categories"`
	// Each product: [code, name, category, weighted (1 = price per kg), prices in agorot per store (null = not sold),
	// matched names per store (fresh items only, else null), image code (barcode to look a photo up by, or null),
	// metadata (ProductMeta, or null)]
	Products [][]any  `json:"products"`
	Images   []string `json:"imageSources"` // URL templates tried in order; {code} is replaced
	// Promos[i] are store i's promotions (see Promo), referring to packaged product codes. Older
	// catalogs and consumers that ignore the field keep working with shelf prices.
	Promos [][]Promo `json:"promos"`
	// PromoNotes[i] are store i's promotions with conditions that aren't priced (see PromoNote).
	PromoNotes [][]PromoNote `json:"promoNotes,omitempty"`
	PromoStats []PromoStats  `json:"promoStats,omitempty"`
}

type Store struct {
	ID        string   `json:"id"` // chain:store_id
	Chain     string   `json:"chain"`
	Branch    string   `json:"branch"`
	Address   string   `json:"address"`
	Lat       *float64 `json:"lat"`
	Lon       *float64 `json:"lon"`
	Approx    bool     `json:"approx"`
	File      string   `json:"file,omitempty"`      // the published file these prices came from
	FileTime  string   `json:"fileTime,omitempty"`  // its timestamp, YYYYMMDDhhmm
	PromoFile string   `json:"promoFile,omitempty"` // the PromoFull file the promos came from, if any
	// Which per-product signals this branch's file supports (ProductMeta.Stale and .Chg).
	HasSold bool `json:"hasSold,omitempty"`
	HasChg  bool `json:"hasChg,omitempty"`
}

// CatalogVersion is written to Catalog.Version. A stored catalog with an older version is rebuilt
// from the files already downloaded, instead of being served as "unchanged".
const CatalogVersion = 6

type Area struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// wb is a word boundary that understands Hebrew (RE2's \b is ASCII-only).
const wb = `(?:$|[^\p{L}\p{N}])`

func rx(s string) *regexp.Regexp {
	if s == "" {
		return nil
	}
	return regexp.MustCompile("(?i)" + strings.ReplaceAll(s, `\b`, wb))
}

type rule struct {
	key      string
	inc, exc *regexp.Regexp
}

func (r rule) match(name string) bool {
	return r.inc.MatchString(name) && (r.exc == nil || !r.exc.MatchString(name))
}

// FreshRule matches a canonical fresh item (chain-specific codes) by name, priced per kg.
type FreshRule struct {
	ID, Label, Category string
	inc, exc            *regexp.Regexp
	Min, Max            float64 // sane ₪/kg range; outside it is a data error or a different product
}

func fresh(id, label, cat, inc, exc string, lo, hi float64) FreshRule {
	return FreshRule{ID: id, Label: label, Category: cat, inc: rx(inc), exc: rx(exc), Min: lo, Max: hi}
}

var FreshRules = []FreshRule{
	fresh("f-tomato", "עגבניות", "produce", `^עגבני(ה|ות)\b`, `שרי|מגי|אורגנ|תמר|מיובש|גבינ`, 3, 25),
	fresh("f-cucumber", "מלפפונים", "produce", `^מלפפו(ן|נים)\b`, `אורגנ|בייבי|מלח|חומץ`, 2, 20),
	fresh("f-potato", "תפוחי אדמה לבנים", "produce", `^(תפו"?א|תפוחי? אדמה)`, `אדום|ירושלמי|כסביה|אורגנ|בורקס|סלט|אפוי|פלחי|כיסונ|לאפיה|קטן|גורמה|פרימיום|פרמיום`, 2, 15),
	fresh("f-sweetpotato", "בטטה", "produce", `^בטטה`, `סלט|פלחי`, 3, 20),
	fresh("f-onion", "בצל יבש", "produce", `^בצל( יבש)?\b`, `אדום|אורגנ|ירוק|מטוגן`, 2, 15),
	fresh("f-carrot", "גזר", "produce", `^גזר`, `אורגנ|מארז|גמדי|מגורד`, 2, 12),
	fresh("f-redpepper", "פלפל אדום", "produce", `^פלפל אדום`, `אורגנ|קלוי|ממולא`, 4, 30),
	fresh("f-zucchini", "קישואים", "produce", `^קישוא`, `אורגנ|עגול|צהוב`, 3, 25),
	fresh("f-eggplant", "חצילים", "produce", `^חציל`, `בלאדי|בלדי|סלט`, 3, 20),
	fresh("f-cabbage", "כרוב לבן", "produce", `^כרוב לבן`, `כשר|אורגנ|ממולא|מהדרין|רמי לוי|חסלט|יבולי|קטיף`, 2, 12),
	fresh("f-lemon", "לימון", "produce", `^לימון\b`, `ליים|אורגנ`, 3, 20),
	fresh("f-banana", "בננה", "produce", `^בננ`, `אורגנ|שריר`, 4, 20),
	fresh("f-avocado", "אבוקדו", "produce", `^אבוקדו`, `רשת|קרטונ|מארז|סלט`, 5, 30),
	fresh("f-orange", "תפוזים", "produce", `^תפוז(ים)?( ברשת)?$`, ``, 3, 15),
	fresh("f-clementine", "קלמנטינות", "produce", `^קלמנטינ`, ``, 3, 15),
	fresh("f-apple", "תפוח עץ (הזן הזול בסניף)", "produce", `^תפוח עץ`, `אורגנ|סטורי|ברשת`, 5, 25),
	fresh("f-grapes", "ענבים ירוקים", "produce", `^ענב(ים)? (ירוק|לבן)`, `אורגנ`, 10, 45),
	fresh("f-chickenbreast", "חזה עוף טרי", "meat", `^(חזה|פילה) עוף`, `קפוא|שלם|חצוי|פרוס|"יש"|מעושן|מתובל`, 25, 70),
	fresh("f-schnitzel", "שניצל עוף טרי", "meat", `^שניצל(ון)? עוף`, `קפוא|שניצלוני|מתובל|פרימיום|בוטיק`, 30, 70),
	fresh("f-thighs", "כרעיים עוף טריות", "meat", `^כרעיים( עוף)?`, `קפוא|מתובל|מעושנ|בשום|איטלקי|בלי עור|מקוצב|"יש"`, 15, 50),
	fresh("f-drumsticks", "שוקיים עוף טריות", "meat", `^שוקיים( עוף)?`, `קפוא|הודו|בלי עור|"יש"`, 15, 55),
	fresh("f-groundbeef", "בשר בקר טחון טרי", "meat", `(בקר טחון|בשר( בקר)? טחון|טחון בקר|בשר טחון)`, `קפוא|עגל|הודו|עוף|צלעות`, 45, 110),
}

var CategoryNames = []Category{
	{"produce", "פירות וירקות"}, {"meat", "בשר, עוף ודגים"}, {"dairy", "חלב, גבינות וביצים"}, {"bakery", "לחם ומאפים"},
	{"drinks", "משקאות"}, {"snacks", "חטיפים ומתוקים"}, {"pantry", "מזווה"}, {"frozen", "קפואים"},
	{"cleaning", "ניקיון ובית"}, {"care", "טיפוח ותינוקות"}, {"pets", "חיות מחמד"}, {"other", "שונות"},
}

// categoryRules: ordered, first match wins. A key can repeat: an early narrow rule claims items
// that a later broad rule would grab ("שוקולד חלב" is a snack, not dairy).
var categoryRules = []rule{
	{"produce", rx(`^(עגבני|מלפפו(ן|נים)|פלפל |חסה|כרוב|גזר|בצל|שום |תפוח עץ|בננ|אבוקדו|לימו(ן|נים)|תפוז|קלמנטינ|ענב|אגס|פטריות|נבטים|עשבי|פטרוזיליה|כוסברה|שמיר|נענע|סלק|קישוא|חציל|בטטה|תות|אוכמניות|מארז אוכמניות|מלו(ן|נים)|אבטיח|עגבניות שרי)`),
		// processed forms of the same words belong elsewhere
		rx(`קפוא|מוקפא|מטוגן|מרוסק|שימור|משומר|רסק|שחור|טחון|גרוס|מיובש|כבוש|חמוצ|במלח|בחומץ|מסטיק|סוכרי|גומי|טעם|ממרח|ריבת|ריבה|מיץ|משקה|סירופ|רוטב|אבקת|תבלין|קלוי|שוקולד|יוגורט|מעדן|גלידה|ארטיק`)},
	{"pets", rx(`כלב|חתול|גורים|דוגלי|ויסקס|פריסקיז|פדיגרי|בונזו|חול ל`), nil},
	{"frozen", rx(`קפוא|מוקפא|גלידה|ארטיק|שלגון|בצק עלים|קרפלך|רביולי|כיסונ`), nil},
	{"pantry", rx(`^מרק|אבקת מרק|ציר |^רוטב|^תערובת|^סירופ|תמצית|אצות|קוקטייל פירות|אננס|אפרס`), nil},
	{"snacks", rx(`שוקולד|חטיף|במבה|ביסלי|ופל`), nil},
	{"dairy", rx(`יוגורט|^גבינ`), nil},
	{"cleaning", rx(`רצפות|קוטל|לילי |גלילים|מרכך `), rx(`מרכך ל?שיער|מרכך נגד`)},
	{"care", rx(`תח\.ספיגה|תחתוני ספיגה|חיתול|האגיס|פמפרס|טיטולים|קרפרי|תחבושת|טמפון|מטרנה|סימילאק|תמ"ל|שמפו|מרכך שיער|דאודורנט|משחת שיניים|מברשת שיניים|ג'ל רחצה|תחליב|גילוח|סכיני|קולגייט|אוראל|ניוואה|דאב |הד אנד|פינוק|מרכך ל?שיער|מרכך נגד|דאו |שפתון|שעווה|אולוויז|משחת|מרידול|אל תוש|קרם (ידיים|גוף|פנים|הגנה)|סבון (ידיים|גוף|נוזלי)|משייף|מסיר איפור|מי פה|צמר גפן|קיסמי`), nil},
	{"cleaning", rx(`אקונומיקה|כביסה|מרכך כביסה|מדיח|ספוג|מגבונ|נייר טואלט|מגבות? נייר|סופר מגבת|שקיות|נייר אפיה|נייר כסף|רדיד|מטהר|מסיר|ניקוי|נוזל כלים|פרסיל|אריאל|סנו|פיניש|טישו|ממחטות|סבון כלים|אשפ|כוסות|צלחות|מזלגות|כפיות|מפיות|מטלית|גפרורים|ניקול|פיירי|XPO|נ\.רצפה|רצפות|סוללות|נרות|קיסמים|תבניות? אלומיניום|כלים חד`), nil},
	{"meat", rx(`עוף|בקר|הודו|כבש|שניצל|נקניק|קבב|המבורגר|פסטרמה|סלמי|טונה|סרדינ|סלמון|דג |דגי|אמנון|לוקוס|נסיכת|הרינג|שרימפס|בשר|קציצות|מעדנות`), rx(`כבשים`)},
	{"dairy", rx(`חלב|גבינ|^גב\.|^ג\.|יוגורט|יופלה|מעדן|^לבן |לבנה|קוטג|שמנת|חמאה|ביצים|ביצה|דנונ|אקטימל|מילקי|פודינג|צפתית|בולגרית|מוצרלה|פטה|ריקוטה|קפיר|פרמזן|פרמזנו|פקורינו|גאודה|עמק|נעם|גלבוע|קממבר|ברי |צ'דר|אמנטל|מסקרפונה|יטבתה|תנובה|שטראוס|דני |גו |כבשים`), nil},
	{"bakery", rx(`לחם|לחמני|פיתה|פיתות|בגט|חלה|חלות|טורטיה|מאפה|עוגה|עוגת|עוגיות|רוגלך|קרואסון|בורקס|מצה|קרקר|פריכיות|לחמית|בייגל|כעכים|ביסקוויט|וופל|טוסט`), nil},
	{"drinks", rx(`מים |^מים|סודה|קולה|ספרייט|פאנטה|סבן אפ|מיץ|נקטר|משקה|^תה |חליטת|ליפטון|ויסוצקי|קפה|נס קפה|נספרסו|יין|בירה|וודקה|וויסקי|ליקר|ערק|פריגת|ספרינג|שוופס|אנרגיה|רד בול|נביעות|עין גדי|קפסול|שרדונה|קברנה|מרלו|סוביניון|רוזה|מוסקטו|למברוסקו|גולדסטאר|קרלסברג|הייניקן|סמוזי|פיוז טי|נסטי`), nil},
	{"snacks", rx(`במבה|ביסלי|תפוצ|דוריטוס|ציפס|צ'יפס|חטיף|שוקולד|ש\.מריר|ש\.חלב|סוכרי|מסטיק|קליק|פסק זמן|מקופלת|קינדר|בונבונ|קרמבו|ממתק|גומי|לוטוס|אגוזי|פיצוח|גרעינ|שקדים|בוטנים|פופקורן|דגני|קורנפלקס|גרנולה|פיטנס|כריות|חלבה|ממרח|מנטוס|טוסו|מרציפן|בייגלה|גמייקה|סלים|ליציס|קינוח|מקדמיה|קשיו|פיסטוק|צימוק|פירות יבשים|תמרים|אגוז|טופי|מרשמלו|סוכריות|ריבת חלב|נוטלה|אפרופו|תפוציפס|צ'יטוס|פרינגלס`), nil},
	{"pantry", rx(`אורז|פסטה|ספגטי|פנה|פתיתים|קמח|סוכר|מלח|שמן|חומץ|קטשופ|מיונז|חרדל|טחינה|חומוס|שעועית|עדשים|תירס|זיתים|מלפפונים|רסק|שימורי|תבלין|פפריקה|כמון|פלפל שחור|אבקת|שמרים|דבש|ריבה|קוסקוס|בורגול|קינואה|פירורי|אטריות|נודלס|רכז|קוקוס|וניל|סילאן|קנולה|גלטין|אפונ|שקשוקה|לקט|סלט|מטבל|אנשובי|קפרי|רוטב|פסטו|ג'לי|קורנפלור|סודה לשתיה|אבקת אפיה|לימון כבוש|מרוסק|מטוגן|טחון|כבוש|חמוצ|במלח`), nil},
}

func Categorize(name string) string {
	for _, r := range categoryRules {
		if r.match(name) {
			return r.key
		}
	}
	return "other"
}

// StoreData is one store's parsed price file.
type StoreData struct {
	Store  Store
	Items  []Item
	Promos *PromoFile // nil = no promotions file for this store
}

// outliers marks the prices more than 4x off what the others say, which are almost always unit or
// typing errors. It takes three witnesses to overrule one: first a chain's own branches, then the
// chains, one vote each. Two prices that disagree are both kept, since either could be the wrong one.
func outliers(prices []float64, chainOf []string) map[int]bool {
	bad := map[int]bool{}
	off := func(p, med float64) bool { return p < med/4 || p > med*4 }
	byChain := map[string][]int{}
	for i, p := range prices {
		if !math.IsNaN(p) {
			byChain[chainOf[i]] = append(byChain[chainOf[i]], i)
		}
	}
	var votes []float64
	for _, idx := range byChain {
		own := make([]float64, len(idx))
		for k, i := range idx {
			own[k] = prices[i]
		}
		med := median(own)
		if len(idx) >= 3 {
			for _, i := range idx {
				if off(prices[i], med) {
					bad[i] = true
				}
			}
		}
		votes = append(votes, med)
	}
	if len(votes) >= 3 {
		med := median(votes)
		for i, p := range prices {
			if !math.IsNaN(p) && off(p, med) {
				bad[i] = true
			}
		}
	}
	return bad
}

// RamiLevyChain is the chain key whose CDN serves product photos by item code.
const RamiLevyChain = "RamiLevi"

// BuildCatalog matches products across stores.
//   - Packaged goods: same barcode in at least minStores stores. A price more than 4x off the product's
//     median is dropped as a unit or data-entry error.
//   - Fresh items: FreshRules, cheapest in-range match per store.
//   - A chain's own items (internal codes shorter than a barcode, and items sold by weight that no fresh
//     rule covers): one product per chain and code, keyed "<chain>:<code>", since those codes mean
//     nothing outside the chain. Kept when sold in at least one branch: they are what makes a chain's
//     deli, bakery and butcher counter findable.
func BuildCatalog(stores []StoreData, minStores int, chainKeys []string) [][]any {
	n := len(stores)
	type entry struct {
		names  []string
		prices []float64 // NaN = missing
		np     []int     // stores that list it without a price
		meta   metaBuilder
	}
	sigs := make([]StoreSignals, n)
	chainOf := make([]string, n) // one vote per chain, however many of its branches are compared
	for i, sd := range stores {
		sigs[i] = Signals(sd)
		if i < len(chainKeys) && chainKeys[i] != "" {
			chainOf[i] = chainKeys[i]
		} else if sd.Store.Chain != "" {
			chainOf[i] = sd.Store.Chain
		} else {
			chainOf[i] = "#" + strconv.Itoa(i)
		}
	}
	byCode := map[string]*entry{}
	local := map[string]bool{} // keys of chain-own items
	for i, sd := range stores {
		for _, it := range sd.Items {
			key := it.Code
			if len(it.Code) < 7 || it.Weighted {
				// a chain's own item; weighed produce also feeds the fresh rules below, which compare
				// across chains, but every weighed row stays findable as its chain's product too
				code := it.Code
				if code == "" {
					code = "n:" + it.Name // no code at all: the name is all there is
				}
				key = chainOf[i] + ":" + code
				local[key] = it.Weighted
			}
			e := byCode[key]
			if e == nil {
				e = &entry{prices: make([]float64, n)}
				for k := range e.prices {
					e.prices[k] = math.NaN()
				}
				byCode[key] = e
			}
			if it.NoPrice {
				if math.IsNaN(e.prices[i]) && !slices.Contains(e.np, i) {
					e.np = append(e.np, i)
					e.names = append(e.names, it.Name)
				}
				continue
			}
			if math.IsNaN(e.prices[i]) {
				e.prices[i] = it.Price
				e.names = append(e.names, it.Name)
				e.meta.add(i, chainOf[i], it, sigs[i])
				e.np = slices.DeleteFunc(e.np, func(x int) bool { return x == i })
			}
		}
	}

	var products [][]any
	for code, e := range byCode {
		var have []float64
		for _, p := range e.prices {
			if !math.IsNaN(p) {
				have = append(have, p)
			}
		}
		need := minStores
		if _, ok := local[code]; ok {
			need = 1
		}
		if len(have) == 0 && len(e.np) > 0 {
			need = 0 // listed only without a price: kept, so it can be found
		}
		if len(have) < need {
			continue
		}
		prices := make([]any, n)
		var odd [][2]int
		if len(have) > 0 {
			bad := outliers(e.prices, chainOf)
			for i, p := range e.prices {
				switch {
				case math.IsNaN(p):
				case bad[i]:
					odd = append(odd, [2]int{i, int(math.Round(p * 100))})
				default:
					prices[i] = int(math.Round(p * 100))
				}
			}
		}
		name := e.names[0]
		for _, s := range e.names {
			if len([]rune(s)) > len([]rune(name)) {
				name = s
			}
		}
		cat := Categorize(name)
		meta := e.meta.build(cat)
		if meta != nil { // signals of a store whose price was set aside as an outlier mean nothing
			meta.Stale, meta.Chg = keepPriced(meta.Stale, prices), keepPriced(meta.Chg, prices)
		}
		if len(e.np) > 0 || len(odd) > 0 {
			if meta == nil {
				meta = &ProductMeta{}
			}
			sort.Ints(e.np)
			meta.NP, meta.Odd = e.np, odd
		}
		if meta.empty() {
			meta = nil
		}
		if w, ok := local[code]; ok {
			weighted, img := 0, any(nil)
			if w {
				weighted = 1
			}
			if ch, raw, _ := strings.Cut(code, ":"); ch == RamiLevyChain {
				img = raw
			}
			products = append(products, product(code, name, cat, weighted, prices, nil, img, meta))
			continue
		}
		products = append(products, product(code, name, cat, 0, prices, nil, code, meta))
	}

	for _, fr := range FreshRules {
		prices, picks := make([]any, n), make([]any, n)
		var img any
		var mb metaBuilder
		found := 0
		for i, sd := range stores {
			// The cheapest match the branch is actually selling: a tomato at 3.90 that last sold two
			// months ago is a leftover row, not a price. It is used only when nothing fresher matches.
			var best, bestOld *Item
			for k := range sd.Items {
				it := &sd.Items[k]
				if !it.Weighted || it.Price < fr.Min || it.Price > fr.Max || !fr.inc.MatchString(it.Name) || (fr.exc != nil && fr.exc.MatchString(it.Name)) {
					continue
				}
				if sigs[i].HasSold && daysBetween(sigs[i].Ref, parseStamp(it.Sold)) >= freshStaleDays {
					if bestOld == nil || it.Price < bestOld.Price {
						bestOld = it
					}
					continue
				}
				if best == nil || it.Price < best.Price {
					best = it
				}
			}
			if best == nil {
				best = bestOld
			}
			if best != nil {
				prices[i], picks[i] = int(math.Round(best.Price*100)), best.Name
				mb.dates(i, *best, sigs[i])
				found++
				if img == nil && i < len(chainKeys) && chainKeys[i] == RamiLevyChain && len(best.Code) >= 7 {
					img = best.Code
				}
			}
		}
		if found >= 2 {
			products = append(products, product(fr.ID, fr.Label, fr.Category, 1, prices, picks, img, mb.build(fr.Category)))
		}
	}

	count := func(p []any) int {
		c := 0
		for _, v := range p[4].([]any) {
			if v != nil {
				c++
			}
		}
		return c
	}
	sort.SliceStable(products, func(a, b int) bool {
		// the cross-chain fresh products (they carry per-branch picks) first, then by branch count
		wa, wb := products[a][5] != nil, products[b][5] != nil
		if wa != wb {
			return wa
		}
		ca, cb := count(products[a]), count(products[b])
		if ca != cb {
			return ca > cb
		}
		return products[a][1].(string) < products[b][1].(string)
	})
	return products
}

// freshStaleDays: a fresh item not sold for this long is passed over when a fresher match exists.
const freshStaleDays = 30

// product builds the catalog tuple; the metadata slot is a JSON null when there is none.
func product(code, name, cat string, weighted int, prices []any, picks any, img any, meta *ProductMeta) []any {
	var m any
	if !meta.empty() {
		m = meta
	}
	return []any{code, name, cat, weighted, prices, picks, img, m}
}

func keepPriced(xs [][2]int, prices []any) [][2]int {
	out := xs[:0]
	for _, x := range xs {
		if x[0] < len(prices) && prices[x[0]] != nil {
			out = append(out, x)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func UsedCategories(products [][]any) []Category {
	used := map[string]bool{}
	for _, p := range products {
		used[p[2].(string)] = true
	}
	var out []Category
	for _, c := range CategoryNames {
		if used[c.ID] {
			out = append(out, c)
		}
	}
	return out
}

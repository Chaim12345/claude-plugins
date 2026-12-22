package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	core "github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core"
	"github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core/shop"
)

// Every item has a picture. A view's "img" is "icon|code|url":
//   - icon: a drawing of the kind of product, shown while a photo loads and when there is none;
//   - url: the user's own photo, or a photo found by barcode; "" when there is none;
//   - code: the barcode to look up again (Go.findPhoto) if url turns out not to exist; "" when
//     url is final.
func (e *Engine) imgURL(p *shop.Product) string {
	icon := iconOf(p)
	if name := e.st.Photos[p.Code]; name != "" {
		return icon + "||file://" + filepath.Join(e.dir, "photos", name)
	}
	if !e.st.Images || p.Img == "" || len(e.ix.Cat.Images) == 0 {
		return icon + "||"
	}
	if u, known := core.CachedImage(e.dir, p.Img); known {
		return icon + "||" + u
	}
	return icon + "|" + p.Img + "|" + strings.ReplaceAll(e.ix.Cat.Images[0], "{code}", p.Img)
}

var photoClient = &http.Client{Timeout: 15 * time.Second}

// FindPhoto looks further for a barcode whose first photo did not load; "" = none (for now).
func (e *Engine) FindPhoto(code string) string {
	u, _ := core.ResolveImage(context.Background(), photoClient, e.dir, code)
	return u
}

var photoName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}\.jpg$`)

// SetPhoto records the user's own photo of a product: a file the app has written into
// <data dir>/photos. An empty name removes it.
func (e *Engine) SetPhoto(code, name string) {
	if name != "" && !photoName.MatchString(name) {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if old := e.st.Photos[code]; old != "" && old != name {
		os.Remove(filepath.Join(e.dir, "photos", old))
	}
	if name == "" {
		delete(e.st.Photos, code)
	} else {
		if e.st.Photos == nil {
			e.st.Photos = map[string]string{}
		}
		e.st.Photos[code] = name
	}
	e.save()
}

// Icons by the words of a name. In Hebrew the kind of product usually comes first ("שוקולד חלב" is a
// chocolate), so the first word of the name that is known decides. Two words are tried before one.
var icons = func() map[string]string {
	m := map[string]string{}
	add := func(icon string, words ...string) {
		for _, w := range words {
			m[w] = icon
		}
	}
	add("🥔", "תפוח אדמה", "תפוחי אדמה")
	add("🧻", "נייר טואלט", "מגבות נייר", "מגבת נייר")
	add("🧽", "אבקת כביסה", "נוזל כלים", "נוזל רצפות", "מרכך כביסה", "ג'ל כביסה")
	add("🥛", "חלב", "שמנת")
	add("🧀", "גבינה", "גבינת", "גבינות", "קוטג", "קוטג'", "לבנה", "מוצרלה", "פרמזן", "ריקוטה", "צפתית", "בולגרית")
	add("🥣", "יוגורט", "קורנפלקס", "דגנים", "גרנולה", "חומוס", "טחינה", "סלט")
	add("🍮", "מעדן", "מילקי", "פודינג")
	add("🧈", "חמאה", "מרגרינה")
	add("🥚", "ביצים", "ביצה")
	add("🍞", "לחם", "לחמניות", "לחמנית", "לחמנייה", "חלה", "באגט")
	add("🥙", "פיתה", "פיתות", "טורטיה", "טורטיות", "לאפה", "מלאווח", "ג'חנון")
	add("🥐", "קרואסון", "רוגלך")
	add("🍰", "עוגה", "עוגת", "עוגות")
	add("🍪", "עוגיות", "עוגית", "ביסקוויט", "ביסקוויטים")
	add("🧇", "ופל", "וופל", "ופלים", "וופלים")
	add("🍘", "קרקר", "קרקרים", "פריכיות")
	add("🍗", "עוף", "שניצל", "כרעיים", "פרגית", "פרגיות", "הודו", "כנפיים", "שוקיים")
	add("🥩", "בקר", "בשר", "אנטריקוט", "סטייק", "צלי", "אסאדו")
	add("🌭", "נקניק", "נקניקיות", "פסטרמה", "סלמי")
	add("🍔", "קבב", "המבורגר", "קציצות")
	add("🐟", "דג", "דגים", "טונה", "סלמון", "אמנון", "מושט", "בקלה", "סרדינים", "הרינג")
	add("🍚", "אורז", "קוסקוס", "בורגול", "קינואה")
	add("🍝", "פסטה", "ספגטי", "פתיתים", "אטריות", "פנה", "מקרוני", "רביולי", "ניוקי")
	add("🌾", "קמח", "סולת", "שיבולת")
	add("🧂", "מלח", "תבלין", "תיבול", "פפריקה", "כמון", "כורכום")
	add("🥄", "סוכר", "ממתיק", "סוכרזית")
	add("🍶", "שמן", "חומץ")
	add("🥗", "זיתים", "חמוצים", "מלפפון חמוץ", "מלפפונים חמוצים")
	add("🥫", "רוטב", "קטשופ", "מיונז", "חרדל", "שימורי", "שימורים", "רסק", "קונפי")
	add("🍯", "דבש", "סילאן", "ריבה", "ממרח", "חלבה")
	add("🌽", "תירס")
	add("🍲", "מרק", "שקדי")
	add("🍦", "גלידה", "גלידת", "ארטיק", "קרטיב", "שלגון")
	add("🍕", "פיצה")
	add("🥟", "בורקס", "כיסונים")
	add("🍟", "צ'יפס")
	add("🍫", "שוקולד", "טופי", "פרלין")
	add("🍬", "סוכריות", "ממתק", "ממתקים", "מסטיק", "גומי", "מרשמלו")
	add("🥨", "במבה", "ביסלי", "חטיף", "חטיפי", "בייגלה", "אפרופו", "דוריטוס", "תפוצ'יפס")
	add("🍿", "פופקורן")
	add("🥜", "אגוזים", "אגוזי", "שקדים", "בוטנים", "פיסטוק", "קשיו", "גרעינים", "פקאן")
	add("☕", "קפה", "נס", "קפסולות", "אספרסו")
	add("🍵", "תה", "חליטה", "חליטת")
	add("💧", "מים")
	add("🧃", "מיץ", "נקטר", "תרכיז")
	add("🥤", "קולה", "קוקה", "פפסי", "ספרייט", "פאנטה", "סודה", "משקה", "שוופס")
	add("🍷", "יין")
	add("🍺", "בירה")
	add("🥃", "וודקה", "ויסקי", "ארק", "ליקר", "ג'ין", "טקילה")
	add("🍎", "תפוח", "תפוחים")
	add("🍠", "בטטה")
	add("🍅", "עגבניה", "עגבנייה", "עגבניות")
	add("🥒", "מלפפון", "מלפפונים", "קישוא", "קישואים")
	add("🧅", "בצל")
	add("🧄", "שום")
	add("🥕", "גזר")
	add("🌶️", "פלפל")
	add("🍋", "לימון", "לימונים")
	add("🍌", "בננה", "בננות")
	add("🥑", "אבוקדו")
	add("🍆", "חציל", "חצילים")
	add("🍊", "תפוז", "תפוזים", "קלמנטינה", "קלמנטינות", "אשכולית")
	add("🍇", "ענבים", "ענב")
	add("🍉", "אבטיח")
	add("🍈", "מלון")
	add("🍓", "תות", "תותים")
	add("🥬", "חסה", "כרוב", "פטרוזיליה", "כוסברה", "שמיר", "נענע", "תרד", "סלרי")
	add("🥦", "ברוקולי", "כרובית")
	add("🍄", "פטריות")
	add("🍐", "אגס", "אגסים")
	add("🍑", "אפרסק", "אפרסקים", "נקטרינה", "שזיף", "שזיפים", "משמש")
	add("🥝", "קיווי")
	add("🍍", "אננס")
	add("🥭", "מנגו")
	add("🧴", "שמפו", "מרכך", "סבון", "קרם", "תחליב", "דאודורנט", "ג'ל", "מסכה")
	add("🦷", "משחת", "מברשת")
	add("👶", "חיתולים", "חיתולי", "מגבונים")
	add("🍼", "מטרנה", "סימילאק", "נוטרילון", "תמ\"ל")
	add("🩹", "תחבושות", "טמפונים", "פלסטרים")
	add("🧽", "אקונומיקה", "מנקה", "ספוג", "מטלית", "מטליות", "כביסה")
	add("🧻", "טואלט", "ממחטות", "טישו", "מפיות")
	add("🛍️", "שקיות", "שקית", "אשפה")
	add("🕯️", "נר", "נרות")
	add("🔋", "סוללות", "סוללה")
	add("🍽️", "כוסות", "צלחות", "סכו\"ם", "תבניות", "תבנית")
	add("🐶", "כלב", "כלבים")
	add("🐱", "חתול", "חתולים")
	add("🎟️", "קופון")
	add("🧹", "מגב", "מטאטא", "יעה")
	add("🥣", "כריות")
	add("🥬", "סלק")
	add("🌾", "כוסמת", "גריסי", "חיטה", "שומשום")
	add("🥜", "אגוז", "גרעין")
	add("👕", "חולצה", "גרביי", "גרביים", "תחתוני")
	add("👶", "מוצץ", "פמפרס", "האגיס")
	add("🍞", "צנימים")
	add("🍲", "מרקיה")
	add("🌶️", "סחוג", "חריסה")
	add("🥃", "וויסקי", "ברנדי")
	add("🎃", "דלעת")
	add("🍒", "חמוציות", "דובדבנים")
	add("🍫", "קינדר")
	add("🌿", "בזיליקום", "אורגנו", "קינמון", "זעתר")
	add("🥥", "קוקוס")
	add("🌭", "קבנוס")
	add("🥟", "קובה")
	add("🌰", "ערמונים")
	add("🥔", "תפו\"א")
	add("🧀", "טבורוג", "פטה")
	add("🦷", "קולגייט")
	add("🍽️", "קערית", "מפות", "מפת", "קיסמי")
	add("🍗", "פילה עוף", "פילה הודו")
	add("🥩", "פילה בקר", "כתף", "שריר", "אונטריב")
	add("🐟", "פילה")
	add("🦐", "שרימפס", "פירות ים")
	add("🥗", "שעועית", "אפונה", "זית")
	add("🥣", "עדשים", "דגני")
	add("🌾", "אבקת אפיה", "אבקת אפייה")
	add("🍟", "ציפס")
	add("🥫", "מחית")
	add("🍯", "ריבת", "סירופ")
	add("🍞", "פירורי")
	add("🥟", "בצק")
	add("🧀", "גאודה", "אמנטל", "צ'דר")
	add("🥜", "גרעיני", "שקד")
	add("🌴", "תמר", "תמרים")
	add("🍇", "אוכמניות", "פטל")
	add("🍫", "בונבוניירה")
	add("🍪", "עוג")
	add("💧", "מי עדן", "מי עדן מינרלים")
	add("🧴", "דאו", "דאודורנט", "דאב", "תרסיס")
	add("🌸", "מבשם", "בושם")
	add("🧤", "כפפות")
	add("🧽", "נוזל", "סנו")
	add("🍽️", "צלחת", "קערה", "קערות", "כוס", "מגש", "מגשים", "סכין", "סכינים", "מזלגות", "כפות")
	return m
}()

// the icon when no word of the name is known, by category
var categoryIcons = map[string]string{
	"produce": "🥬", "meat": "🥩", "dairy": "🥛", "bakery": "🍞", "drinks": "🥤", "snacks": "🍫",
	"pantry": "🥫", "frozen": "🧊", "cleaning": "🧽", "care": "🧴", "pets": "🐾",
}

// Hebrew words, keeping the marks used inside them ("צ'יפס", `תמ"ל`); digits glued on are dropped.
var hebrewWord = regexp.MustCompile(`[א-ת][א-ת'"]*`)

func iconOf(p *shop.Product) string {
	words := hebrewWord.FindAllString(p.Name, -1)
	for i, w := range words {
		if i+1 < len(words) {
			if icon, ok := icons[w+" "+words[i+1]]; ok {
				return icon
			}
		}
		if icon, ok := icons[w]; ok {
			return icon
		}
	}
	if icon, ok := categoryIcons[p.Cat]; ok {
		return icon
	}
	return "🛒"
}

package il.salzol.go

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.navigation.NavHostController
import il.salzol.go.ui.*
import kotlinx.coroutines.launch

// ---------------------------------------------------------------- helpers

/** Opens Waze, Google Maps or any navigation app at a branch. */
fun navigateTo(ctx: Context, lat: Double, lon: Double, label: String) {
    if (lat == 0.0 && lon == 0.0) return
    val uri = Uri.parse("geo:$lat,$lon?q=$lat,$lon(${Uri.encode(label)})")
    runCatching { ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_VIEW, uri), "ניווט לסניף")) }
}

fun shareText(ctx: Context, text: String, title: String = "שיתוף") {
    if (text.isBlank()) return
    ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text), title))
}

private const val CHANNEL = "prices"

private fun canNotify(ctx: Context) =
    android.os.Build.VERSION.SDK_INT < 33 || ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED

/** Takes the engine's unread notices and posts them. Without the permission nothing is taken, so
 *  they are still there once the user allows notifications (taking marks them read). */
fun takeAndPostNotices(ctx: Context) {
    if (!canNotify(ctx)) return
    val json = runCatching { il.salzol.core.droid.Droid.takeNotices() }.getOrNull() ?: return
    postNotices(ctx, json)
}

/** Posts the engine's notices (watched products that got cheaper). */
fun postNotices(ctx: Context, json: String) {
    val a = runCatching { org.json.JSONArray(json) }.getOrNull() ?: return
    if (a.length() == 0 || !canNotify(ctx)) return
    val nm = ctx.getSystemService(NotificationManager::class.java)
    nm.createNotificationChannel(NotificationChannel(CHANNEL, "ירידות מחיר", NotificationManager.IMPORTANCE_DEFAULT))
    for (k in 0 until a.length()) {
        val n = Notice(a.getJSONObject(k))
        val open = PendingIntent.getActivity(ctx, n.code.hashCode(), Intent(ctx, MainActivity::class.java).putExtra("product", n.code).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        val b = NotificationCompat.Builder(ctx, CHANNEL).setSmallIcon(android.R.drawable.stat_notify_more).setContentTitle(n.title).setContentText(n.body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(n.body)).setContentIntent(open).setAutoCancel(true).build()
        runCatching { NotificationManagerCompat.from(ctx).notify(n.code.hashCode(), b) }
    }
}

// ---------------------------------------------------------------- price changes

@Composable
fun ChangesScreen(nav: NavHostController) {
    val v = engineState { Go.changes() }
    var tab by remember { mutableIntStateOf(0) }
    Column(Modifier.fillMaxSize()) {
        Header(nav, "מחירים שזזו")
        if (v == null) Loading("טוען…") else {
            TabRow(tab, containerColor = P.surface) {
                Tab(tab == 0, { tab = 0 }, text = { Text("הוזלו (${v.down.size})") })
                Tab(tab == 1, { tab = 1 }, text = { Text("התייקרו (${v.up.size})") })
            }
            LazyColumn(contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (v.notices.isNotEmpty() && tab == 0) item {
                    Panel {
                        Text("מה חדש במעקב שלכם", fontWeight = FontWeight.Bold, color = P.ink)
                        v.notices.take(5).forEach { n -> Text("• ${n.title}: ${n.body}", fontSize = 13.sp, color = P.ink, modifier = Modifier.clickable { nav.openProduct(n.code) }) }
                    }
                }
                if (v.total == 0) item { Hint("עוד אין שינויים: הם מופיעים מהעדכון השני של המחירים והלאה (נשמרים 30 יום).") }
                items(if (tab == 0) v.down else v.up) { m ->
                    Row(Modifier.fillMaxWidth().background(P.surface, Round).clickable { nav.openProduct(m.code) }.padding(10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        ProductImage(m.img, 48.dp)
                        Column(Modifier.weight(1f)) {
                            Text(m.name, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis, color = P.ink)
                            Text(m.store + (if (m.mine) " · שלכם" else ""), fontSize = 12.sp, color = P.ink2, maxLines = 1)
                        }
                        Column(horizontalAlignment = Alignment.End) {
                            Text("${m.to} ₪", fontWeight = FontWeight.ExtraBold, color = if (m.pct < 0) P.good else P.bad)
                            Text("${m.from} ₪", fontSize = 12.sp, color = P.ink2, textDecoration = TextDecoration.LineThrough)
                            Text((if (m.pct > 0) "+" else "") + "${m.pct}%", fontSize = 12.sp, color = if (m.pct < 0) P.good else P.bad, fontWeight = FontWeight.Bold)
                        }
                    }
                }
            }
        }
    }
}

// ---------------------------------------------------------------- watch list

@Composable
fun WatchScreen(nav: NavHostController) {
    val l = engineState { Go.watched() }
    val scope = rememberCoroutineScope()
    Column(Modifier.fillMaxSize()) {
        Header(nav, "המעקב שלי")
        if (l == null) Loading("טוען…") else LazyColumn(contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            item { Hint("נודיע כשמוצר שאתם עוקבים אחריו מוזל באחד הסניפים שבהשוואה. להוספה: העין בדף המוצר.") }
            if (l.isEmpty()) item { Hint("עוד לא עוקבים אחרי מוצרים.") }
            items(l, key = { it.code }) { it2 -> ItemRow(it2, { nav.openProduct(it2.code) }) { d -> scope.launch { Go.addQty(it2.code, d); Bus.poke() } } }
        }
    }
}

// ---------------------------------------------------------------- saved lists

@Composable
fun ListsScreen(nav: NavHostController) {
    val l = engineState { Go.lists() }
    val st = engineState { Go.status() }
    val scope = rememberCoroutineScope()
    var name by remember { mutableStateOf("") }
    var confirm by remember { mutableStateOf<Pair<String, () -> Unit>?>(null) } // question to what it does
    confirm?.let { (question, act) ->
        AlertDialog(onDismissRequest = { confirm = null }, title = { Text(question) },
            confirmButton = { TextButton(onClick = { confirm = null; act() }) { Text("כן") } },
            dismissButton = { TextButton(onClick = { confirm = null }) { Text("ביטול") } })
    }
    Column(Modifier.fillMaxSize()) {
        Header(nav, "רשימות שמורות")
        LazyColumn(contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if ((st?.cartCount ?: 0) > 0) item {
                Panel {
                    Text("שמירת הסל הנוכחי (${st?.cartCount} מוצרים)", fontWeight = FontWeight.Bold, color = P.ink)
                    OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth(), singleLine = true, placeholder = { Text("שם, למשל ״קניות שבועיות״") })
                    Button(onClick = { scope.launch { Go.saveList(name); name = ""; Bus.poke() } }, Modifier.fillMaxWidth()) { Text("שמירה") }
                }
            }
            if (l?.isEmpty() == true) item { Hint("עוד אין רשימות. שמרו את הסל כרשימה לשבוע הבא.") }
            items(l ?: emptyList(), key = { it.id }) { x ->
                Panel {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(x.name, fontWeight = FontWeight.Bold, color = P.ink)
                            Text("${x.count} מוצרים · ${x.at}", fontSize = 12.sp, color = P.ink2)
                        }
                        IconButton(onClick = { confirm = "למחוק את ״${x.name}״?" to { scope.launch { Go.deleteList(x.id); Bus.poke() }; Unit } }) { Icon(Icons.Outlined.Delete, "מחיקה", tint = P.ink2) }
                    }
                    if (x.names.isNotEmpty()) Text(x.names.joinToString(" · "), fontSize = 12.5.sp, color = P.ink2, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Button(onClick = {
                            val replace: () -> Unit = { scope.launch { Go.loadList(x.id, false); Bus.poke(); nav.navigate("cart") } }
                            if ((st?.cartCount ?: 0) > 0) confirm = "להחליף את הסל הנוכחי?" to replace else replace()
                        }) { Text("לסל במקום הנוכחי") }
                        OutlinedButton(onClick = { scope.launch { Go.loadList(x.id, true); Bus.poke(); nav.navigate("cart") } }) { Text("להוסיף לסל") }
                    }
                }
            }
        }
    }
}

// ---------------------------------------------------------------- in-store checklist

@Composable
fun ShopScreen(nav: NavHostController, startStore: String) {
    var storeId by remember { mutableStateOf(startStore) }
    val v = engineState(storeId) { Go.shop(storeId) }
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var pick by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxSize()) {
        Header(nav, "יוצאים לקנות")
        if (v == null) Loading("טוען…") else LazyColumn(contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            item {
                Column(Modifier.fillMaxWidth().background(P.brand, Round).padding(14.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(v.store, color = P.brandInk, fontWeight = FontWeight.ExtraBold, fontSize = 18.sp)
                    if (v.address.isNotEmpty()) Text(v.address, color = P.brandInk, fontSize = 13.sp)
                    Text("${v.total} ₪ · סומנו ${v.done} מתוך ${v.of}", color = P.brandInk, fontSize = 15.sp, fontWeight = FontWeight.Bold)
                    LinearProgressIndicator(progress = { if (v.of > 0) v.done.toFloat() / v.of else 0f }, Modifier.fillMaxWidth(), color = P.tag, trackColor = P.brandInk.copy(alpha = 0.3f))
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilledTonalButton(onClick = { navigateTo(ctx, v.lat, v.lon, v.store) }) { Icon(Icons.Outlined.Directions, null); Spacer(Modifier.width(4.dp)); Text("ניווט") }
                        FilledTonalButton(onClick = { pick = true }) { Text("סניף אחר") }
                    }
                }
            }
            if (v.missing.isNotEmpty()) item { Hint("לא נמכר בסניף הזה: " + v.missing.joinToString(", "), P.warn) }
            v.groups.forEach { g ->
                item { Text(g.cat, fontWeight = FontWeight.ExtraBold, color = P.ink2, fontSize = 14.sp) }
                items(g.items, key = { it.code }) { it2 ->
                    Row(Modifier.fillMaxWidth().background(P.surface, Round).clickable { scope.launch { Go.setChecked(it2.code, !it2.checked); Bus.poke() } }.padding(10.dp),
                        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Checkbox(it2.checked, { on -> scope.launch { Go.setChecked(it2.code, on); Bus.poke() } })
                        ProductImage(it2.img, 44.dp)
                        Column(Modifier.weight(1f)) {
                            Text(it2.name, fontWeight = FontWeight.SemiBold, color = if (it2.checked) P.ink2 else P.ink, textDecoration = if (it2.checked) TextDecoration.LineThrough else null, maxLines = 2)
                            Text("× ${fmtQty(it2.qty)}" + (if (it2.deal.isNotEmpty()) " · מבצע ${it2.deal}" else "") + (if (it2.stale) " · אולי לא על המדף" else ""), fontSize = 12.sp, color = P.ink2)
                        }
                        Text("${it2.price} ₪", fontWeight = FontWeight.Bold, color = P.ink)
                    }
                }
            }
        }
    }
    if (pick && v != null) AlertDialog(onDismissRequest = { pick = false }, title = { Text("באיזה סניף?") }, confirmButton = {}, text = {
        LazyColumn { items(v.stores) { s -> TextButton(onClick = { storeId = s.id; pick = false }) { Text(s.label) } } }
    })
}

// ---------------------------------------------------------------- paste a shopping list

@Composable
fun PasteScreen(nav: NavHostController) {
    val scope = rememberCoroutineScope()
    var text by remember { mutableStateOf("") }
    var matches by remember { mutableStateOf<List<ListMatch>>(emptyList()) }
    val chosen = remember { mutableStateMapOf<Int, String>() } // line -> code
    val on = remember { mutableStateMapOf<Int, Boolean>() }
    Column(Modifier.fillMaxSize()) {
        Header(nav, "הדבקת רשימת קניות")
        LazyColumn(contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            item {
                Panel {
                    Hint("שורה לכל מוצר, אפשר עם כמות: ״2 חלב 3%״, ״במבה x3״. נמצא לכל שורה את המוצר הנפוץ ביותר, ותוכלו להחליף.")
                    OutlinedTextField(text, { text = it }, Modifier.fillMaxWidth().heightIn(min = 140.dp), placeholder = { Text("חלב\nלחם אחיד\n2 במבה") })
                    Button(onClick = { scope.launch { matches = Go.parseList(text); chosen.clear(); on.clear(); matches.forEachIndexed { i, m -> if (m.code.isNotEmpty()) { chosen[i] = m.code; on[i] = true } } } },
                        Modifier.fillMaxWidth(), enabled = text.isNotBlank()) { Text("חיפוש המוצרים") }
                }
            }
            itemsIndexed(matches) { i, m ->
                Panel {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(on[i] == true, { on[i] = it }, enabled = m.code.isNotEmpty())
                        if (m.code.isNotEmpty()) ProductImage(m.alts.firstOrNull { it.id == chosen[i] }?.img ?: m.img, 44.dp)
                        Column(Modifier.weight(1f)) {
                            Text("״${m.line}″ × ${fmtQty(m.qty)}", fontSize = 12.5.sp, color = P.ink2)
                            if (m.code.isEmpty()) Text("לא נמצא", color = P.warn, fontWeight = FontWeight.Bold)
                            else {
                                val alt = m.alts.firstOrNull { it.id == chosen[i] }
                                Text(alt?.label ?: "${m.name} · ${m.price} ₪", fontWeight = FontWeight.SemiBold, color = P.ink)
                            }
                        }
                    }
                    if (m.alts.isNotEmpty()) FlowRowCompat {
                        Chip(m.name.take(22), chosen[i] == m.code) { chosen[i] = m.code }
                        m.alts.forEach { a -> Chip(a.label.substringBefore(" · ").take(22), chosen[i] == a.id) { chosen[i] = a.id } }
                    }
                }
            }
            if (matches.any { it.code.isNotEmpty() }) item {
                Button(onClick = {
                    val add = matches.indices.filter { on[it] == true && chosen[it] != null }
                        .groupBy({ chosen[it]!! }, { matches[it].qty }).mapValues { (_, q) -> q.sum() } // two lines for one product add up
                    scope.launch { Go.addMany(add); Bus.poke(); nav.navigate("cart") }
                }, Modifier.fillMaxWidth().height(50.dp)) { Text("הוספה לסל (${matches.indices.count { on[it] == true }})", fontWeight = FontWeight.Bold) }
            }
        }
    }
}

// ---------------------------------------------------------------- analysis

@Composable
fun AnalysisScreen(nav: NavHostController) {
    val a = engineState { Go.analysis() }
    var shown by remember { mutableIntStateOf(25) }
    Column(Modifier.fillMaxSize()) {
        Header(nav, "ניתוח נתונים")
        if (a == null) Loading("מנתח…") else LazyColumn(contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            item {
                Panel {
                    Hint("כל השוואה נעשית בתוך אותו סוג מוצר ולפי מחיר ליחידה, במחיר הזול בסניפים שבחרתם: מותג גבינות נמדד מול גבינות.")
                    Text("סווגו ${"%,d".format(a.done)} מתוך ${"%,d".format(a.total)} מוצרים · ${a.typeCount} סוגים · ${a.brandCount} מותגים", fontSize = 13.sp, color = P.ink)
                    if (a.done < a.total) TextButton(onClick = { nav.navigate("ai") }) { Text("לסיווג שאר המוצרים", color = P.brand) }
                }
            }
            if (a.own.isNotEmpty()) item { BrandPanel("מותג פרטי מול מותגים", "כמה זול המותג של הרשת מהמותגים הארציים מאותו סוג (חציון)", a.own) { if (it.pct >= 0) "זול ב־${it.pct}%" to P.good else "יקר ב־${-it.pct}%" to P.bad } }
            if (a.cheap.isNotEmpty()) item { BrandPanel("מותגים זולים מהרגיל", "מול מוצר טיפוסי מאותו סוג, ממוצע על כל מוצרי המותג", a.cheap) { "${it.pct}%" to P.good } }
            if (a.dear.isNotEmpty()) item { BrandPanel("מותגים יקרים מהרגיל", "כמה יותר משלמים על המותג", a.dear) { "+${it.pct}%" to P.bad } }
            if (a.types.isNotEmpty()) item { SectionHead("הכי זול ליחידה בכל סוג מוצר", "הסוגים הגדולים קודם") }
            items(a.types.take(shown)) { t ->
                Column(Modifier.fillMaxWidth().background(P.surface, Round).clickable { nav.openProduct(t.code) }.padding(12.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Row { Text(t.type, Modifier.weight(1f), fontWeight = FontWeight.ExtraBold, color = P.ink); Text("${t.n} מוצרים · ${t.brands} מותגים", fontSize = 12.sp, color = P.ink2) }
                    Text(t.name, fontSize = 13.5.sp, color = P.ink, maxLines = 2)
                    Text(t.unit + (if (t.savePct > 0) " · ${t.savePct}% מתחת לחציון" else "") + " · חציון ${t.median} ₪", fontSize = 12.5.sp, color = P.good, fontWeight = FontWeight.Bold)
                    Text(t.where, fontSize = 12.sp, color = P.ink2)
                }
            }
            if (a.types.size > shown) item { OutlinedButton(onClick = { shown += 25 }, Modifier.fillMaxWidth()) { Text("עוד סוגים (${a.types.size - shown})") } }
            if (a.done == 0) item { Hint("עוד אין מוצרים מסווגים. הגדירו מפתח AI ואפשרו סיווג.") }
        }
    }
}

@Composable
private fun BrandPanel(title: String, sub: String, rows: List<BrandRow>, value: @Composable (BrandRow) -> Pair<String, androidx.compose.ui.graphics.Color>) {
    Panel {
        SectionHead(title, sub)
        rows.forEach { r ->
            val (t, c) = value(r)
            Row(Modifier.fillMaxWidth()) {
                Text("${r.brand} (${r.n} מוצרים)" + if (r.own && title.startsWith("מותגים")) " · פרטי" else "", Modifier.weight(1f), fontSize = 13.5.sp, color = P.ink, maxLines = 1)
                Text(t, fontWeight = FontWeight.Bold, color = c)
            }
        }
    }
}

// ---------------------------------------------------------------- diagnostic log

@Composable
fun LogScreen(nav: NavHostController) {
    val text = engineState { Go.logText() }
    val ctx = LocalContext.current
    Column(Modifier.fillMaxSize()) {
        Header(nav, "יומן אבחון")
        Row(Modifier.padding(12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = { shareText(ctx, text ?: "", "שליחת היומן") }) { Icon(Icons.Outlined.Share, null); Spacer(Modifier.width(6.dp)); Text("שיתוף") }
        }
        Hint("  מה קרה בעדכוני המחירים, בגילוי סניפים וב־AI. אין כאן מידע אישי מלבד המיקום שבחרתם.")
        LazyColumn(Modifier.fillMaxSize().padding(12.dp).background(P.surface, Round).padding(8.dp)) {
            item {
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Text(text ?: "", fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = P.ink)
                }
            }
        }
    }
}

@Composable
fun CatalogScreen(nav: NavHostController) {
    val v = engineState { Go.catalog() }
    val scope = rememberCoroutineScope()
    var confirmClear by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxSize()) {
        Header(nav, "כלי קטלוג")
        if (v == null) { Loading("טוען…") } else {
            val busy = v.run?.live == true
            LazyColumn(contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                item {
                    Panel {
                        Hint("המחירונים מלאים בשמות משובשים ובאותו מוצר תחת כמה ברקודים. המודל מציע ניקוי ואיחוד; כל שינוי אפשר לאשר או לבטל, והמחירונים עצמם לא משתנים.")
                        if (!v.hasAI) Hint("כדי להשתמש בכלים צריך להפעיל בינה מלאכותית ולהזין מפתח.", P.bad)
                        v.run?.let { r ->
                            if (r.live) Text(runLabel(r.kind) + ": ${r.done}/${r.of}", color = P.brand, fontWeight = FontWeight.Bold)
                            else if (r.err.isNotEmpty()) Hint("נעצר: ${r.err}", P.bad)
                        }
                        Hint("נשארו היום ${v.requestsLeft} בקשות מהמכסה.")
                    }
                }
                item {
                    Panel {
                        Text("ניקוי שמות", fontWeight = FontWeight.Bold, color = P.ink)
                        Hint("${v.names} שמות נוקו · ${"%,d".format(v.nameTodo)} שמות משובשים מחכים לבדיקה (מספרים צמודים למילים, ניקוד, רווחים כפולים).")
                        if (busy) OutlinedButton(onClick = { scope.launch { Go.stopAI() } }) { Text("עצירה") }
                        else Button(onClick = { scope.launch { Go.runNames(); Bus.poke() } }, enabled = v.hasAI && v.nameTodo > 0 && v.requestsLeft > 0) { Text("לנקות שמות") }
                    }
                }
                item {
                    Panel {
                        Text("איחוד כפילויות", fontWeight = FontWeight.Bold, color = P.ink)
                        Hint("${v.links} מוצרים אוחדו · ${v.waiting} ממתינים לאישור · ${"%,d".format(v.linkTodo)} זוגות חשודים לבדיקה (אותו גודל אריזה, אף סניף לא מוכר את שניהם).")
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("לאחד אוטומטית בלי לחכות לאישור", Modifier.weight(1f), color = P.ink)
                            Switch(v.autoLink, { on -> scope.launch { Go.setAutoLink(on); Bus.poke() } })
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            if (!busy) Button(onClick = { scope.launch { Go.runLinks(); Bus.poke() } }, enabled = v.hasAI && v.linkTodo > 0 && v.requestsLeft > 0) { Text("לחפש כפילויות") }
                            if (v.waiting > 0) OutlinedButton(onClick = { scope.launch { Go.approveAllLinks(); Bus.poke() } }) { Text("לאשר הכל (${v.waiting})") }
                        }
                    }
                }
                if (v.rows.isNotEmpty()) item { SectionHead("שינויים של המודל", "${v.rows.size}") }
                items(v.rows, key = { it.kind + it.key }) { r ->
                    Panel {
                        Text(if (r.kind == "link") "איחוד ברקודים" else "שם מנוקה", fontSize = 12.sp, color = P.ink2)
                        Text(r.title, fontWeight = FontWeight.Bold, color = P.ink)
                        Text(if (r.kind == "link") "עם: ${r.before}" else "במחירון: ${r.before}", fontSize = 13.sp, color = P.ink2)
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            when {
                                r.kind == "link" && r.wait -> {
                                    Button(onClick = { scope.launch { Go.reviewLink(r.key, "approve"); Bus.poke() } }) { Text("לאחד") }
                                    OutlinedButton(onClick = { scope.launch { Go.reviewLink(r.key, "reject"); Bus.poke() } }) { Text("לא אותו מוצר") }
                                }
                                r.kind == "link" && r.active -> OutlinedButton(onClick = { scope.launch { Go.reviewLink(r.key, "reject"); Bus.poke() } }) { Text("ביטול האיחוד") }
                                r.kind == "link" -> OutlinedButton(onClick = { scope.launch { Go.reviewLink(r.key, "approve"); Bus.poke() } }) { Text("לאחד שוב") }
                                r.active -> OutlinedButton(onClick = { scope.launch { Go.reviewName(r.key, "undo"); Bus.poke() } }) { Text("לבטל") }
                                else -> OutlinedButton(onClick = { scope.launch { Go.reviewName(r.key, "keep"); Bus.poke() } }) { Text("להחזיר את הניקוי") }
                            }
                        }
                    }
                }
                item {
                    if (confirmClear) Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Button(onClick = { confirmClear = false; scope.launch { Go.clearCuration(); Bus.poke() } }) { Text("כן, למחוק הכל") }
                        OutlinedButton(onClick = { confirmClear = false }) { Text("ביטול") }
                    } else TextButton(onClick = { confirmClear = true }) { Text("איפוס כל הניקויים והאיחודים", color = P.ink2) }
                }
            }
        }
    }
}

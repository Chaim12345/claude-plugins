package il.salzol.go

// The user's own photo of a product: taken with the phone's camera app (no camera permission), made
// small, and kept in the app's files. It wins over any photo found by barcode.

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Matrix
import android.media.ExifInterface
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import il.salzol.go.ui.P
import il.salzol.go.ui.ProductImage
import kotlinx.coroutines.launch
import java.io.File

private const val MAX_SIDE = 640

private fun shot(ctx: Context) = File(File(ctx.cacheDir, "shots").apply { mkdirs() }, "shot.jpg")

/** Shrinks the camera's picture, stands it upright and stores it; returns the file name, or null. */
private fun keep(ctx: Context, from: File): String? {
    val size = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeFile(from.path, size)
    var sample = 1
    while (maxOf(size.outWidth, size.outHeight) / (sample * 2) >= MAX_SIDE) sample *= 2
    val full = BitmapFactory.decodeFile(from.path, BitmapFactory.Options().apply { inSampleSize = sample }) ?: return null
    val turn = when (ExifInterface(from.path).getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)) {
        ExifInterface.ORIENTATION_ROTATE_90 -> 90f
        ExifInterface.ORIENTATION_ROTATE_180 -> 180f
        ExifInterface.ORIENTATION_ROTATE_270 -> 270f
        else -> 0f
    }
    val scale = minOf(1f, MAX_SIDE.toFloat() / maxOf(full.width, full.height))
    val small = Bitmap.createBitmap(full, 0, 0, full.width, full.height, Matrix().apply { postScale(scale, scale); postRotate(turn) }, true)
    // a new name each time, so that no cache shows the old picture
    val name = "p${System.currentTimeMillis()}.jpg"
    val dir = File(ctx.filesDir, "photos").apply { mkdirs() }
    File(dir, name).outputStream().use { small.compress(Bitmap.CompressFormat.JPEG, 85, it) }
    from.delete()
    return name
}

/** The product page's picture, with taking (or removing) an own photo under it. */
@Composable
fun OwnPhoto(p: ProductView) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val camera = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { taken ->
        if (taken) scope.launch {
            val name = Go.io { runCatching { keep(ctx, shot(ctx)) }.getOrNull() }
            if (name != null) { Go.setPhoto(p.code, name); Bus.poke() }
            else Toast.makeText(ctx, "לא הצלחנו לשמור את התמונה", Toast.LENGTH_SHORT).show()
        }
    }
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        ProductImage(p.img, 96.dp)
        // their photos are CC BY-SA: the source is named
        if (p.img.contains("openfoodfacts.org")) Text("תמונה: Open Food Facts", fontSize = 10.sp, color = P.ink2)
        TextButton(onClick = {
            runCatching { camera.launch(FileProvider.getUriForFile(ctx, "${ctx.packageName}.files", shot(ctx))) }
                .onFailure { Toast.makeText(ctx, "אין במכשיר אפליקציית מצלמה", Toast.LENGTH_SHORT).show() }
        }) { Text(if (p.own) "צילום מחדש" else "צילום תמונה", fontSize = 12.sp, color = P.brand) }
        if (p.own) TextButton(onClick = { scope.launch { Go.setPhoto(p.code, ""); Bus.poke() } }) { Text("הסרה", fontSize = 12.sp, color = P.ink2) }
    }
}

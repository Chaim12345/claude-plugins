import java.util.zip.ZipFile

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

// Package only the processors the Go engine was built for: on any other the app installs, then crashes.
val engineAbis: List<String> = file("libs/salzol.aar").takeIf { it.exists() }?.let { aar ->
    ZipFile(aar).use { zip ->
        zip.entries().asSequence().map { it.name }
            .filter { it.startsWith("jni/") && it.endsWith("/libgojni.so") }
            .map { it.split("/")[1] }.toList()
    }
} ?: listOf("arm64-v8a")

// Releases must all be signed with one key, or a phone cannot update the app. The key stays outside
// the repository; without it the build falls back to this machine's debug key.
val releaseKeystore: String? = System.getenv("SALZOL_KEYSTORE")

android {
    namespace = "il.salzol.go"
    compileSdk = 36
    defaultConfig {
        applicationId = "il.salzol.go" // next to the React Native app (il.salzol.app) while both exist
        minSdk = 26
        targetSdk = 36
        versionCode = System.getenv("SALZOL_VERSION_CODE")?.toInt() ?: 2
        versionName = "2.1"
        ndk { abiFilters += engineAbis }
    }
    signingConfigs {
        if (releaseKeystore != null) create("release") {
            storeFile = file(releaseKeystore)
            storePassword = System.getenv("SALZOL_KEYSTORE_PASSWORD")
            keyAlias = "salzol"
            keyPassword = System.getenv("SALZOL_KEYSTORE_PASSWORD")
        }
    }
    buildFeatures { compose = true }
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.getByName(if (releaseKeystore != null) "release" else "debug")
        }
    }
}

dependencies {
    implementation(files("libs/salzol.aar")) // the Go engine: scripts/build-go.sh
    implementation(platform("androidx.compose:compose-bom:2025.01.01"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.activity:activity-compose:1.9.3")
    implementation("androidx.navigation:navigation-compose:2.8.5")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.8.7")
    implementation("androidx.work:work-runtime-ktx:2.10.0")
    implementation("io.coil-kt:coil-compose:2.7.0")
    implementation("com.google.android.gms:play-services-code-scanner:16.1.0")
}

package main

import (
	"context"
	"net"
	"os"
	"satelit-nastroj/soubory"
	"strings"
	"time"
)

// ANDROID_V1 (4. 12. 2026, uživatel: „začneme apk pro android“): E2 Studio pro Android je tento program sestavený pro
// linux/arm64 a linux/arm, přibalený v APK (android/) a spuštěný z aplikace; okno ukazuje WebView. Aplikace nastaví:
//
//	SAT_ANDROID=1, SAT_BEZ_OKNA=1, SAT_AKTUALIZACE="" (exe se neaktualizuje – nové verze přicházejí jako APK),
//	SAT_DNS="1.2.3.4,…" (DNS servery sítě z Androidu – Android nemá /etc/resolv.conf, Go by se ptal 127.0.0.1:53),
//	SAT_PC_KOREN=/storage/emulated/0 (správce souborů ukáže úložiště telefonu místo soukromé složky aplikace),
//	HOME a TMPDIR do složek aplikace.
//
// Kořenové certifikáty: Go pro GOOS=linux složky Androidu nezná (jen GOOS=android, to by chtělo NDK) → SSL_CERT_DIR.
func nastavAndroid() {
	if os.Getenv("SAT_ANDROID") != "1" {
		return
	}
	if os.Getenv("SSL_CERT_DIR") == "" { // Android 14+ má aktualizované certifikáty v apexu, starší v /system
		os.Setenv("SSL_CERT_DIR", "/apex/com.android.conscrypt/cacerts:/system/etc/security/cacerts:/data/misc/keychain/certs-added")
	}
	if k := os.Getenv("SAT_PC_KOREN"); k != "" {
		soubory.KorenPC = k
	}
	servery := []string{}
	for _, s := range strings.Split(os.Getenv("SAT_DNS"), ",") {
		if ip := net.ParseIP(strings.TrimSpace(s)); ip != nil {
			servery = append(servery, net.JoinHostPort(ip.String(), "53"))
		}
	}
	servery = append(servery, "1.1.1.1:53", "8.8.8.8:53") // záloha, když síť žádný neohlásí
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, sit, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: 4 * time.Second}
		var posl error
		for _, s := range servery {
			c, err := d.DialContext(ctx, sit, s)
			if err == nil {
				return c, nil
			}
			posl = err
		}
		return nil, posl
	}}
}

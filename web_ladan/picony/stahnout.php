<?php
// E2 Studio – podepsané stahování velikostí piconů a jmen kanálů pro OSCam (oscam.srvid z ../download, 28. 11. 2026). Balíky *.ipk ve složce nejdou stáhnout přímo
// (.htaccess), vydá je jen tento skript s platným podpisem z programu: HMAC-SHA256(klíč, "<soubor>|<čas>"), čas ±15 min.
// Limity: 20 stažení za den z jedné IP, jeden podpis nejvýš 3× (opakování po přerušení). Log v _soukrome/log/.
declare(strict_types=1);

const PLATNOST = 900;
const DENNE = 20;
const NA_PODPIS = 3;
$priv = __DIR__ . '/_soukrome';

function konec(int $kod, string $txt): void {
    http_response_code($kod);
    header('Content-Type: text/plain; charset=utf-8');
    header('Cache-Control: no-store');
    echo $txt, "\n";
    exit;
}

function zapis(string $priv, string $vysledek, string $f): void {
    @mkdir($priv . '/log', 0700, true);
    $ua = substr(str_replace(["\t", "\n", "\r"], ' ', $_SERVER['HTTP_USER_AGENT'] ?? ''), 0, 120);
    $r = date('Y-m-d H:i:s') . "\t" . ($_SERVER['REMOTE_ADDR'] ?? '?') . "\t$vysledek\t$f\t$ua\n";
    @file_put_contents($priv . '/log/' . date('Y-m') . '.log', $r, FILE_APPEND | LOCK_EX);
}

// počítadlo v souboru (zamčené), vrací novou hodnotu
function pricti(string $soubor): int {
    $h = @fopen($soubor, 'c+');
    if (!$h) return 0;
    flock($h, LOCK_EX);
    $n = (int) stream_get_contents($h) + 1;
    ftruncate($h, 0); rewind($h); fwrite($h, (string) $n);
    flock($h, LOCK_UN); fclose($h);
    return $n;
}

$f = (string) ($_GET['f'] ?? '');
$t = (int) ($_GET['t'] ?? 0);
$k = (string) ($_GET['k'] ?? '');
$s = strtolower((string) ($_GET['s'] ?? ''));

$cesta = $f === 'oscam.srvid' ? dirname(__DIR__) . '/download/oscam.srvid' : __DIR__ . '/' . $f;
if (!($f === 'oscam.srvid' || preg_match('/^enigma2-plugin-picons-srp-full\.[A-Za-z0-9.\-]+_[0-9\-]+_all\.ipk$/', $f)) || !is_file($cesta)) {
    zapis($priv, 'NENI', $f);
    konec(404, 'Soubor není.');
}
$klice = @include $priv . '/klice.php';
if (!is_array($klice) || !isset($klice[$k]) || abs(time() - $t) > PLATNOST || !preg_match('/^[0-9a-f]{64}$/', $s)
    || !hash_equals(hash_hmac('sha256', $f . '|' . $t, hex2bin($klice[$k])), $s)) {
    zapis($priv, 'ODMITNUTO', $f);
    konec(403, 'Odkaz neplatí. Picony stahuj programem E2 Studio: https://ladan.cz/e2studio.exe');
}

// úklid starých počítadel (občas)
@mkdir($priv . '/limity', 0700, true);
if (mt_rand(1, 50) === 1) {
    foreach (glob($priv . '/limity/*') ?: [] as $x) {
        if (filemtime($x) < time() - 2 * 86400) @unlink($x);
    }
}
$ip = $_SERVER['REMOTE_ADDR'] ?? '?';
if (pricti($priv . '/limity/p-' . $s) > NA_PODPIS) {
    zapis($priv, 'PODPIS_ZNOVU', $f);
    konec(403, 'Odkaz už byl použitý. Spusť stahování v programu znovu.');
}
if (pricti($priv . '/limity/d-' . date('Ymd') . '-' . md5($ip)) > DENNE) {
    zapis($priv, 'LIMIT', $f);
    konec(429, 'Z této adresy se dnes stahovalo moc piconů, zkus to zítra.');
}

zapis($priv, 'OK', $f);
@set_time_limit(0);
while (ob_get_level()) ob_end_clean();
header('Content-Type: ' . ($f === 'oscam.srvid' ? 'text/plain; charset=utf-8' : 'application/octet-stream'));
header('Content-Length: ' . filesize($cesta));
header('Content-Disposition: attachment; filename="' . $f . '"');
header('Cache-Control: no-store');
readfile($cesta);

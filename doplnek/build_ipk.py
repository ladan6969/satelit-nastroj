#!/usr/bin/env python3
"""PRIJIMAC_V1: balíčky doplňku E2 Studio pro přijímač (jeden pro každý procesor) + installer.sh
  python3 doplnek/build_ipk.py <složka s e2studio-arm|arm64|mipsle> <výstupní složka> <url složky na webu>
Balíček: /usr/bin/e2studio, /etc/init.d/e2studio, doplněk Extensions/E2Studio. Architecture: all (názvy procesorů se
v image liší) – správný balíček vybere installer.sh podle uname -m."""
import hashlib, io, os, re, sys, tarfile, time

BASE = os.path.dirname(os.path.abspath(__file__))
PKG = 'enigma2-plugin-extensions-e2studio'
DOPLNEK = 'usr/lib/enigma2/python/Plugins/Extensions/E2Studio'
ARCH = {'arm': 'armv7', 'arm64': 'aarch64', 'mipsle': 'mipsel'}


def tar_gz(polozky):
    b = io.BytesIO()
    with tarfile.open(fileobj=b, mode='w:gz', format=tarfile.GNU_FORMAT) as t:
        for jm, data, mode in polozky:
            i = tarfile.TarInfo(jm.rstrip('/') if jm != './' else '.')
            i.mtime, i.mode, i.uname, i.gname = int(time.time()), mode, 'root', 'root'
            if data is None:
                i.type = tarfile.DIRTYPE
                t.addfile(i)
            else:
                i.size = len(data)
                t.addfile(i, io.BytesIO(data))
    return b.getvalue()


def ar(clenove):
    out = b'!<arch>\n'
    for jm, data in clenove:
        out += ('%-16s%-12d%-6d%-6d%-8s%-10d`\n' % (jm, int(time.time()), 0, 0, '100644', len(data))).encode()
        out += data + (b'\n' if len(data) % 2 else b'')
    return out


def slozky(cesta):
    out, c = [], '.'
    for cast in cesta.split('/'):
        c += '/' + cast
        out.append((c + '/', None, 0o755))
    return out


def main(binarky, out_dir, url_base):
    ver = re.search(r'^var verze = "([0-9.]+)"', open(os.path.join(BASE, '..', 'info.go'), encoding='utf-8').read(), re.M).group(1)
    os.makedirs(out_dir, exist_ok=True)
    shas = {}
    for goarch, uname in ARCH.items():
        exe = os.path.join(binarky, 'e2studio-' + goarch)
        if not os.path.exists(exe):
            continue
        data = [('./', None, 0o755)] + slozky('usr/bin') + [('./usr/bin/e2studio', open(exe, 'rb').read(), 0o755)]
        data += slozky('etc/init.d')[1:] + [('./etc/init.d/e2studio', open(os.path.join(BASE, 'e2studio.init'), 'rb').read(), 0o755)]
        data += slozky(DOPLNEK)[1:]
        for f in sorted(os.listdir(os.path.join(BASE, 'E2Studio'))):
            if not f.endswith(('.pyc', '.pyo')) and f != '__pycache__':
                data.append(('./%s/%s' % (DOPLNEK, f), open(os.path.join(BASE, 'E2Studio', f), 'rb').read(), 0o644))
        control = ('Package: %s\nVersion: %s\nDescription: E2 Studio - sprava prijimace z telefonu, tabletu i pocitace (http://IP:47613)\n'
                   'Section: extra\nPriority: optional\nMaintainer: E2 Studio <ladan.cz>\nArchitecture: all\nLicense: MIT\n'
                   'Homepage: https://github.com/ladan6969/satelit-nastroj\n' % (PKG, ver)).encode()
        postinst = ('#!/bin/sh\n'
                    '[ "$(uname -m)" = "%s" ] || case "$(uname -m)" in %s) ;; *) echo "POZOR: balicek je pro %s, prijimac ma $(uname -m)";; esac\n'
                    'rm -rf /%s/__pycache__ /%s/*.pyc\n'
                    'update-rc.d e2studio defaults 95 >/dev/null 2>&1 || true\n'
                    '/etc/init.d/e2studio restart >/dev/null 2>&1\n'
                    'echo "E2 Studio %s nainstalovano. Restartuj GUI a otevri Menu > Pluginy > E2 Studio."\nexit 0\n'
                    % (uname, 'armv7l|armv7*' if goarch == 'arm' else uname + '*', uname, DOPLNEK, DOPLNEK, ver)).encode()
        prerm = b'#!/bin/sh\n/etc/init.d/e2studio stop >/dev/null 2>&1\nexit 0\n'
        postrm = b'#!/bin/sh\nupdate-rc.d -f e2studio remove >/dev/null 2>&1 || true\nexit 0\n'
        ipk = ar([('debian-binary', b'2.0\n'),
                  ('control.tar.gz', tar_gz([('./', None, 0o755), ('./control', control, 0o644), ('./postinst', postinst, 0o755),
                                             ('./prerm', prerm, 0o755), ('./postrm', postrm, 0o755)])),
                  ('data.tar.gz', tar_gz(data))])
        jm = '%s_%s_%s.ipk' % (PKG, ver, uname)
        open(os.path.join(out_dir, jm), 'wb').write(ipk)
        shas[uname] = (jm, hashlib.sha256(ipk).hexdigest())
        print('%s  %d B' % (jm, len(ipk)))
    u = url_base.rstrip('/')
    radky = '\n'.join('  %s) J=%s; S=%s;;' % (
        'armv7l|armv7*' if a == 'armv7' else ('aarch64|arm64' if a == 'aarch64' else 'mips*'), j, s) for a, (j, s) in shas.items())
    open(os.path.join(out_dir, 'installer.sh'), 'w', encoding='utf-8').write('''#!/bin/sh
# E2 Studio v prijimaci %(ver)s – instalace:  wget -qO- %(u)s/installer.sh | sh
case "$(uname -m)" in
%(radky)s
  *) echo "E2 Studio pro procesor $(uname -m) zatim neni."; exit 1;;
esac
T=/tmp/e2studio.ipk
echo "E2 Studio %(ver)s ($(uname -m)): stahuji..."
if command -v curl >/dev/null 2>&1; then curl -fsSL -o $T "%(u)s/$J"; else wget -q -O $T "%(u)s/$J"; fi || { echo "Stazeni selhalo"; exit 1; }
if command -v sha256sum >/dev/null 2>&1; then
  [ "$(sha256sum $T | cut -d' ' -f1)" = "$S" ] || { echo "Kontrolni soucet nesedi - neinstaluji"; rm -f $T; exit 1; }
fi
V=$(df -k /usr | awk 'NR==2{print $4}')
[ -n "$V" ] && [ "$V" -lt 30000 ] && { echo "Ve vnitrni pameti je jen $((V/1024)) MB volno, E2 Studio potrebuje asi 30 MB."; rm -f $T; exit 1; }
opkg install --force-reinstall --force-downgrade $T || { rm -f $T; exit 1; }
rm -f $T
echo "Hotovo. Restartuj GUI a otevri Menu > Pluginy > E2 Studio (adresa, QR kod a kod pro prihlaseni)."
''' % {'ver': ver, 'u': u, 'radky': radky})
    print('installer.sh')


if __name__ == '__main__':
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main(*sys.argv[1:])

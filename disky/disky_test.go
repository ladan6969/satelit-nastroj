package disky

import (
	"os"
	"strings"
	"testing"
)

func TestRozborGigaBlue(t *testing.T) {
	b, err := os.ReadFile("testdata/gigablue.txt")
	if err != nil {
		t.Fatal(err)
	}
	s := rozeber(string(b))
	if len(s.Disky) != 2 {
		t.Fatalf("%+v", s.Disky)
	}
	var mmc, sda *Disk
	for i := range s.Disky {
		switch s.Disky[i].Jmeno {
		case "mmcblk0":
			mmc = &s.Disky[i]
		case "sda":
			sda = &s.Disky[i]
		}
	}
	if mmc == nil || !mmc.System || !strings.Contains(mmc.Duvod, "mmcblk0p") {
		t.Fatalf("vnitřní eMMC musí být systémová: %+v", mmc)
	}
	if sda == nil || sda.System || len(sda.Oddily) != 1 || sda.Popis != "ATA DISK TEST500GB-0" || !sda.Rotacni || sda.USB {
		t.Fatalf("sda: %+v", sda)
	}
	o := sda.Oddily[0]
	if o.Dev != "/dev/sda1" || o.Typ != "ext4" || len(o.Pripojen) != 1 || o.Pripojen[0] != "/media/hdd" || o.Fstab != "/media/hdd" || o.CelkemKB == 0 || o.VolnoKB == 0 {
		t.Fatalf("sda1: %+v", o)
	}
}

func TestSystemovyUSB(t *testing.T) {
	// image spuštěný z USB (root na sdb2) – celý sdb je systémový; sdc bez tabulky oddílů (superfloppy FAT)
	v := `D|sdb|60000000|1|SanDisk|Ultra|/sys/devices/x/usb1/1-1/block/sdb|0
P|sdb|sdb1|200000
P|sdb|sdb2|59000000
D|sdc|8000000|1|Kingston|DT|/sys/devices/x/usb1/1-2/block/sdc|0
B|/dev/sdb2: UUID="aa" TYPE="ext4"
B|/dev/sdc: UUID="1234-ABCD" TYPE="vfat" LABEL="FLASH"
M|/dev/sdc /media/usb\040flash vfat rw 0 0
C|root=/dev/sdb2 rootwait`
	s := rozeber(v)
	if !s.Disky[0].System || s.Disky[0].Duvod != "/dev/sdb2 startuje z něj systém" {
		t.Fatalf("%+v", s.Disky[0])
	}
	c := s.Disky[1]
	if c.System || !c.USB || len(c.Oddily) != 1 || c.Oddily[0].Dev != "/dev/sdc" || c.Oddily[0].Pripojen[0] != "/media/usb flash" || c.Oddily[0].Stitek != "FLASH" {
		t.Fatalf("%+v", c)
	}
}

func TestPrvniOddil(t *testing.T) {
	for d, o := range map[string]string{"sda": "/dev/sda1", "mmcblk1": "/dev/mmcblk1p1", "loop0": "/dev/loop0p1", "nvme0n1": "/dev/nvme0n1p1"} {
		if prvniOddil(d) != o {
			t.Fatal(d, prvniOddil(d))
		}
	}
}

func TestSmart(t *testing.T) {
	v := rozeberSmart(`SMART overall-health self-assessment test result: PASSED
  5 Reallocated_Sector_Ct   0x0033   200   200   140    Pre-fail  Always       -       0
  9 Power_On_Hours          0x0032   001   001   000    Old_age   Always       -       75021
194 Temperature_Celsius     0x0022   113   092   000    Old_age   Always       -       34`)
	if v["zdravi"] != "PASSED" || v["teplota"] != "34 °C" || v["hodiny"] != "75021" || v["realokovane"] != "0" {
		t.Fatal(v)
	}
}

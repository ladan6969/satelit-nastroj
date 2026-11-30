package box

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// RESTART_V1 (29. 11. 2026, uživatel: „restart e2 / restart boxu“): tlačítka v levém panelu. Obojí přes SSH tak, aby si
// Enigma uložila nastavení (init 4 a čekání, až skončí), pak počká, až přijímač zase běží.

type StavRestartu struct {
	Bezi   bool   `json:"bezi"`
	Co     string `json:"co"`
	Zprava string `json:"zprava"`
	Chyba  string `json:"chyba"`
}

var (
	rsMu sync.Mutex
	rs   StavRestartu
)

func Restart() StavRestartu {
	rsMu.Lock()
	defer rsMu.Unlock()
	return rs
}

func rsZapis(z string) {
	rsMu.Lock()
	rs.Zprava = z
	rsMu.Unlock()
}

// Restartuj spustí restart na pozadí: co = "gui" nebo "box". false = už běží.
func Restartuj(co string) bool {
	rsMu.Lock()
	if rs.Bezi {
		rsMu.Unlock()
		return false
	}
	rs = StavRestartu{Bezi: true, Co: co}
	rsMu.Unlock()
	go func() {
		var err error
		if co == "box" {
			err = restartBoxu()
		} else {
			rsZapis("Restartuji GUI (Enigma si nejdřív uloží nastavení)…")
			if err = RestartGUIaCekej(); err == nil {
				rsZapis("GUI přijímače je zase spuštěné.")
			}
		}
		rsMu.Lock()
		rs.Bezi = false
		if err != nil {
			rs.Chyba = err.Error()
		}
		rsMu.Unlock()
	}()
	return true
}

func restartBoxu() error {
	a, h, ok := Udaje()
	if !ok {
		return ErrNepripojeno
	}
	rsZapis("Ukládám nastavení a restartuji přijímač…")
	o, _ := Prikaz(`init 4; i=0; while pidof enigma2 >/dev/null 2>&1 && [ $i -lt 30 ]; do sleep 1; i=$((i+1)); done; sync
(sleep 2; reboot) </dev/null >/dev/null 2>&1 &
echo E2S_OK`)
	if !strings.Contains(o, "E2S_OK") {
		return errors.New("přijímač příkaz k restartu nepřijal")
	}
	time.Sleep(20 * time.Second) // ať se nepřipojíme ještě ke starému systému
	zacatek := time.Now()
	for time.Since(zacatek) < 5*time.Minute {
		rsZapis("Přijímač se restartuje, čekám, až naběhne (" + time.Since(zacatek).Round(time.Second).String() + ")…")
		if Pripoj(a, h) == nil {
			for time.Since(zacatek) < 5*time.Minute {
				if o, _ := Prikaz("pidof enigma2 >/dev/null && echo E2S_GUI"); strings.Contains(o, "E2S_GUI") {
					time.Sleep(5 * time.Second) // GUI startuje ještě chvíli
					rsZapis("Přijímač je po restartu zase připojený.")
					return nil
				}
				time.Sleep(3 * time.Second)
			}
			break
		}
		time.Sleep(5 * time.Second)
	}
	return errors.New("přijímač po restartu do 5 minut nenaběhl – zkontroluj ho a připoj se znovu")
}

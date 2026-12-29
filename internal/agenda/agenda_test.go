package agenda

import (
	"testing"
	"time"

	"github.com/leomaciel/nudge/internal/store"
)

func d(a, m, dia, h, min int) time.Time {
	return time.Date(a, time.Month(m), dia, h, min, 0, 0, store.Fuso)
}

func TestUltimoDiaDoMes(t *testing.T) {
	casos := []struct{ depois, quer time.Time }{
		{d(2027, 1, 10, 0, 0), d(2027, 1, 31, 9, 0)},
		{d(2027, 1, 31, 9, 0), d(2027, 2, 28, 9, 0)},
		{d(2028, 2, 1, 0, 0), d(2028, 2, 29, 9, 0)},
		{d(2027, 4, 1, 0, 0), d(2027, 4, 30, 9, 0)},
	}
	for _, c := range casos {
		got, err := Proximo("0 9 L * *", c.depois)
		if err != nil || !got.Equal(c.quer) {
			t.Errorf("depois de %v: %v (%v), queria %v", c.depois, got, err, c.quer)
		}
	}
}

func TestCronComumEFuso(t *testing.T) {
	got, _ := Proximo("30 8 * * 1", d(2027, 1, 10, 0, 0)) // 10/01/2027 é domingo
	if !got.Equal(d(2027, 1, 11, 8, 30)) {
		t.Fatal(got)
	}
	if got.Location() != store.Fuso {
		t.Fatal("fora do fuso de São Paulo")
	}
}

func TestValidar(t *testing.T) {
	for _, ruim := range []string{"", "0 9", "0 9 L * 1", "0 9 5L * *", "x y z w v"} {
		if Validar(ruim) == nil {
			t.Errorf("%q deveria ser inválido", ruim)
		}
	}
	for _, bom := range []string{"@daily", "0 9 L * *", "*/15 * * * *"} {
		if err := Validar(bom); err != nil {
			t.Errorf("%q: %v", bom, err)
		}
	}
}

func TestDescrever(t *testing.T) {
	casos := map[string]string{
		"0 9 L * *":    "todo último dia do mês às 9h",
		"30 8 * * *":   "todo dia às 8h30",
		"0 9 1 * *":    "todo dia 1 às 9h",
		"0 18 * * 5":   "toda sexta às 18h",
		"*/15 * * * *": "cron */15 * * * *",
		"@daily":       "todo dia à meia-noite",
	}
	for expr, quer := range casos {
		if got := Descrever(expr); got != quer {
			t.Errorf("%s: %q, queria %q", expr, got, quer)
		}
	}
}

func TestUltimoDiaComDepoisEmUTC(t *testing.T) {
	// 2027-01-31 22:00 em São Paulo é 2027-02-01 01:00 UTC: o dia UTC já virou.
	depois := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	got, err := Proximo("0 22 L * *", depois)
	quer := d(2027, 1, 31, 22, 0)
	if err != nil || !got.Equal(quer) {
		t.Errorf("%v (%v), queria %v", got, err, quer)
	}
}

func TestValidarMesPorNome(t *testing.T) {
	if err := Validar("0 9 1 JUL *"); err != nil {
		t.Errorf("mês por nome deveria ser válido: %v", err)
	}
}

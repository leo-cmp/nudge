package agenda

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/leomaciel/nudge/internal/store"
	"github.com/robfig/cron/v3"
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// L no dia do mês vira 28-31 e só vale o dia cujo seguinte é dia 1.
func preparar(expr string) (cron.Schedule, bool, error) {
	campos := strings.Fields(expr)
	ultimo := len(campos) == 5 && campos[2] == "L"
	if ultimo {
		if campos[4] != "*" {
			return nil, false, errors.New("com L no dia do mês, o dia da semana tem que ser *")
		}
		campos[2] = "28-31"
	}
	sch, err := parser.Parse("CRON_TZ=America/Sao_Paulo " + strings.Join(campos, " "))
	if err != nil {
		return nil, false, fmt.Errorf("cron inválido: %w", err)
	}
	return sch, ultimo, nil
}

func Validar(expr string) error {
	_, _, err := preparar(expr)
	return err
}

func Proximo(expr string, depois time.Time) (time.Time, error) {
	sch, ultimo, err := preparar(expr)
	if err != nil {
		return time.Time{}, err
	}
	t := depois.In(store.Fuso)
	for i := 0; i < 400; i++ {
		t = sch.Next(t)
		if t.IsZero() {
			break
		}
		if !ultimo || t.AddDate(0, 0, 1).Day() == 1 {
			return t.In(store.Fuso), nil
		}
	}
	return time.Time{}, errors.New("cron sem próximo horário")
}

var diasSemana = []string{"todo domingo", "toda segunda", "toda terça", "toda quarta", "toda quinta", "toda sexta", "todo sábado"}

func hora(h, m string) (string, bool) {
	hi, e1 := strconv.Atoi(h)
	mi, e2 := strconv.Atoi(m)
	if e1 != nil || e2 != nil {
		return "", false
	}
	if hi == 0 && mi == 0 {
		return "à meia-noite", true
	}
	if mi == 0 {
		return fmt.Sprintf("às %dh", hi), true
	}
	return fmt.Sprintf("às %dh%02d", hi, mi), true
}

func Descrever(expr string) string {
	atalhos := map[string]string{"@daily": "todo dia à meia-noite", "@midnight": "todo dia à meia-noite", "@weekly": "todo domingo à meia-noite", "@monthly": "todo dia 1 à meia-noite", "@hourly": "toda hora"}
	if s, ok := atalhos[expr]; ok {
		return s
	}
	c := strings.Fields(expr)
	if len(c) == 5 && c[3] == "*" {
		if h, ok := hora(c[1], c[0]); ok {
			switch {
			case c[2] == "L" && c[4] == "*":
				return "todo último dia do mês " + h
			case c[2] == "*" && c[4] == "*":
				return "todo dia " + h
			case c[4] == "*":
				if _, err := strconv.Atoi(c[2]); err == nil {
					return "todo dia " + c[2] + " " + h
				}
			case c[2] == "*":
				if n, err := strconv.Atoi(c[4]); err == nil && n >= 0 && n <= 6 {
					return diasSemana[n] + " " + h
				}
			}
		}
	}
	return "cron " + expr
}

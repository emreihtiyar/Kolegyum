package engine

import (
	"math"
	"testing"

	"kolegyum/internal/model"
)

func f(v float64) *float64 { return &v }

func TestScoresFromSpec(t *testing.T) {
	// SCREENS.md bölüm 5'teki örnek.
	totals := [][2]float64{{82, 70}, {78, 74}, {75, 77}, {80, 71}}
	var evals [][]model.Score
	for _, pair := range totals {
		p := softmax(pair[:])
		evals = append(evals, []model.Score{{Team: 0, Percent: p[0]}, {Team: 1, Percent: p[1]}})
	}
	got := combine(evals, []int{0, 1})
	if math.Round(got[0].percent) != 63 || math.Round(got[1].percent) != 37 {
		t.Fatalf("beklenen 63/37, gelen %v", got)
	}
}

func TestFirstRoundScaledTo100(t *testing.T) {
	s := []model.Score{{Argument: 35, Evidence: 99, Rebuttal: f(25)}, {Argument: 17.5, Evidence: 12.5}}
	finishScores(s, 1)
	if s[0].Total != 100 || s[1].Total != 50 || s[0].Rebuttal != nil {
		t.Fatalf("%+v", s)
	}
	finishScores(s, 2)
	if s[0].Total != 60 || s[0].Rebuttal == nil {
		t.Fatalf("%+v", s)
	}
}

func TestLeadingTieBreak(t *testing.T) {
	got := leading([]standing{{0, 50, 20, 25}, {1, 50, 30, 10}})
	if got.team != 1 {
		t.Fatal("eşitlikte argüman puanı yüksek olan kazanmalı")
	}
	got = leading([]standing{{0, 50, 30, 10}, {1, 50, 30, 11}})
	if got.team != 1 {
		t.Fatal("argüman da eşitse kanıt puanı belirlemeli")
	}
}

func TestThresholdAfterWithdrawal(t *testing.T) {
	rules := model.Rules{Threshold: 55, Thresholds: map[int]float64{2: 70, 3: 55}}
	if got := thresholdFor(rules, 3, 2); got != 70 {
		t.Fatal(got)
	}
	rules.Threshold, rules.ThresholdCustom = 60, true
	if got := thresholdFor(rules, 3, 2); got != 75 {
		t.Fatal(got) // %60 / üç takım = her rakibe 3 kat üstünlük = iki takımda %75
	}
	if got := thresholdFor(rules, 3, 3); got != 60 {
		t.Fatal(got)
	}
}

func TestStagnation(t *testing.T) {
	row := func(a, b float64) []*float64 { return []*float64{&a, &b} }
	cases := []struct {
		name    string
		history [][]*float64
		want    bool
	}{
		{"iki tur yetmez", [][]*float64{row(50, 50), row(51, 49)}, false},
		{"iki kez değişmedi", [][]*float64{row(50, 50), row(52, 48), row(54, 46)}, true},
		{"bir kez değişti", [][]*float64{row(50, 50), row(53, 47), row(54, 46)}, false},
		{"takım çekildi", [][]*float64{{f(40), f(30), f(30)}, {f(40), f(30), f(30)}, {f(51), f(49), nil}}, false},
	}
	for _, c := range cases {
		if got := stagnated(c.history, 3); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestExtractClaims(t *testing.T) {
	got := extractClaims(`## Özet
Giriş cümlesi. Maliyet 3.5 kat düştü [Rapor](https://a.example/x_(y)). Kaynaksız cümle burada.
- **Trafik** %40 arttı. [Kaynak](https://b.example/1)
- [Kaynak](https://c.example)
Bkz. [Uzun başlıklı bir araştırma makalesi, 2025](https://d.example) incelemesi maliyetin arttığını gösteriyor.`)
	want := []claim{
		{"Maliyet 3.5 kat düştü (Rapor).", "https://a.example/x_(y)", "Rapor"},
		{"Trafik %40 arttı.", "https://b.example/1", "Kaynak"},
	}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2].url != "https://d.example" {
		t.Fatalf("%q", got)
	}
}

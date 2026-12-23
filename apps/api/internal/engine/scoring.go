package engine

import (
	"math"

	"kolegyum/internal/model"
)

// Puan kartındaki en yüksek değerler. 1. turda yalnızca ilk ikisi puanlanır.
const (
	maxArgument = 35.0
	maxEvidence = 25.0
	maxRebuttal = 25.0
	maxGaps     = 15.0

	// temperature puan farkının yüzdeye etkisini belirler: 10 puanlık fark iki takımda yaklaşık %73'tür.
	temperature = 10.0
)

// finishScores bir jüri üyesinin ham puanlarını sınırlar, toplamları ve yüzdeleri hesaplar.
func finishScores(scores []model.Score, round int) {
	totals := make([]float64, len(scores))
	for i := range scores {
		s := &scores[i]
		s.Argument = clamp(s.Argument, maxArgument)
		s.Evidence = clamp(s.Evidence, maxEvidence)
		if round == 1 {
			s.Rebuttal, s.Gaps = nil, nil
			s.Total = (s.Argument + s.Evidence) / (maxArgument + maxEvidence) * 100
		} else {
			rebuttal, gaps := clamp(value(s.Rebuttal), maxRebuttal), clamp(value(s.Gaps), maxGaps)
			s.Rebuttal, s.Gaps = &rebuttal, &gaps
			s.Total = s.Argument + s.Evidence + rebuttal + gaps
		}
		s.Total = math.Round(s.Total*10) / 10
		totals[i] = s.Total
	}
	for i, p := range softmax(totals) {
		scores[i].Percent = p
	}
}

func softmax(totals []float64) []float64 {
	top := math.Inf(-1)
	for _, t := range totals {
		top = max(top, t)
	}
	sum := 0.0
	out := make([]float64, len(totals))
	for i, t := range totals {
		out[i] = math.Exp((t - top) / temperature)
		sum += out[i]
	}
	for i := range out {
		out[i] = out[i] / sum * 100
	}
	return out
}

type standing struct {
	team                        int
	percent, argument, evidence float64
}

// combine jüri üyelerinin yüzdelerini eşit oyla ortalar.
func combine(evals [][]model.Score, teams []int) []standing {
	out := make([]standing, len(teams))
	for i, team := range teams {
		out[i].team = team
		for _, scores := range evals {
			for _, s := range scores {
				if s.Team == team {
					n := float64(len(evals))
					out[i].percent += s.Percent / n
					out[i].argument += s.Argument / n
					out[i].evidence += s.Evidence / n
				}
			}
		}
	}
	return out
}

// leading öndeki takımı döndürür. Yüzde eşitse argüman, sonra kanıt puanına bakılır.
func leading(standings []standing) standing {
	best := standings[0]
	for _, s := range standings[1:] {
		switch {
		case !same(s.percent, best.percent):
			if s.percent > best.percent {
				best = s
			}
		case !same(s.argument, best.argument):
			if s.argument > best.argument {
				best = s
			}
		case !same(s.evidence, best.evidence) && s.evidence > best.evidence:
			best = s
		}
	}
	return best
}

func same(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// thresholdFor yarışan takım sayısı değiştiğinde eşiği yeniden hesaplar. Kullanıcı eşiği elle
// verdiyse, onun gerektirdiği puan farkı yeni takım sayısında da korunur.
func thresholdFor(rules model.Rules, initial, active int) float64 {
	if active == initial {
		return rules.Threshold
	}
	if t, ok := rules.Thresholds[active]; ok && !rules.ThresholdCustom {
		return t
	}
	p := rules.Threshold / 100
	odds := p / (1 - p) * float64(initial-1) // liderin tek bir rakibe karşı üstünlüğü
	return math.Round(odds / (odds + float64(active-1)) * 100)
}

// stagnated son iki turda hiçbir takımın yüzdesinin points kadar değişmediğini söyler.
func stagnated(history [][]*float64, points float64) bool {
	n := len(history)
	if n < 3 {
		return false
	}
	for i := n - 2; i < n; i++ {
		for team, now := range history[i] {
			before := history[i-1][team]
			if (now == nil) != (before == nil) {
				return false // takım sayısı değişti, yüzdeler karşılaştırılamaz
			}
			if now != nil && math.Abs(*now-*before) >= points {
				return false
			}
		}
	}
	return true
}

func clamp(v, top float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return math.Round(min(max(v, 0), top)*10) / 10
}

func value(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

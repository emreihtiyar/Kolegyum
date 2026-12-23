package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync/atomic"

	"golang.org/x/sync/errgroup"

	"kolegyum/internal/llm"
	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

type debate struct {
	*Engine
	d     store.Debate
	setup model.Setup
}

func newDebate(e *Engine, d store.Debate) *debate { return &debate{Engine: e, d: d, setup: d.Setup} }

// round bir turun yürütülmesi için gereken bilgileri taşır. Önceki turların kayıtları salt okunurdur.
type round struct {
	*debate
	n        int
	teams    []store.DebateTeam // tüm takımlar, sıra numarasıyla
	runs     []store.AgentRun
	checks   []store.SourceCheck
	evals    []store.Evaluation
	rounds   []store.Round
	comments []store.Comment
}

func (d *debate) run(ctx context.Context) error {
	for n := int(d.d.CurrentRound); ; n++ {
		if n > int(d.d.CurrentRound) {
			if rows, err := d.q.SetRound(ctx, store.SetRoundParams{ID: d.d.ID, CurrentRound: int32(n)}); err != nil || rows == 0 {
				return err
			}
		}
		if err := d.q.StartRound(ctx, store.StartRoundParams{DebateID: d.d.ID, Number: int32(n)}); err != nil {
			return err
		}
		r, err := d.load(ctx, n)
		if err != nil {
			return err
		}
		finished, err := r.play(ctx)
		if err != nil || finished {
			return err
		}
	}
}

func (d *debate) load(ctx context.Context, n int) (*round, error) {
	r := &round{debate: d, n: n}
	var errs [6]error
	r.teams, errs[0] = d.q.ListTeams(ctx, d.d.ID)
	r.runs, errs[1] = d.q.ListRuns(ctx, d.d.ID)
	r.checks, errs[2] = d.q.ListChecks(ctx, d.d.ID)
	r.evals, errs[3] = d.q.ListEvaluations(ctx, d.d.ID)
	r.rounds, errs[4] = d.q.ListRounds(ctx, d.d.ID)
	r.comments, errs[5] = d.q.ListComments(ctx, d.d.ID)
	return r, errors.Join(errs[:]...)
}

func (r *round) active() []int {
	var out []int
	for _, t := range r.teams {
		if t.WithdrawnRound == nil {
			out = append(out, int(t.Idx))
		}
	}
	return out
}

func (r *round) step(ctx context.Context, step string) error {
	err := r.q.SetStep(ctx, store.SetStepParams{ID: r.d.ID, Step: step})
	r.hub.Notify(r.d.ID)
	return err
}

func (r *round) play(ctx context.Context) (finished bool, err error) {
	if err := r.step(ctx, "research"); err != nil {
		return false, err
	}
	plans, err := r.planAll(ctx)
	if err != nil {
		return false, err
	}
	if err := r.applyWithdrawals(ctx, plans); err != nil {
		return false, err
	}
	active := r.active()
	if len(active) == 1 {
		if err := r.step(ctx, "decision"); err != nil {
			return false, err
		}
		if err := r.q.FinishRound(ctx, store.FinishRoundParams{DebateID: r.d.ID, Number: int32(r.n)}); err != nil {
			return false, err
		}
		return true, r.finish(ctx, active[0], "withdrawn")
	}
	presentations, err := r.prepareAll(ctx, active, plans)
	if err != nil {
		return false, err
	}
	if err := r.step(ctx, "audit"); err != nil {
		return false, err
	}
	if err := r.auditAll(ctx, presentations); err != nil {
		return false, err
	}
	if err := r.step(ctx, "jury"); err != nil {
		return false, err
	}
	scores, err := r.judgeAll(ctx, active, plans, presentations)
	if err != nil {
		return false, err
	}
	if err := r.step(ctx, "decision"); err != nil {
		return false, err
	}
	return r.decide(ctx, active, scores)
}

// ---- Plan ve çekilme

func (r *round) planAll(ctx context.Context) (map[int]*model.Plan, error) {
	active := r.active()
	out := make([]*model.Plan, len(active))
	g, ctx := errgroup.WithContext(ctx)
	for i, team := range active {
		g.Go(func() (err error) {
			out[i], err = r.plan(ctx, team)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	plans := map[int]*model.Plan{}
	for i, team := range active {
		plans[team] = out[i]
	}
	return plans, nil
}

func (r *round) plan(ctx context.Context, team int) (*model.Plan, error) {
	setup := r.setup.Teams[team]
	res, err := r.ensure(ctx, job{team: team, kind: "plan", agent: *setup.Leader}, func(ctx context.Context, w *worker) (output, error) {
		names := make([]string, len(setup.Agents))
		for i, a := range setup.Agents {
			names[i] = fmt.Sprintf("%d. %s", i+1, a.Name)
		}
		extra := "\nBu ilk tur olduğu için \"withdraw\" seçilemez."
		if r.n > 1 {
			extra = "\nGörüşün değiştiyse \"position\" alanına yeni hâlini yaz; jüri ve rakipler bunu görecek."
		}
		notes, err := r.leaderNotes(ctx, w, team)
		if ctx.Err() != nil {
			return output{}, ctx.Err()
		}
		if err != nil { // hazırlık isteğe bağlıdır; plan onsuz da yapılabilir
			slog.Warn("lider MCP'den not toplayamadı", "debate", r.d.ID, "team", team, "error", err)
		}
		w.activity(ctx, "Görevleri dağıtıyor")
		user := r.briefing(team) + section("MCP araçlarıyla topladığın notlar", notes) + "\n" + fmt.Sprintf(planTask, extra, strings.Join(names, "\n"))
		var plan model.Plan
		err = r.askJSON(ctx, w.target, r.system(team, *setup.Leader), user, planSchema, func(text string) error {
			plan = model.Plan{}
			if err := llm.ParseJSON(text, &plan); err != nil {
				return err
			}
			if plan.Decision != "continue" && plan.Decision != "revise" && plan.Decision != "withdraw" {
				return errors.New(`"decision" alanı geçersiz`)
			}
			if plan.Decision != "withdraw" && len(plan.Tasks) == 0 {
				return errors.New(`"tasks" boş`)
			}
			return nil
		})
		if err != nil {
			return output{}, err
		}
		if plan.Decision == "withdraw" && r.n == 1 {
			plan.Decision = "continue"
		}
		if strings.TrimSpace(plan.Position) == "" {
			plan.Position = r.position(team)
		}
		return output{plan: &plan, summary: plan.Briefing}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("%s lideri plan yapamadı: %w", setup.Name, err)
	}
	return res.Plan, nil
}

// leaderNotes liderin plan yapmadan önce MCP araçlarıyla bilgi toplamasını sağlar. Aracı yoksa
// model çağrısı yapmaz.
func (r *round) leaderNotes(ctx context.Context, w *worker, team int) (string, error) {
	leader := *r.setup.Teams[team].Leader
	box := r.toolbox(ctx, w, leader)
	defer box.close()
	if len(box.order) == 0 {
		return "", nil
	}
	return r.work(ctx, w, box, r.system(team, leader), r.briefing(team)+"\n"+fmt.Sprintf(notesTask, strings.Join(box.access, "\n- ")), "Planı için bilgi topluyor")
}

// applyWithdrawals çekilen takımları işaretler. Hepsi çekilmek isterse öndeki takım kalır;
// her münazaranın bir kazananı olmalıdır.
func (r *round) applyWithdrawals(ctx context.Context, plans map[int]*model.Plan) error {
	active := r.active()
	var leaving []int
	for _, team := range active {
		if plans[team].Decision == "withdraw" {
			leaving = append(leaving, team)
		}
	}
	if len(leaving) == 0 {
		return nil
	}
	if len(leaving) == len(active) {
		keep := leaving[0]
		for _, team := range leaving {
			if value(r.teams[team].Percent) > value(r.teams[keep].Percent) {
				keep = team
			}
		}
		leaving = slices.DeleteFunc(leaving, func(t int) bool { return t == keep })
	}
	now := int32(r.n)
	for _, team := range leaving {
		err := r.q.WithdrawTeam(ctx, store.WithdrawTeamParams{DebateID: r.d.ID, Idx: int32(team), WithdrawnRound: &now, WithdrawReason: plans[team].Reason})
		if err != nil {
			return err
		}
		r.teams[team].WithdrawnRound = &now
	}
	threshold := thresholdFor(r.setup.Rules, len(r.teams), max(2, len(r.active())))
	r.d.Threshold = threshold
	err := r.q.SetThreshold(ctx, store.SetThresholdParams{ID: r.d.ID, Threshold: threshold})
	r.hub.Notify(r.d.ID)
	return err
}

// ---- Araştırma ve sunum

func (r *round) prepareAll(ctx context.Context, active []int, plans map[int]*model.Plan) (map[int]store.AgentRun, error) {
	// Kayıtlar baştan açılır ki arayüz bekleyen agent'ları da gösterebilsin.
	for _, team := range active {
		setup := r.setup.Teams[team]
		for i, a := range setup.Agents {
			if err := r.create(ctx, job{team, "research", i, a, taskFor(plans[team], i, a)}); err != nil {
				return nil, err
			}
		}
		if err := r.create(ctx, job{team: team, kind: "presentation", agent: *setup.Leader}); err != nil {
			return nil, err
		}
	}
	r.hub.Notify(r.d.ID)

	var researching atomic.Int32
	researching.Store(int32(len(active)))
	out := make([]store.AgentRun, len(active))
	g, ctx := errgroup.WithContext(ctx)
	for i, team := range active {
		g.Go(func() error {
			reports, err := r.researchTeam(ctx, team, plans[team])
			if err != nil {
				return err
			}
			if researching.Add(-1) == 0 {
				if err := r.step(ctx, "presentation"); err != nil {
					return err
				}
			}
			out[i], err = r.present(ctx, team, plans[team], reports)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	presentations := map[int]store.AgentRun{}
	for i, team := range active {
		presentations[team] = out[i]
	}
	return presentations, nil
}

func taskFor(plan *model.Plan, index int, a model.Agent) string {
	for _, t := range plan.Tasks {
		if t.Agent == index+1 && strings.TrimSpace(t.Task) != "" {
			return t.Task
		}
	}
	return "Rolün gereği (" + a.Name + ") savunulan görüş için en gerekli araştırmayı yap."
}

// researchTeam alt agent'ları birlikte çalıştırır. Hata veren agent takımı durdurmaz.
func (r *round) researchTeam(ctx context.Context, team int, plan *model.Plan) ([]store.AgentRun, error) {
	agents := r.setup.Teams[team].Agents
	out := make([]store.AgentRun, len(agents))
	g, ctx := errgroup.WithContext(ctx)
	for i, a := range agents {
		g.Go(func() error {
			run, err := r.ensure(ctx, job{team, "research", i, a, taskFor(plan, i, a)}, func(ctx context.Context, w *worker) (output, error) {
				return r.research(ctx, w, team, a, plan)
			})
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				slog.Warn("alt agent başarısız", "debate", r.d.ID, "team", team, "agent", a.Name, "error", err)
			}
			out[i] = run
			return nil
		})
	}
	return out, g.Wait()
}

func (r *round) present(ctx context.Context, team int, plan *model.Plan, reports []store.AgentRun) (store.AgentRun, error) {
	setup := r.setup.Teams[team]
	run, err := r.ensure(ctx, job{team: team, kind: "presentation", agent: *setup.Leader}, func(ctx context.Context, w *worker) (output, error) {
		box := r.toolbox(ctx, w, *setup.Leader)
		defer box.close()
		var text strings.Builder
		for _, rep := range reports {
			if rep.Status == "done" {
				text.WriteString(section(rep.Role+" raporu", clip(rep.Report, 16000)))
			} else {
				text.WriteString(section(rep.Role+" raporu", "Bu agent hata verdi, raporu yok. Eksik kalan bilgiyi uydurma."))
			}
		}
		position := "Bu turda savunduğun görüş: " + plan.Position + "\nStratejin: " + plan.Briefing
		extra := ""
		if r.n > 1 {
			extra = "\n- \"## Rakiplere cevap\" başlığında rakiplerin en güçlü argümanlarına doğrudan cevap ver.\n- \"## Bu turda değişenler\" başlığında savunmanda neyi değiştirdiğini ve jürinin belirttiği hangi eksikleri giderdiğini yaz."
		}
		links := "Yalnızca raporlarda geçen linkleri kullan; mcp:// ile başlayanlar da geçerlidir ve olduğu gibi yazılmalıdır."
		if len(box.order) > 0 {
			links += " Eksik bir bilgiyi tamamlamak için şu araçları da kullanabilirsin ve sonuçlarını kaynak gösterebilirsin:\n  - " + strings.Join(box.access, "\n  - ") + "\n-"
		}
		report, err := r.work(ctx, w, box, r.system(team, *setup.Leader), r.briefing(team)+"\n"+fmt.Sprintf(presentationTask, position, links, extra, text.String()), "Sunumu yazıyor")
		return output{report: report, summary: summaryOf(report)}, err
	})
	if err != nil {
		return run, fmt.Errorf("%s lideri sunumu hazırlayamadı: %w", setup.Name, err)
	}
	return run, nil
}

// ---- Karar

func (r *round) decide(ctx context.Context, active []int, scores [][]model.Score) (bool, error) {
	standings := combine(scores, active)
	best := leading(standings)
	percents := make([]*float64, len(r.teams))
	for _, s := range standings {
		p := math.Round(s.percent*10) / 10
		percents[s.team] = &p
		if err := r.q.SetTeamPercent(ctx, store.SetTeamPercentParams{DebateID: r.d.ID, Idx: int32(s.team), Percent: &p}); err != nil {
			return false, err
		}
	}
	err := r.q.FinishRound(ctx, store.FinishRoundParams{DebateID: r.d.ID, Number: int32(r.n), Percents: percents, Threshold: &r.d.Threshold})
	if err != nil {
		return false, err
	}
	r.hub.Notify(r.d.ID)

	// Adım "decision" olduktan sonra "tur sonunda kes" isteği değiştirilemez; buradaki değer kesindir.
	state, err := r.q.GetDebateState(ctx, r.d.ID)
	if err != nil {
		return false, err
	}
	history := [][]*float64{}
	for _, old := range r.rounds {
		if int(old.Number) < r.n {
			history = append(history, old.Percents)
		}
	}
	history = append(history, percents)

	rules, reason := r.setup.Rules, ""
	switch {
	case r.n >= rules.MinRounds && *percents[best.team] >= r.d.Threshold:
		reason = "threshold"
	case state.StopRequested:
		reason = "user"
	case r.n >= rules.MaxRounds:
		reason = "max_rounds"
	case rules.Stagnation && stagnated(history, rules.StagnationPoints):
		reason = "stagnation"
	default:
		return false, nil
	}
	return true, r.finish(ctx, best.team, reason)
}

func (r *round) finish(ctx context.Context, winner int, reason string) error {
	fresh, err := r.load(ctx, r.n)
	if err != nil {
		return err
	}
	verdict, err := fresh.verdict(ctx, winner, reason)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		// Kazanan zaten belli; açıklama yazılamadı diye münazara bozulmaz.
		slog.Warn("karar açıklaması yazılamadı", "debate", r.d.ID, "error", err)
		verdict = nil
	}
	w := int32(winner)
	_, err = r.q.CompleteDebate(ctx, store.CompleteDebateParams{ID: r.d.ID, Winner: &w, EndReason: &reason, Verdict: verdict})
	r.hub.Notify(r.d.ID)
	return err
}

// ---- Ortak metinler

func (r *round) comment() string {
	var out []string
	for _, c := range r.comments {
		if int(c.Round) == r.n {
			out = append(out, c.Body)
		}
	}
	return strings.Join(out, "\n\n")
}

// position takımın savunduğu görüşün en güncel hâlidir.
func (r *round) position(team int) string { return r.positionBefore(team, r.n) }

func (r *round) positionBefore(team, n int) string {
	for i := len(r.runs) - 1; i >= 0; i-- {
		run := r.runs[i]
		if int(run.TeamIdx) == team && int(run.Round) < n && run.Plan != nil && run.Plan.Position != "" {
			return run.Plan.Position
		}
	}
	return r.setup.Teams[team].Side
}

func (r *round) presentation(team, n int) string {
	for _, run := range r.runs {
		if int(run.TeamIdx) == team && int(run.Round) == n && run.Kind == "presentation" && run.Status == "done" {
			return run.Report
		}
	}
	return ""
}

func (r *round) opponents(team int) string {
	var out strings.Builder
	for _, t := range r.teams {
		if int(t.Idx) == team {
			continue
		}
		if t.WithdrawnRound != nil {
			fmt.Fprintf(&out, "\n## %s\n%d. turda çekildi.\n", t.Name, *t.WithdrawnRound)
			continue
		}
		if text := r.presentation(int(t.Idx), r.n-1); text != "" {
			fmt.Fprintf(&out, "\n## %s: %s\n%s\n", t.Name, r.position(int(t.Idx)), clip(text, 12000))
		}
	}
	return out.String()
}

// juryNotes önceki turun jüri yorumlarını tüm takımlar için döndürür.
func (r *round) juryNotes(n int) string {
	var out strings.Builder
	for _, ev := range r.evals {
		if int(ev.Round) != n || ev.Status != "done" {
			continue
		}
		for _, s := range ev.Scores {
			fmt.Fprintf(&out, "- %s, %s için: %.0f/100.", r.setup.Jury[ev.JurorIdx].Name, r.teams[s.Team].Name, s.Total)
			if s.Strengths != "" || s.Weaknesses != "" {
				fmt.Fprintf(&out, " Güçlü: %s Eksik: %s", s.Strengths, s.Weaknesses)
			}
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func (r *round) rejected(team, n int) string {
	var out strings.Builder
	for _, c := range r.checks {
		if int(c.TeamIdx) == team && int(c.Round) == n && (c.Result == "rejected" || c.Result == "unreachable") {
			fmt.Fprintf(&out, "- %s: \"%s\" (%s) %s\n", map[string]string{"rejected": "Kabul edilmedi", "unreachable": "Sayfaya erişilemedi"}[c.Result], c.Claim, c.URL, c.Note)
		}
	}
	return out.String()
}

func (r *round) system(team int, a model.Agent) string {
	return model.Expand(a.Prompt, map[string]string{
		"konu": r.setup.Topic, "baglam": r.setup.Context, "taraf": r.position(team), "tur": fmt.Sprint(r.n),
		"rakip_raporlari": r.opponents(team), "juri_yorumlari": r.juryNotes(r.n - 1), "kullanici_yorumu": r.comment(),
	}) + safety
}

// briefing bir takımın her üyesine verilen ortak bilgidir.
func (r *round) briefing(team int) string {
	var sides strings.Builder
	for _, t := range r.teams {
		mark := ""
		if int(t.Idx) == team {
			mark = " (senin takımın)"
		} else if t.WithdrawnRound != nil {
			mark = " (çekildi)"
		}
		fmt.Fprintf(&sides, "- %s%s: %s\n", t.Name, mark, r.position(int(t.Idx)))
	}
	return section("Münazara konusu", r.setup.Topic) +
		section("Bağlam", r.setup.Context) +
		section("Takımlar", sides.String()) +
		section("Tur", fmt.Sprintf("%d. tur (en fazla %d)", r.n, r.setup.Rules.MaxRounds)) +
		section("Önceki sunumun", clip(r.presentation(team, r.n-1), 12000)) +
		section("Rakiplerin önceki sunumları", r.opponents(team)) +
		section("Jürinin önceki tur yorumları", r.juryNotes(r.n-1)) +
		section("Önceki sunumunda sorunlu bulunan kaynaklar", r.rejected(team, r.n-1)) +
		section("Kullanıcının bu tur için yorumu", r.comment())
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "\n[… kısaltıldı]"
	}
	return s
}

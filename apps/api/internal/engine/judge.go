package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"kolegyum/internal/llm"
	"kolegyum/internal/model"
	"kolegyum/internal/store"
	"kolegyum/internal/webpage"
)

// ---- Kaynak denetimi

func (r *round) auditAll(ctx context.Context, presentations map[int]store.AgentRun) error {
	auditor, auditorErr := Resolve(ctx, r.q, r.box, r.d.UserID, r.setup.Auditor.Model)
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(12)
	for team, p := range presentations {
		claims := extractClaims(p.Report)
		done := 0
		for _, c := range r.checks {
			if int(c.Round) == r.n && int(c.TeamIdx) == team {
				done++
			}
		}
		if done == len(claims) {
			continue
		}
		// Yarım kalmış denetim baştan yapılır.
		if err := r.q.DeleteChecks(ctx, store.DeleteChecksParams{DebateID: r.d.ID, Round: int32(r.n), TeamIdx: int32(team)}); err != nil {
			return errors.Join(err, g.Wait())
		}
		for i, c := range claims {
			g.Go(func() error {
				result, probability, note := "unchecked", (*float64)(nil), ""
				if auditorErr != nil {
					note = auditorErr.Error()
				} else {
					result, probability, note = r.audit(ctx, auditor, team, c)
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				err := r.q.AddCheck(ctx, store.AddCheckParams{DebateID: r.d.ID, Round: int32(r.n), TeamIdx: int32(team), Idx: int32(i),
					Claim: c.text, URL: c.url, Title: c.title, Result: result, Probability: probability, Note: note})
				r.hub.Notify(r.d.ID)
				return err
			})
		}
	}
	return g.Wait()
}

// evidence kaynağın metnini getirir. mcp:// bağlantıları kayıtlı araç sonucudur. Web adresinde ise
// sayfaya, takımın MCP'den aldığı ve o adresi içeren sonuç da eklenir; giriş isteyen sayfalar
// böylece denetlenebilir.
func (r *round) evidence(ctx context.Context, team int, url string) (webpage.Page, error) {
	if id, ok := strings.CutPrefix(url, "mcp://"); ok {
		c, err := r.q.GetToolCall(ctx, store.GetToolCallParams{DebateID: r.d.ID, ID: id, UserID: r.d.UserID})
		if err != nil || c.Failed {
			return webpage.Page{}, errors.New("böyle bir MCP sonucu yok")
		}
		return webpage.Page{Title: c.Server + ": " + c.Tool, Text: c.Result}, nil
	}
	page, err := r.pages.Read(ctx, url)
	c, callErr := r.q.FindToolCall(ctx, store.FindToolCallParams{DebateID: r.d.ID, TeamIdx: int32(team), Text: url})
	if callErr != nil {
		return page, err
	}
	if err != nil {
		return webpage.Page{Title: c.Server + ": " + c.Tool, Text: c.Result}, nil
	}
	page.Text += "\n\n" + c.Result
	return page, nil
}

// audit bir sayfanın iddiayı desteklediğine dair olasılığı (0-100) bulur.
func (r *round) audit(ctx context.Context, t target, team int, c claim) (result string, probability *float64, note string) {
	page, err := r.evidence(ctx, team, c.url)
	if err != nil {
		return "unreachable", nil, err.Error()
	}
	cfg := r.setup.Auditor
	text := webpage.Relevant(page.Text, c.text, 14000)
	var p float64
	if cfg.Kind == model.KindDecision {
		answers, err := r.askDecision(ctx, t, map[string]any{"iddia": c.text, "sayfa_basligi": page.Title, "sayfa_metni": text}, map[string]llm.Question{
			"destekliyor": {Type: "noul", Instructions: cfg.Prompt, Criteria: map[string]string{
				"true": "Sayfa metni iddiayı açıkça destekliyor.", "false": "Sayfa metni iddiayı desteklemiyor, çelişiyor veya bu konuda bir şey söylemiyor."}},
		})
		if err != nil {
			return "unchecked", nil, err.Error()
		}
		p = answers["destekliyor"].Noul * 100
	} else {
		var out struct {
			Probability *float64 `json:"probability"`
			Note        string   `json:"note"`
		}
		user := section("İddia", c.text) + section("Sayfa: "+page.Title, text) +
			"\nSayfanın iddiayı destekleme olasılığını 0-100 arasında ver, notu bir cümleyle yaz. Yalnızca şu JSON'u döndür:\n{\"probability\":0,\"note\":\"...\"}"
		err := r.askJSON(ctx, t, cfg.Prompt+safety, user, auditSchema, func(text string) error {
			out.Probability = nil
			if err := llm.ParseJSON(text, &out); err != nil {
				return err
			}
			if out.Probability == nil || *out.Probability < 0 || *out.Probability > 100 {
				return errors.New(`"probability" 0-100 arasında olmalı`)
			}
			return nil
		})
		if err != nil {
			return "unchecked", nil, err.Error()
		}
		p, note = *out.Probability, out.Note
	}
	if p >= cfg.AcceptLimit {
		return "supported", &p, note
	}
	return "rejected", &p, note
}

// auditNote bir takımın denetim sonucunu jüri için özetler.
func auditNote(checks []store.SourceCheck, team, n int) string {
	count := map[string]int{}
	var bad strings.Builder
	for _, c := range checks {
		if int(c.TeamIdx) != team || int(c.Round) != n {
			continue
		}
		count[c.Result]++
		switch c.Result {
		case "rejected":
			fmt.Fprintf(&bad, "- Kabul edilmedi: \"%s\" (%s)\n", c.Claim, c.URL)
		case "unreachable":
			fmt.Fprintf(&bad, "- Sayfaya erişilemedi, doğrulanamadı: \"%s\" (%s)\n", c.Claim, c.URL)
		}
	}
	if len(count) == 0 {
		return "Sunumda denetlenecek kaynak yok."
	}
	out := fmt.Sprintf("%d kaynak iddiayı destekliyor, %d kaynak desteklemiyor, %d sayfaya erişilemedi.", count["supported"], count["rejected"], count["unreachable"])
	if count["unchecked"] > 0 {
		out += fmt.Sprintf(" %d kaynak teknik nedenle denetlenemedi; bunu takımın aleyhine sayma.", count["unchecked"])
	}
	return out + "\n" + bad.String()
}

// ---- Jüri

type material struct {
	team                          int
	position, presentation, audit string
}

func (r *round) judgeAll(ctx context.Context, active []int, plans map[int]*model.Plan, presentations map[int]store.AgentRun) ([][]model.Score, error) {
	checks, err := r.q.ListChecks(ctx, r.d.ID)
	if err != nil {
		return nil, err
	}
	materials := make([]material, len(active))
	for i, team := range active {
		materials[i] = material{team, plans[team].Position, presentations[team].Report, auditNote(checks, team, r.n)}
	}
	previous := map[int]store.Evaluation{}
	for _, ev := range r.evals {
		if int(ev.Round) == r.n && ev.Status == "done" {
			previous[int(ev.JurorIdx)] = ev
		}
	}
	results := make([][]model.Score, len(r.setup.Jury))
	failures := make([]error, len(r.setup.Jury))
	g, ctx := errgroup.WithContext(ctx)
	for i, juror := range r.setup.Jury {
		if ev, ok := previous[i]; ok {
			results[i] = ev.Scores
			continue
		}
		g.Go(func() error {
			save := func(status string, scores []model.Score, message string) error {
				err := r.q.SetEvaluation(ctx, store.SetEvaluationParams{DebateID: r.d.ID, Round: int32(r.n), JurorIdx: int32(i), Status: status, Scores: orEmpty(scores), Error: message})
				r.hub.Notify(r.d.ID)
				return err
			}
			if err := save("running", nil, ""); err != nil {
				return err
			}
			scores, err := r.judge(ctx, i, juror, materials)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				slog.Warn("jüri üyesi puanlayamadı", "debate", r.d.ID, "juror", juror.Name, "error", err)
				failures[i] = fmt.Errorf("%s: %w", juror.Name, err)
				return save("failed", nil, err.Error())
			}
			finishScores(scores, r.n)
			results[i] = scores
			return save("done", scores, "")
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	// Puanlayamayan üye oylamaya katılmaz; yazılı yorum için en az bir LLM gerekir.
	var out [][]model.Score
	written := false
	for i, scores := range results {
		if scores != nil {
			out = append(out, scores)
			written = written || r.setup.Jury[i].Kind == model.KindChat
		}
	}
	if !written {
		return nil, fmt.Errorf("hiçbir LLM jüri üyesi puanlama yapamadı: %w", errors.Join(failures...))
	}
	return out, nil
}

func (r *round) judge(ctx context.Context, index int, juror model.Juror, materials []material) ([]model.Score, error) {
	t, err := Resolve(ctx, r.q, r.box, r.d.UserID, juror.Model)
	if err != nil {
		return nil, err
	}
	if juror.Kind == model.KindDecision {
		return r.judgeByDecision(ctx, t, juror, materials)
	}
	return r.judgeByLLM(ctx, t, index, juror, materials)
}

func (r *round) judgeByLLM(ctx context.Context, t target, index int, juror model.Juror, materials []material) ([]model.Score, error) {
	// Sıranın puanı etkilememesi için her üye takımları farklı sırayla okur.
	shift := index % len(materials)
	ordered := slices.Concat(materials[shift:], materials[:shift])

	var text strings.Builder
	text.WriteString(section("Münazara konusu", r.setup.Topic) + section("Bağlam", r.setup.Context) + section("Kullanıcının bu tur için yorumu", r.comment()))
	for _, m := range ordered {
		fmt.Fprintf(&text, "\n# Takım %d: %s\nSavunduğu görüş: %s\n\n## Sunum\n%s\n\n## Kaynak denetimi\n%s\n", m.team+1, r.teams[m.team].Name, m.position, clip(m.presentation, 16000), m.audit)
		if gaps := r.previousGaps(m.team, index); gaps != "" {
			fmt.Fprintf(&text, "\n## Önceki turda belirttiğin eksikler\n%s\n", gaps)
		}
	}
	extra, fields := "", ""
	if r.n > 1 {
		extra = "\n- rebuttal (0-25): rakiplerin argümanlarına verilen cevabın gücü\n- gaps (0-15): önceki turda jürinin belirttiği eksiklerin giderilmesi"
		fields = `,"rebuttal":0,"gaps":0`
	}
	text.WriteString("\n" + fmt.Sprintf(juryTask, r.n, extra, fields))

	var scores []model.Score
	err := r.askJSON(ctx, t, r.jurorSystem(juror), text.String(), jurySchema(r.n), func(answer string) error {
		var out struct{ Teams []model.Score }
		if err := llm.ParseJSON(answer, &out); err != nil {
			return err
		}
		scores = nil
		for _, m := range materials {
			i := slices.IndexFunc(out.Teams, func(s model.Score) bool { return s.Team == m.team+1 })
			if i < 0 {
				return fmt.Errorf("Takım %d puanlanmamış", m.team+1)
			}
			s := out.Teams[i]
			if r.n > 1 && (s.Rebuttal == nil || s.Gaps == nil) {
				return errors.New(`"rebuttal" ve "gaps" alanları zorunlu`)
			}
			s.Team = m.team
			scores = append(scores, s)
		}
		if len(out.Teams) != len(materials) {
			return errors.New("her takım tam bir kez yer almalı")
		}
		return nil
	})
	return scores, err
}

func (r *round) jurorSystem(juror model.Juror) string {
	return model.Expand(juror.Prompt, map[string]string{
		"konu": r.setup.Topic, "baglam": r.setup.Context, "tur": fmt.Sprint(r.n), "kullanici_yorumu": r.comment(),
	}) + safety
}

// previousGaps jüri üyesinin önceki turda takım için yazdığı eksikleri döndürür. Üye yorum
// yazmıyorsa (karar modeli, index -1) tüm üyelerin yazdıkları birleştirilir.
func (r *round) previousGaps(team, index int) string {
	var out []string
	for _, ev := range r.evals {
		if int(ev.Round) != r.n-1 || index >= 0 && int(ev.JurorIdx) != index {
			continue
		}
		for _, s := range ev.Scores {
			if s.Team == team && s.Weaknesses != "" {
				out = append(out, s.Weaknesses)
			}
		}
	}
	if len(out) == 0 && index >= 0 && r.n > 1 {
		return r.previousGaps(team, -1)
	}
	return strings.Join(out, "\n")
}

var levels = map[string][]string{
	"argument": {"Argüman yok ya da tutarsız", "Zayıf; büyük mantık boşlukları var", "Makul ama önemli noktalar eksik", "Güçlü ve tutarlı; küçük eksikler var", "Çok güçlü, açık ve eksiksiz"},
	"evidence": {"Kanıt yok ya da kaynaklar reddedilmiş", "Az veya zayıf kanıt", "Temel iddiaların bir kısmı kanıtlı", "Önemli iddiaların çoğu iyi kaynaklarla destekli", "Tüm önemli iddialar güçlü ve doğrulanmış kaynaklarla destekli"},
	"rebuttal": {"Rakiplere cevap yok", "Yüzeysel cevap", "Bazı argümanlara yeterli cevap", "Ana argümanların çoğuna güçlü cevap", "Rakiplerin en güçlü argümanlarını ikna edici biçimde çürütüyor"},
	"gaps":     {"Belirtilen eksikler giderilmemiş", "Çok azı giderilmiş", "Yaklaşık yarısı giderilmiş", "Çoğu giderilmiş", "Tamamı giderilmiş"},
}

var levelQuestions = map[string]string{
	"argument": "Takımın argümanı ne kadar güçlü ve mantıklı?",
	"evidence": "Sunumdaki kanıtlar ne kadar nitelikli ve iddialarla uyumlu?",
	"rebuttal": "Takım, rakiplerin argümanlarına ne kadar iyi cevap vermiş?",
	"gaps":     "Takım, önceki turda jürinin belirttiği eksikleri ne ölçüde gidermiş?",
}

func (r *round) judgeByDecision(ctx context.Context, t target, juror model.Juror, materials []material) ([]model.Score, error) {
	scores := make([]model.Score, len(materials))
	g, ctx := errgroup.WithContext(ctx)
	for i, m := range materials {
		g.Go(func() error {
			state := map[string]any{"konu": r.setup.Topic, "takimin_gorusu": m.position, "sunum": clip(m.presentation, 12000), "kaynak_denetimi": clip(m.audit, 3000)}
			criteria := []string{"argument", "evidence"}
			if r.n > 1 {
				criteria = append(criteria, "rebuttal", "gaps")
				state["onceki_turda_belirtilen_eksikler"] = clip(r.previousGaps(m.team, -1), 3000)
				rivals := map[string]string{}
				for _, o := range materials {
					if o.team != m.team {
						rivals[r.teams[o.team].Name] = clip(o.presentation, 9000/(len(materials)-1))
					}
				}
				state["rakip_sunumlari"] = rivals
			}
			questions := map[string]llm.Question{}
			for _, c := range criteria {
				questions[c] = llm.Question{Type: "score", Instructions: juror.Prompt + "\n\n" + levelQuestions[c], Criteria: levels[c]}
			}
			answers, err := r.askDecision(ctx, t, state, questions)
			if err != nil {
				return err
			}
			points := func(name string, top float64) *float64 {
				v := answers[name].Score / float64(len(levels[name])-1) * top
				return &v
			}
			scores[i] = model.Score{Team: m.team, Argument: *points("argument", maxArgument), Evidence: *points("evidence", maxEvidence)}
			if r.n > 1 {
				scores[i].Rebuttal, scores[i].Gaps = points("rebuttal", maxRebuttal), points("gaps", maxGaps)
			}
			return nil
		})
	}
	return scores, g.Wait()
}

// ---- Nihai açıklama

func (r *round) verdict(ctx context.Context, winner int, reason string) (*model.Verdict, error) {
	var text strings.Builder
	text.WriteString(section("Münazara konusu", r.setup.Topic))
	for _, t := range r.teams {
		body := "Görüşü: " + r.positionBefore(int(t.Idx), r.n+1)
		if t.WithdrawnRound != nil {
			body += fmt.Sprintf("\n%d. turda çekildi. Gerekçesi: %s", *t.WithdrawnRound, t.WithdrawReason)
		}
		last := ""
		for n := r.n; n > 0 && last == ""; n-- {
			last = r.presentation(int(t.Idx), n)
		}
		text.WriteString(section(fmt.Sprintf("Takım %d: %s", t.Idx+1, t.Name), body+"\n\nSon sunumu:\n"+clip(last, 8000)))
	}
	for n := 1; n <= r.n; n++ {
		text.WriteString(section(fmt.Sprintf("%d. tur jüri değerlendirmesi", n), r.juryNotes(n)))
	}
	user := fmt.Sprintf(verdictTask, winner+1, r.teams[winner].Name, endReasons[reason], text.String())

	last := errors.New("LLM jüri üyesi yok")
	for _, juror := range r.setup.Jury {
		if juror.Kind != model.KindChat {
			continue
		}
		t, err := Resolve(ctx, r.q, r.box, r.d.UserID, juror.Model)
		if err != nil {
			last = err
			continue
		}
		var v model.Verdict
		err = r.askJSON(ctx, t, r.jurorSystem(juror), user, verdictSchema, func(answer string) error {
			v = model.Verdict{}
			if err := llm.ParseJSON(answer, &v); err != nil {
				return err
			}
			if v.Why == "" {
				return errors.New(`"why" boş`)
			}
			v.Teams = slices.DeleteFunc(v.Teams, func(t model.TeamVerdict) bool { return t.Team < 1 || t.Team > len(r.teams) })
			for i := range v.Teams {
				v.Teams[i].Team--
			}
			return nil
		})
		if err == nil {
			return &v, nil
		}
		if last = err; ctx.Err() != nil {
			break
		}
	}
	return nil, last
}

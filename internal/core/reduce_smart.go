package core

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"contextgraph/internal/config"
)

// ReduceRaw roteia a redução pelo modo configurado:
//   - "trunc": poda cega por posição (PruneBody), mantida p/ comparação.
//   - "smart" (padrão): M1 dedup lossless + M2 seleção por saliência.
//
// Sempre fail-open: qualquer anomalia devolve o corpo original + false.
func ReduceRaw(raw []byte, r config.Reduce) ([]byte, bool) {
	if !r.Enabled {
		return raw, false
	}
	if strings.ToLower(r.Mode) == "trunc" {
		return PruneBody(raw, r)
	}
	return smartReduce(raw, r)
}

// contentText devolve o texto de uma mensagem, seja string ou array de
// partes multipart (soma os campos "text").
func contentText(c any) string {
	switch v := c.(type) {
	case string:
		return v
	case []any:
		var b strings.Builder
		for _, p := range v {
			switch t := p.(type) {
			case string:
				b.WriteString(t)
			case map[string]any:
				if s, ok := t["text"].(string); ok {
					b.WriteString(s)
				}
			}
		}
		return b.String()
	default:
		b, _ := json.Marshal(c)
		return string(b)
	}
}

// splitUnits divide um texto em unidades determinísticas (linhas; linhas
// longas viram frases). A mesma entrada sempre produz as mesmas unidades.
func splitUnits(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if utf8.RuneCountInString(ln) <= 240 {
			out = append(out, ln)
			continue
		}
		ss := splitSentences(ln)
		if len(ss) == 0 {
			out = append(out, ln)
		} else {
			out = append(out, ss...)
		}
	}
	return out
}

func splitSentences(s string) []string {
	r := []rune(s)
	var out []string
	start := 0
	for i := 0; i < len(r); i++ {
		if r[i] == '.' || r[i] == '!' || r[i] == '?' {
			j := i + 1
			for j < len(r) && (r[j] == ' ' || r[j] == '\t') {
				j++
			}
			if j >= len(r) || (r[j] >= 'A' && r[j] <= 'Z') || (r[j] >= '0' && r[j] <= '9') {
				seg := string(r[start : i+1])
				if strings.TrimSpace(seg) != "" {
					out = append(out, seg)
				}
				start = i + 1
				i = j - 1
			}
		}
	}
	if tail := string(r[start:]); strings.TrimSpace(tail) != "" {
		out = append(out, tail)
	}
	return out
}

// normKey é o fingerprint p/ dedup: minúsculas, sem pontuação/brancos,
// truncado a 48 runas. Repetições (e quase-repetições) caem na mesma chave.
func normKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	k := b.String()
	if rn := []rune(k); len(rn) > 48 {
		k = string(rn[:48])
	}
	return k
}

var stopwords = map[string]bool{
	"de": true, "da": true, "do": true, "das": true, "dos": true,
	"os": true, "as": true, "um": true, "uma": true, "uns": true, "umas": true,
	"em": true, "no": true, "na": true, "nos": true, "nas": true,
	"por": true, "para": true, "que": true, "não": true, "nao": true,
	"e": true, "ou": true, "se": true, "ao": true, "aos": true,
	"the": true, "and": true, "for": true, "with": true, "this": true,
	"that": true, "are": true, "was": true, "were": true, "will": true,
	"you": true, "your": true, "have": true, "has": true, "from": true,
}

// extractTerms devolve os termos (>=3 chars, sem stopwords) de um texto,
// em ordem de ocorrência.
func extractTerms(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		t := strings.ToLower(cur.String())
		cur.Reset()
		if len([]rune(t)) >= 3 && !stopwords[t] {
			out = append(out, t)
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

// computeIDF calcula idf determinístico (smoothed) sobre um corpus de unidades.
func computeIDF(corpus []string) map[string]float64 {
	df := map[string]int{}
	for _, u := range corpus {
		seen := map[string]bool{}
		for _, t := range extractTerms(u) {
			if !seen[t] {
				seen[t] = true
				df[t]++
			}
		}
	}
	n := float64(len(corpus))
	idf := make(map[string]float64, len(df))
	for t, d := range df {
		idf[t] = math.Log((n+1)/(float64(d)+1)) + 1
	}
	return idf
}

// salience mede o valor informativo de uma unidade: soma dos idf dos termos
// distintos, suavizada pelo tamanho (log), para não privilegiar bloco enorme.
func salience(text string, idf map[string]float64) float64 {
	distinct := map[string]bool{}
	sum := 0.0
	for _, t := range extractTerms(text) {
		if !distinct[t] {
			distinct[t] = true
			sum += idf[t]
		}
	}
	return (1 + sum) / math.Log1p(float64(utf8.RuneCountInString(text)))
}

// smartReduce aplica M1 (dedup lossless) + M2 (saliência) no contexto antigo,
// respeitando o orçamento derivado de Percent. Determinístico: mesma entrada
// + config -> mesma saída (ordem total: saliência desc, recência, posição).
func smartReduce(raw []byte, r config.Reduce) ([]byte, bool) {
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return raw, false
	}
	msgsAny, ok := body["messages"].([]any)
	if !ok || len(msgsAny) == 0 {
		return raw, false
	}

	type info struct {
		text  string
		mass  int
		nsPos int    // -1 se system
		resID string // tool_call_id (mensagens role:"tool")
	}
	infos := make([]info, len(msgsAny))
	total := 0
	nsCount := 0
	for i, a := range msgsAny {
		mm, ok := a.(map[string]any)
		if !ok {
			return raw, false
		}
		text := contentText(mm["content"])
		role, _ := mm["role"].(string)
		mass := messageMass(mm)
		var resID string
		if role == "tool" {
			resID = toolResultID(mm)
		}
		if role != "system" {
			infos[i] = info{text: text, mass: mass, nsPos: nsCount, resID: resID}
			nsCount++
		} else {
			infos[i] = info{text: text, mass: mass, nsPos: -1, resID: resID}
		}
		total += mass
	}
	if estimativaTokens(raw, body, total, r) <= r.ThresholdTokens {
		return raw, false // prompt curto
	}
	target := int(float64(total) * float64(100-r.Percent) / 100.0)

	isProtected := func(i int) bool {
		if infos[i].nsPos < 0 {
			return r.KeepSystem
		}
		if r.KeepRecent <= 0 {
			return false
		}
		return infos[i].nsPos >= nsCount-r.KeepRecent
	}

	protectedMass := 0
	oldIdx := []int{}
	for i := range infos {
		if isProtected(i) {
			protectedMass += infos[i].mass
		} else {
			oldIdx = append(oldIdx, i)
		}
	}
	oldTotal := total - protectedMass
	oldBudget := target - protectedMass
	if oldBudget < 0 {
		oldBudget = 0
	}
	if oldBudget >= oldTotal || len(oldIdx) == 0 {
		return raw, false // orçamento cobre tudo (nada a cortar)
	}

	// corpus p/ IDF: unidades de todas as mensagens
	var corpus []string
	for i := range infos {
		corpus = append(corpus, splitUnits(infos[i].text)...)
	}
	idf := computeIDF(corpus)

	// M1: unidades antigas com dedup keep-first (seed = unidades protegidas)
	type ou struct {
		msgIdx int
		text   string
		mass   int
		key    string
		score  float64
	}
	seen := map[string]bool{}
	for i := range infos {
		if isProtected(i) {
			for _, u := range splitUnits(infos[i].text) {
				seen[normKey(u)] = true
			}
		}
	}
	keptOld := []ou{}
	for _, mi := range oldIdx {
		for _, utext := range splitUnits(infos[mi].text) {
			utext = strings.TrimSpace(utext)
			if utext == "" {
				continue
			}
			key := normKey(utext)
			if seen[key] { // repetição -> descarta (lossless)
				continue
			}
			seen[key] = true
			keptOld = append(keptOld, ou{mi, utext, utf8.RuneCountInString(utext), key, salience(utext, idf)})
		}
	}

	// M2: ordena por saliência desc (ties: mais recente, então posição)
	order := make([]int, len(keptOld))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		pa, pb := keptOld[order[a]], keptOld[order[b]]
		if pa.score != pb.score {
			return pa.score > pb.score
		}
		if order[a] != order[b] {
			return order[a] > order[b] // mais recente primeiro
		}
		return order[a] < order[b]
	})

	// Preenchimento em duas fases:
	//  A) recência — reserva uma fração (Recency) do orçamento para o mais
	//     recente (por posição), garantindo que a instrução atual sobreviva
	//     mesmo com keep_recent=0;
	//  B) saliência — completa o resto com o mais informativo.
	n := len(keptOld)
	reservFrac := r.Recency
	if reservFrac < 0 {
		reservFrac = 0
	}
	if reservFrac > 0.95 {
		reservFrac = 0.95
	}
	reserveMass := int(float64(oldBudget) * reservFrac)
	salMass := oldBudget - reserveMass

	// A4: guarda de saliência — o fato de topo (maior score) não é truncado
	// se restaria menos da metade dele: é descartado inteiro e unidades
	// menores enchem o orçamento. Meio-fato do fato mais informativo é
	// pior que ausência; a regra é determinística (só depende de ordem e
	// massas já calculadas).
	var topIdx = -1
	if n > 0 {
		topIdx = order[0]
	}

	selected := map[int]bool{}
	cut := map[int]int{} // idx -> runas a manter (0/ausente = inteiro)

	// fase A (recência): mais recente -> mais antigo
	remA := reserveMass
	for idx := n - 1; idx >= 0; idx-- {
		u := keptOld[idx]
		switch {
		case u.mass <= remA:
			selected[idx] = true
			remA -= u.mass
		case remA > 0 && !(idx == topIdx && remA*2 < u.mass):
			selected[idx] = true
			cut[idx] = remA
			remA = 0
		}
	}

	// fase B (saliência): ordena o resto por saliência desc
	remB := salMass
	for _, idx := range order {
		if selected[idx] {
			continue // já protegido pela recência
		}
		u := keptOld[idx]
		switch {
		case u.mass <= remB:
			selected[idx] = true
			remB -= u.mass
		case remB > 0 && !(idx == topIdx && remB*2 < u.mass):
			selected[idx] = true
			cut[idx] = remB
			remB = 0
		}
	}

	// reordena de volta à ordem original dentro de cada mensagem
	byMsg := map[int][]int{}
	for i := range keptOld {
		if !selected[i] {
			continue
		}
		byMsg[keptOld[i].msgIdx] = append(byMsg[keptOld[i].msgIdx], i)
	}

	// RN-A1: estrutura da chamada de tool. Um tool_call só é mantido se o seu
	// tool result sobreviveu (tem >=1 unidade); e a mensagem assistant que
	// carrega tool_calls permanece se pelo menos um call é mantido — mesmo sem
	// unidades próprias (content vazio), para não pendurar a referência.
	resultKept := map[int]bool{}
	for mi, kept := range byMsg {
		if len(kept) > 0 {
			resultKept[mi] = true
		}
	}
	callToResult := map[string]int{}
	for i := range infos {
		if infos[i].resID != "" {
			callToResult[infos[i].resID] = i
		}
	}

	newMsgs := make([]any, 0, len(infos))
	for i := range infos {
		if isProtected(i) {
			newMsgs = append(newMsgs, msgsAny[i])
			continue
		}
		orig := msgsAny[i].(map[string]any)
		kept, hasUnits := byMsg[i]

		keptToolCalls := []any{}
		if tcs, ok := orig["tool_calls"].([]any); ok {
			for _, tc := range tcs {
				tcm, ok := tc.(map[string]any)
				if !ok {
					continue
				}
				cid, _ := tcm["id"].(string)
				ri, exists := callToResult[cid]
				if exists && resultKept[ri] {
					keptToolCalls = append(keptToolCalls, tc)
				}
			}
		}
		if !hasUnits && len(keptToolCalls) == 0 {
			continue // sem unidades nem calls válidas: descarta a mensagem
		}

		nm := make(map[string]any, len(orig))
		for k, v := range orig {
			nm[k] = v
		}
		if hasUnits {
			var sb strings.Builder
			for j, oi := range kept {
				t := keptOld[oi].text
				if c, ok := cut[oi]; ok && c > 0 && c < keptOld[oi].mass {
					t = truncateWord(t, c)
				}
				if j > 0 {
					sb.WriteString("\n")
				}
				sb.WriteString(t)
			}
			nm["content"] = sb.String()
		} else {
			nm["content"] = "" // mantida pela estrutura do call; content esvaziado
		}
		if len(keptToolCalls) > 0 {
			nm["tool_calls"] = keptToolCalls
		} else {
			delete(nm, "tool_calls")
		}
		newMsgs = append(newMsgs, nm)
	}

	body["messages"] = reconcileToolRefs(newMsgs)
	out, err := json.Marshal(body)
	if err != nil {
		return raw, false
	}
	if string(out) == string(raw) {
		return raw, false
	}
	return out, true
}

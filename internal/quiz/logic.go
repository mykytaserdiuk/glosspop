package quiz

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"glosspop/internal/settings"
)

// newCardShare is the chance to introduce a new concept when known
// concepts are available as well.
const newCardShare = 1.0 / 3

// maxAge caps how much "not seen for a long time" raises a weight.
const maxAge = 7 * 24 * time.Hour

// eligible reports whether c can be asked in mode.
func eligible(c Concept, mode Mode) bool {
	if len(c.TargetTerms) == 0 {
		return false
	}
	switch mode {
	case ModeTranslate:
		return len(c.SourceTerms) > 0
	case ModeImage:
		return c.ImagePath != ""
	default:
		return false
	}
}

// optionKey identifies what the user sees for c as an option, used to keep
// options distinct.
func optionKey(c Concept, mode Mode) string {
	if mode == ModeImage {
		return c.ImagePath
	}
	return normalize(c.SourceTerms[0])
}

func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// isPreposition reports whether c asks a verb with its preposition.
func isPreposition(c Candidate) bool { return hasPreposition(c.Concept) }

func hasPreposition(c Concept) bool { return slices.Contains(c.Tags, TagPreposition) }

// chooseKind narrows the candidates to verbs with prepositions (with a
// chance of sharePercent) or to the other words. The kind is drawn from
// every eligible candidate, so a share of 100 % keeps asking verbs with
// prepositions even while all of them are new, recently shown or waiting in
// the failed list. If only one kind exists, no random number is drawn.
func chooseKind(cs []Candidate, sharePercent int, rng *rand.Rand) (chosen, other []Candidate) {
	prep, rest := split(cs, isPreposition)
	if len(prep) == 0 || len(rest) == 0 {
		return cs, nil
	}
	if rng.IntN(100) < sharePercent {
		return prep, rest
	}
	return rest, prep
}

func split(cs []Candidate, pred func(Candidate) bool) (yes, no []Candidate) {
	for _, c := range cs {
		if pred(c) {
			yes = append(yes, c)
		} else {
			no = append(no, c)
		}
	}
	return yes, no
}

type selectInput struct {
	Candidates  []Candidate // eligible concepts, ordered by ID
	Failed      []FailedEntry
	AnsweredSeq int64
	NewToday    int
	Recent      []int64 // most recent first
	Cfg         Config
	Now         time.Time
}

type selection struct {
	Candidate Candidate
	IsRepeat  bool
}

// selectNext picks the concept for the next card:
//  1. the oldest due entry of the failed list, unless it was among the last
//     Cfg.RetryAfter cards (a due card that was dismissed stays due),
//  2. otherwise a concept of one kind: when verbs with prepositions and other
//     words are both eligible, the kind is drawn with
//     Cfg.PrepositionSharePercent; within it a new concept (deck order,
//     within the daily limit) or a known concept chosen by weight, avoiding
//     recent and not-yet-due failed ones,
//  3. otherwise the same for the other kind, so a recent concept is not
//     repeated while a word of the other kind is still fresh,
//  4. otherwise, if every known concept was shown recently and Cfg.NewPerDay
//     is above 0, a new concept beyond the daily limit (deck order, drawn
//     kind first): a new word beats repeating a recent one,
//  5. otherwise anything except the last concept, the ones shown longest ago
//     first and regardless of kind, so a card still appears in small decks
//     and the few known words take turns.
//
// A share of 0 or 100 % keeps the old order (drawn kind with its fallback
// first, then the other kind), because it asks for one kind only.
func selectNext(in selectInput, rng *rand.Rand) (selection, bool) {
	if len(in.Candidates) == 0 {
		return selection{}, false
	}
	byID := make(map[int64]Candidate, len(in.Candidates))
	for _, c := range in.Candidates {
		byID[c.ID] = c
	}

	// 1. Due failed cards. Esc and timeout leave a due card due, so it skips
	// the last RetryAfter cards: otherwise a dismissed card would come back
	// after a single other card, again and again.
	gapN := max(min(in.Cfg.RetryAfter, len(in.Candidates)-1, len(in.Recent)), min(1, len(in.Recent)))
	justShown := make(map[int64]bool, gapN)
	for _, id := range in.Recent[:gapN] {
		justShown[id] = true
	}
	var due []FailedEntry
	failed := make(map[int64]bool, len(in.Failed))
	for _, f := range in.Failed {
		failed[f.ConceptID] = true
		if _, ok := byID[f.ConceptID]; ok && f.DueSeq <= in.AnsweredSeq && !justShown[f.ConceptID] {
			due = append(due, f)
		}
	}
	if len(due) > 0 {
		slices.SortFunc(due, func(a, b FailedEntry) int {
			return cmp.Or(
				cmp.Compare(a.DueSeq, b.DueSeq),
				a.AddedAt.Compare(b.AddedAt),
				cmp.Compare(a.ConceptID, b.ConceptID),
			)
		})
		return selection{Candidate: byID[due[0].ConceptID], IsRepeat: true}, true
	}

	bufN := max(min(in.Cfg.RecentBuffer, len(in.Candidates)-1, len(in.Recent)), 0)
	recent := make(map[int64]bool, bufN)
	for _, id := range in.Recent[:bufN] {
		recent[id] = true
	}
	newAllowed := in.NewToday < in.Cfg.NewPerDay

	share := in.Cfg.PrepositionSharePercent
	chosen, other := chooseKind(in.Candidates, share, rng)
	pools := [][]Candidate{chosen, other}
	if share <= 0 || share >= 100 {
		// A share of 0 or 100 % asks for one kind only: stay within it,
		// even if that means repeating a recent concept.
		for _, pool := range pools {
			if c, ok := pickFresh(pool, failed, recent, newAllowed, in.Now, rng); ok {
				return selection{Candidate: c}, true
			}
			if c, ok := pickBeyondLimit(pool, pool, recent, in.Cfg.NewPerDay); ok {
				return selection{Candidate: c}, true
			}
			if c, ok := pickFallback(pool, in.Recent, newAllowed, in.Now, rng); ok {
				return selection{Candidate: c}, true
			}
		}
		return selection{}, false
	}
	// Otherwise the recent buffer outranks the kind: a concept of the other
	// kind that was not shown recently beats repeating one of the drawn kind.
	for _, pool := range pools {
		if c, ok := pickFresh(pool, failed, recent, newAllowed, in.Now, rng); ok {
			return selection{Candidate: c}, true
		}
	}
	for _, pool := range pools {
		if c, ok := pickBeyondLimit(pool, in.Candidates, recent, in.Cfg.NewPerDay); ok {
			return selection{Candidate: c}, true
		}
	}
	// The fallback looks at both kinds at once: with a single known verb
	// with a preposition, "drawn kind first" would ask it every other card.
	if c, ok := pickFallback(in.Candidates, in.Recent, newAllowed, in.Now, rng); ok {
		return selection{Candidate: c}, true
	}
	return selection{}, false
}

// pickFresh chooses a concept of one kind: a new concept (deck order, only if
// newAllowed) or a known one by weight, skipping failed and recent concepts.
func pickFresh(pool []Candidate, failed, recent map[int64]bool, newAllowed bool, now time.Time, rng *rand.Rand) (Candidate, bool) {
	var news, known []Candidate
	for _, c := range pool {
		if failed[c.ID] || recent[c.ID] {
			continue
		}
		if c.Stats.Shown == 0 {
			if newAllowed {
				news = append(news, c)
			}
			continue
		}
		known = append(known, c)
	}
	if len(news) > 0 && (len(known) == 0 || rng.Float64() < newCardShare) {
		return slices.MinFunc(news, byConceptID), true
	}
	if len(known) > 0 {
		return weightedPick(known, now, rng), true
	}
	return Candidate{}, false
}

// pickBeyondLimit returns the first new concept of pool (deck order) when
// every known concept of scope is recent, even if the daily limit for new
// words is reached: otherwise a recent word would come back. A concept
// outside the buffer, also a failed one that is not due yet, still counts as
// not recent, so the known words never shrink below the buffer and the
// limit only gives way while the known words are fewer than the buffer.
// newPerDay 0 asks for no new words at all, and without any known concept
// the limit holds as well (ErrDailyLimit).
func pickBeyondLimit(pool, scope []Candidate, recent map[int64]bool, newPerDay int) (Candidate, bool) {
	if newPerDay <= 0 {
		return Candidate{}, false
	}
	anyKnown := false
	for _, c := range scope {
		if c.Stats.Shown == 0 {
			continue
		}
		if !recent[c.ID] {
			return Candidate{}, false
		}
		anyKnown = true
	}
	if !anyKnown {
		return Candidate{}, false
	}
	news := slices.DeleteFunc(slices.Clone(pool), func(c Candidate) bool { return c.Stats.Shown > 0 })
	if len(news) == 0 {
		return Candidate{}, false
	}
	return slices.MinFunc(news, byConceptID), true
}

// pickFallback ignores the recent buffer and the failed list, but never
// repeats the last concept and respects the daily limit for new ones. It
// prefers what was shown longest ago: concepts outside recent (most recent
// first), else the older half of those in it. So once the daily limit holds
// new words back, the few known ones take turns instead of returning after
// one or two cards.
func pickFallback(pool []Candidate, recent []int64, newAllowed bool, now time.Time, rng *rand.Rand) (Candidate, bool) {
	pos := make(map[int64]int, len(recent))
	for i, id := range recent {
		if _, ok := pos[id]; !ok {
			pos[id] = i
		}
	}
	var old, seen []Candidate
	for _, c := range pool {
		if (len(recent) > 0 && c.ID == recent[0]) || (c.Stats.Shown == 0 && !newAllowed) {
			continue
		}
		if _, ok := pos[c.ID]; ok {
			seen = append(seen, c)
		} else {
			old = append(old, c)
		}
	}
	if len(old) > 0 {
		return weightedPick(old, now, rng), true
	}
	if len(seen) == 0 {
		return Candidate{}, false
	}
	slices.SortFunc(seen, func(a, b Candidate) int { return cmp.Compare(pos[b.ID], pos[a.ID]) })
	return weightedPick(seen[:(len(seen)+1)/2], now, rng), true
}

func byConceptID(a, b Candidate) int { return cmp.Compare(a.ID, b.ID) }

// weight is higher for concepts with more wrong answers and for concepts
// not seen for a long time.
func weight(c Candidate, now time.Time) float64 {
	errRate := 0.0
	if answered := c.Stats.Correct + c.Stats.Wrong; answered > 0 {
		errRate = float64(c.Stats.Wrong) / float64(answered)
	}
	age := maxAge
	if !c.Stats.LastShownAt.IsZero() {
		age = min(max(now.Sub(c.Stats.LastShownAt), 0), maxAge)
	}
	return (1 + 4*errRate) * (1 + age.Hours()/24)
}

func weightedPick(cs []Candidate, now time.Time, rng *rand.Rand) Candidate {
	ws := make([]float64, len(cs))
	total := 0.0
	for i, c := range cs {
		ws[i] = weight(c, now)
		total += ws[i]
	}
	r := rng.Float64() * total
	for i, w := range ws {
		if r < w {
			return cs[i]
		}
		r -= w
	}
	return cs[len(cs)-1]
}

// pickDistractors returns up to n wrong options for target. It prefers
// concepts of the same kind (verb with a preposition or not), then with the
// same part of speech and from the same deck, never
// offers a synonym of the right answer, never offers a concept whose
// target word equals the asked word (homonyms), and keeps options distinct.
func pickDistractors(target Candidate, pool []Candidate, mode Mode, n int, rng *rand.Rand) []Candidate {
	if n <= 0 {
		return nil
	}
	forbidden := map[string]bool{optionKey(target.Concept, mode): true}
	if mode == ModeTranslate {
		for _, t := range target.SourceTerms {
			forbidden[normalize(t)] = true
		}
	}
	asked := make(map[string]bool, len(target.TargetTerms))
	for _, t := range target.TargetTerms {
		asked[normalize(t)] = true
	}

	tiers := make([][]Candidate, 8)
	for _, c := range pool {
		if c.ID == target.ID || !eligible(c.Concept, mode) {
			continue
		}
		tier := distractorTier(target.Concept, c.Concept)
		tiers[tier] = append(tiers[tier], c)
	}

	used := map[string]bool{}
	out := make([]Candidate, 0, n)
	for _, tier := range tiers {
		rng.Shuffle(len(tier), func(i, j int) { tier[i], tier[j] = tier[j], tier[i] })
		for _, c := range tier {
			key := optionKey(c.Concept, mode)
			if forbidden[key] || used[key] || sharesTerm(c.TargetTerms, asked) {
				continue
			}
			used[key] = true
			out = append(out, c)
			if len(out) == n {
				return out
			}
		}
	}
	return out
}

// distractorTier: 0 = same POS and deck, 1 = same POS, 2 = same deck, 3 = rest,
// each among concepts of the same kind as target (verb with a preposition or
// not); concepts of the other kind follow in tiers 4–7. A verb without a
// preposition so gets no "чекати на" while other words are left, and a verb
// with a preposition no option that gives itself away by lacking one.
func distractorTier(target, c Concept) int {
	samePOS := target.POS != "" && c.POS == target.POS
	sameDeck := c.DeckID == target.DeckID
	tier := 3
	switch {
	case samePOS && sameDeck:
		tier = 0
	case samePOS:
		tier = 1
	case sameDeck:
		tier = 2
	}
	if hasPreposition(c) != hasPreposition(target) {
		tier += 4
	}
	return tier
}

func sharesTerm(terms []string, set map[string]bool) bool {
	for _, t := range terms {
		if set[normalize(t)] {
			return true
		}
	}
	return false
}

// nextFailed computes the new failed-list state of a concept after an
// answer. cur is the current entry or nil.
func nextFailed(cur *FailedEntry, conceptID int64, correct bool, newSeq int64, now time.Time, cfg Config) (FailedAction, FailedEntry) {
	if !correct {
		e := FailedEntry{
			ConceptID: conceptID,
			DueSeq:    newSeq + int64(cfg.RetryAfter),
			AddedAt:   now,
		}
		if cur != nil {
			e.AddedAt = cur.AddedAt
		}
		return FailedUpsert, e
	}
	if cur == nil {
		return FailedKeep, FailedEntry{}
	}
	// Shown before it was due (fallback or a preposition share that keeps a
	// failed verb in play): a correct answer is not the repetition and
	// leaves the entry as it is. newSeq-1 is the counter the card was
	// picked at.
	if cur.DueSeq >= newSeq {
		return FailedKeep, FailedEntry{}
	}
	streak := cur.CorrectStreak + 1
	if streak >= cfg.RetryStreakToClear {
		return FailedDelete, FailedEntry{}
	}
	return FailedUpsert, FailedEntry{
		ConceptID:     conceptID,
		DueSeq:        newSeq + int64(cfg.RetryAfter),
		CorrectStreak: streak,
		AddedAt:       cur.AddedAt,
	}
}

// modeOrder returns the card types to try, most wanted first.
func modeOrder(cfg Config, rng *rand.Rand) []Mode {
	switch cfg.Modes {
	case settings.ModesImage:
		return []Mode{ModeImage}
	case settings.ModesMix:
		if rng.IntN(100) < cfg.ImageSharePercent {
			return []Mode{ModeImage, ModeTranslate}
		}
		return []Mode{ModeTranslate, ModeImage}
	default:
		return []Mode{ModeTranslate}
	}
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

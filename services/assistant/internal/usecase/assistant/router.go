package assistant

import (
	"strings"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/domain/assistant"
)

// consultMarkers are the RU phrases that signal a consultation need (the
// model should reason, not just search).
var consultMarkers = []string{
	"подбери", "подбрать", "собери", "собрать", "сравни", "сравнить",
	"что лучше", "что посоветуешь", "посоветуй", "помоги выбрать",
	"какой выбрать", "стоит ли", "успеет ли", "подойдёт ли", "подойдет ли",
	"совместим", "потянет", "для сборки", "для игр", "для монтажа",
	"для работы", "для программирования",
}

// searchMarkers are the RU verbs/phrases that signal a plain search ("give
// me the list") — T0 answers those without an LLM.
var searchMarkers = []string{
	"найди", "найдите", "покажи", "покажите", "какие есть", "есть ли",
	"ищу", "в продаже", "сколько стоит", "цена на",
}

// RouteTier resolves the requested tier. Explicit choices win (SMART is
// served as STANDARD in phase 1 — reported via the resolved tier);
// TIER_AUTO applies the heuristics: consultation-flavoured or ambiguous
// messages go to the model (T1), obvious list-the-goods messages stay on
// the fast T0 path.
func RouteTier(requested assistant.Tier, message string) (resolved assistant.Tier, reason string) {
	switch requested {
	case assistant.TierFast:
		return assistant.TierFast, "explicit"
	case assistant.TierStandard:
		return assistant.TierStandard, "explicit"
	case assistant.TierSmart:
		// Phase 1 has no agentic loop yet; T1 answers and the notice says so.
		return assistant.TierStandard, "smart-in-phase-2"
	default:
		if looksLikeSearch(message) {
			return assistant.TierFast, "auto-search"
		}
		return assistant.TierStandard, "auto-consult"
	}
}

func looksLikeSearch(message string) bool {
	lower := strings.ToLower(message)
	for _, m := range consultMarkers {
		if strings.Contains(lower, m) {
			return false
		}
	}
	for _, m := range searchMarkers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

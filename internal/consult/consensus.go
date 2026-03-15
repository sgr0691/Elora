package consult

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/agentbox/elora/internal/types"
)

func CalculateConsensus(ctx context.Context, providers []types.Provider) types.Consensus {
	consensus := types.Consensus{
		AgreedActions: []string{},
		Disagreements: []string{},
	}

	if len(providers) == 0 {
		return consensus
	}

	successfulProviders := filterSuccessful(providers)
	if len(successfulProviders) == 0 {
		consensus.Score = 0
		return consensus
	}

	if len(successfulProviders) == 1 {
		consensus.Score = 1.0
		if successfulProviders[0].Proposal != nil {
			consensus.AgreedActions = extractActions(successfulProviders[0].Proposal.Summary)
		}
		return consensus
	}

	summaries := extractSummaries(successfulProviders)
	consensusAgreedActions := findConsensusActions(summaries)

	consensus.AgreedActions = consensusAgreedActions

	disagreements := identifyDisagreements(summaries)
	consensus.Disagreements = disagreements

	summarySimilarity := calculateSummarySimilarity(summaries)
	patchSimilarity := calculatePatchSimilarity(successfulProviders)

	consensus.Score = (summarySimilarity + patchSimilarity) / 2.0

	return consensus
}

func findConsensusActions(summaries []string) []string {
	if len(summaries) == 0 {
		return []string{}
	}

	actionWords := []string{"fix", "update", "change", "modify", "remove", "add", "create", "delete", "patch"}
	actionCounts := make(map[string]int)

	for _, summary := range summaries {
		lower := strings.ToLower(summary)
		words := strings.Fields(lower)

		for _, word := range words {
			for _, action := range actionWords {
				if strings.Contains(word, action) {
					actionCounts[word]++
				}
			}
		}
	}

	threshold := len(summaries) / 2
	if threshold == 0 {
		threshold = 1
	}

	var consensusActions []string
	for action, count := range actionCounts {
		if count >= threshold {
			consensusActions = append(consensusActions, action)
		}
	}

	return consensusActions
}

func extractActions(summary string) []string {
	var actions []string
	keywords := []string{"fix", "update", "change", "modify", "remove", "add", "create", "delete", "patch", "refactor"}

	lower := strings.ToLower(summary)
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			actions = append(actions, kw)
		}
	}

	return actions
}

func filterSuccessful(providers []types.Provider) []types.Provider {
	var successful []types.Provider
	for _, p := range providers {
		if p.Status == "success" && p.Proposal != nil {
			successful = append(successful, p)
		}
	}
	return successful
}

func extractSummaries(providers []types.Provider) []string {
	summaries := make([]string, len(providers))
	for i, p := range providers {
		if p.Proposal != nil {
			summaries[i] = normalizeText(p.Proposal.Summary)
		}
	}
	return summaries
}

func normalizeText(text string) string {
	text = strings.ToLower(text)
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\t", " ")
	text = strings.Join(strings.Fields(text), " ")
	return text
}

func findAgreedActions(summaries []string) []string {
	if len(summaries) < 2 {
		return extractActions(strings.Join(summaries, " "))
	}

	var allActions [][]string
	for _, s := range summaries {
		allActions = append(allActions, extractActions(s))
	}

	if len(allActions) == 0 {
		return []string{}
	}

	actionCounts := make(map[string]int)
	for _, actions := range allActions {
		seen := make(map[string]bool)
		for _, a := range actions {
			if !seen[a] {
				actionCounts[a]++
				seen[a] = true
			}
		}
	}

	threshold := len(allActions)
	var agreed []string
	for action, count := range actionCounts {
		if count >= threshold {
			agreed = append(agreed, action)
		}
	}

	return agreed
}

func identifyDisagreements(summaries []string) []string {
	if len(summaries) < 2 {
		return []string{}
	}

	var disagreements []string

	keywords := []string{"fix", "bug", "error", "issue", "problem", "security", "performance", "refactor", "improve"}
	keywordPositions := make(map[string][]int)

	for _, summary := range summaries {
		lower := strings.ToLower(summary)
		for _, kw := range keywords {
			if strings.Contains(lower, kw) {
				keywordPositions[kw] = append(keywordPositions[kw], strings.Index(lower, kw))
			}
		}
	}

	for kw, positions := range keywordPositions {
		if len(positions) > 0 {
			variance := calculateVariance(positions)
			if variance > 10 {
				disagreements = append(disagreements, fmt.Sprintf("Position variance for '%s' is high", kw))
			}
		}
	}

	uniqueSummaries := uniqueStrings(summaries)
	if len(uniqueSummaries) > len(summaries)/2 {
		disagreements = append(disagreements, "High diversity in provider summaries suggests disagreement")
	}

	return disagreements
}

func calculateVariance(values []int) float64 {
	if len(values) == 0 {
		return 0
	}

	mean := float64(sumInts(values)) / float64(len(values))

	var sumSquares float64
	for _, v := range values {
		diff := float64(v) - mean
		sumSquares += diff * diff
	}

	return sumSquares / float64(len(values))
}

func sumInts(values []int) int {
	sum := 0
	for _, v := range values {
		sum += v
	}
	return sum
}

func uniqueStrings(strs []string) []string {
	seen := make(map[string]bool)
	var unique []string

	for _, s := range strs {
		if !seen[s] {
			seen[s] = true
			unique = append(unique, s)
		}
	}

	return unique
}

func calculateSummarySimilarity(summaries []string) float64 {
	if len(summaries) < 2 {
		return 1.0
	}

	var totalSimilarity float64
	pairs := 0

	for i := 0; i < len(summaries); i++ {
		for j := i + 1; j < len(summaries); j++ {
			sim := textSimilarity(summaries[i], summaries[j])
			totalSimilarity += sim
			pairs++
		}
	}

	if pairs == 0 {
		return 1.0
	}

	return totalSimilarity / float64(pairs)
}

func calculatePatchSimilarity(providers []types.Provider) float64 {
	patches := make([]string, 0, len(providers))
	for _, p := range providers {
		if p.Proposal != nil && p.Proposal.Patch != "" {
			patches = append(patches, normalizePatch(p.Proposal.Patch))
		}
	}

	if len(patches) < 2 {
		return 1.0
	}

	var totalSimilarity float64
	pairs := 0

	for i := 0; i < len(patches); i++ {
		for j := i + 1; j < len(patches); j++ {
			sim := textSimilarity(patches[i], patches[j])
			totalSimilarity += sim
			pairs++
		}
	}

	if pairs == 0 {
		return 1.0
	}

	return totalSimilarity / float64(pairs)
}

func normalizePatch(patch string) string {
	lines := strings.Split(patch, "\n")
	var normalized []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "+++") && !strings.HasPrefix(line, "---") {
			normalized = append(normalized, line)
		}
	}
	return strings.Join(normalized, "\n")
}

func textSimilarity(s1, s2 string) float64 {
	if s1 == s2 {
		return 1.0
	}

	if s1 == "" || s2 == "" {
		return 0.0
	}

	words1 := strings.Fields(s1)
	words2 := strings.Fields(s2)

	wordSet1 := make(map[string]bool)
	wordSet2 := make(map[string]bool)

	for _, w := range words1 {
		wordSet1[w] = true
	}
	for _, w := range words2 {
		wordSet2[w] = true
	}

	intersection := 0
	for w := range wordSet1 {
		if wordSet2[w] {
			intersection++
		}
	}

	union := len(wordSet1) + len(wordSet2) - intersection

	if union == 0 {
		return 0.0
	}

	return float64(intersection) / float64(union)
}

func Synthesize(ctx context.Context, providers []types.Provider, consensus types.Consensus) types.Synthesis {
	synthesis := types.Synthesis{
		RecommendedNextStep: "",
		Confidence:          0.0,
	}

	successful := filterSuccessful(providers)
	if len(successful) == 0 {
		synthesis.RecommendedNextStep = "No successful provider responses to synthesize"
		synthesis.Confidence = 0.0
		return synthesis
	}

	synthesis.Confidence = consensus.Score

	if consensus.Score >= 0.8 {
		synthesis.RecommendedNextStep = "High consensus: proceed with agreed actions"
	} else if consensus.Score >= 0.5 {
		if len(consensus.Disagreements) > 0 {
			synthesis.RecommendedNextStep = "Moderate consensus: review disagreements and resolve manually"
		} else {
			synthesis.RecommendedNextStep = "Moderate consensus: proceed with caution and monitor"
		}
	} else {
		synthesis.RecommendedNextStep = "Low consensus: requires human review before proceeding"
	}

	if len(consensus.AgreedActions) > 0 {
		actions := strings.Join(consensusAgreedActionsSummary(consensus), ", ")
		synthesis.RecommendedNextStep += fmt.Sprintf(". Agreed actions: %s", actions)
	}

	return synthesis
}

func consensusAgreedActionsSummary(consensus types.Consensus) []string {
	if len(consensus.AgreedActions) == 0 {
		return []string{"none"}
	}

	seen := make(map[string]bool)
	var unique []string
	for _, a := range consensusAgreedActionsSummary(consensus) {
		if !seen[a] {
			seen[a] = true
			unique = append(unique, a)
		}
	}

	sort.Strings(unique)
	return unique
}

func CalculateConsensusScore(ctx context.Context, providers []types.Provider) float64 {
	consensus := CalculateConsensus(ctx, providers)
	return consensus.Score
}

func GetConsensusActions(ctx context.Context, providers []types.Provider) []string {
	consensus := CalculateConsensus(ctx, providers)
	return consensus.AgreedActions
}

func GetDisagreements(ctx context.Context, providers []types.Provider) []string {
	consensus := CalculateConsensus(ctx, providers)
	return consensus.Disagreements
}

type ConsensusResult struct {
	Score           float64
	AgreedActions   []string
	Disagreements   []string
	ProviderCount   int
	SuccessfulCount int
}

func CalculateDetailedConsensus(ctx context.Context, providers []types.Provider) ConsensusResult {
	result := ConsensusResult{
		ProviderCount:   len(providers),
		SuccessfulCount: len(filterSuccessful(providers)),
	}

	consensus := CalculateConsensus(ctx, providers)
	result.Score = consensus.Score
	result.AgreedActions = consensus.AgreedActions
	result.Disagreements = consensus.Disagreements

	return result
}

var calculateConsensusOnce sync.Once

func CalculateConsensusParallel(ctx context.Context, providers []types.Provider) types.Consensus {
	var result types.Consensus

	c := make(chan types.Consensus, 1)

	go func() {
		c <- CalculateConsensus(ctx, providers)
	}()

	select {
	case result = <-c:
		return result
	case <-ctx.Done():
		return types.Consensus{}
	}
}

func RoundFloat(val float64, precision int) float64 {
	ratio := math.Pow(10, float64(precision))
	return math.Round(val*ratio) / ratio
}

// Package classify assigns user labels to transactions with a small in-process model.
package classify

import (
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

var wordPattern = regexp.MustCompile(`[a-z0-9]+`)

const (
	signPositive = "amt_pos"
	signNegative = "amt_neg"
)

// class is one normalized label name in one money direction. Two users can
// share a class when they use the same label name and kind.
type class struct {
	Name string
	Kind domain.LabelKind
}

func (c class) key() string { return string(c.Kind) + "\x00" + c.Name }

// NormalizeName folds a label name so names from different users can match.
func NormalizeName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// tokens builds the text features of one row. It returns nil when the text has
// no word token, so a row with an empty payee and memo is not classified.
func tokens(payee, memo string, amount int64) []string {
	words := wordPattern.FindAllString(strings.ToLower(payee+" "+memo), -1)
	kept := words[:0]
	for _, word := range words {
		if len(word) >= 2 {
			kept = append(kept, word)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	out := make([]string, 0, len(kept)*2+1)
	out = append(out, kept...)
	for i := 1; i < len(kept); i++ {
		out = append(out, kept[i-1]+"_"+kept[i])
	}
	if amount >= 0 {
		out = append(out, signPositive)
	} else {
		out = append(out, signNegative)
	}
	return out
}

// TrainingRow is one labeled transaction used to build the model.
type TrainingRow struct {
	Payee  string
	Memo   string
	Amount int64
	Class  class
}

// centroid is the mean TF-IDF vector of one class.
type centroid struct {
	class  class
	vector map[string]float64
}

// model holds the IDF weights and one normalized centroid per class.
type model struct {
	idf       map[string]float64
	centroids []centroid
}

// Prediction is one proposed label and its cosine score.
type Prediction struct {
	Class class
	Score float64
}

// train builds a nearest-centroid model. It returns nil when no row has usable text.
func train(rows []TrainingRow) *model {
	docs := make([][]string, 0, len(rows))
	classes := make([]class, 0, len(rows))
	df := map[string]int{}
	for _, row := range rows {
		toks := tokens(row.Payee, row.Memo, row.Amount)
		if toks == nil {
			continue
		}
		seen := map[string]struct{}{}
		for _, tok := range toks {
			if _, ok := seen[tok]; !ok {
				df[tok]++
				seen[tok] = struct{}{}
			}
		}
		docs = append(docs, toks)
		classes = append(classes, row.Class)
	}
	if len(docs) == 0 {
		return nil
	}
	n := len(docs)
	idf := make(map[string]float64, len(df))
	for tok, count := range df {
		idf[tok] = math.Log(float64(1+n)/float64(1+count)) + 1
	}
	sums := map[string]map[string]float64{}
	classByKey := map[string]class{}
	for i, doc := range docs {
		v := vectorize(doc, idf)
		key := classes[i].key()
		classByKey[key] = classes[i]
		if sums[key] == nil {
			sums[key] = map[string]float64{}
		}
		for tok, weight := range v {
			sums[key][tok] += weight
		}
	}
	keys := make([]string, 0, len(sums))
	for key := range sums {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	centroids := make([]centroid, 0, len(keys))
	for _, key := range keys {
		centroids = append(centroids, centroid{
			class:  classByKey[key],
			vector: normalize(sums[key]),
		})
	}
	return &model{idf: idf, centroids: centroids}
}

// vectorize applies TF-IDF weights and L2 normalization to one token list.
func vectorize(toks []string, idf map[string]float64) map[string]float64 {
	counts := map[string]int{}
	for _, tok := range toks {
		counts[tok]++
	}
	v := make(map[string]float64, len(counts))
	for tok, count := range counts {
		weight, ok := idf[tok]
		if !ok {
			continue
		}
		v[tok] = (1 + math.Log(float64(count))) * weight
	}
	return normalize(v)
}

func normalize(v map[string]float64) map[string]float64 {
	var sum float64
	for _, weight := range v {
		sum += weight * weight
	}
	if sum == 0 {
		return v
	}
	scale := 1 / math.Sqrt(sum)
	for tok := range v {
		v[tok] *= scale
	}
	return v
}

// predict returns the nearest centroid of the matching money direction. Both
// vectors are L2 normalized, so the dot product is the cosine score.
func (m *model) predict(payee, memo string, amount int64) (Prediction, bool) {
	if m == nil {
		return Prediction{}, false
	}
	toks := tokens(payee, memo, amount)
	if toks == nil {
		return Prediction{}, false
	}
	v := vectorize(toks, m.idf)
	if len(v) == 0 {
		return Prediction{}, false
	}
	want := domain.LabelKindOut
	if amount >= 0 {
		want = domain.LabelKindIn
	}
	best := Prediction{}
	found := false
	for _, c := range m.centroids {
		if c.class.Kind != want {
			continue
		}
		var score float64
		for tok, weight := range v {
			if other, ok := c.vector[tok]; ok {
				score += weight * other
			}
		}
		if !found || score > best.Score {
			best = Prediction{Class: c.class, Score: score}
			found = true
		}
	}
	return best, found
}

package classify

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/muhan-alan-li/falcon/internal/db"
)

// Service loads training rows, caches the model, and classifies one job.
type Service struct {
	st        *db.Store
	threshold float64
	logf      func(string, ...any)

	mu      sync.Mutex
	model   *model
	version string
}

// NewService returns a classifier service. A nil log function disables logging.
func NewService(st *db.Store, threshold float64, logf func(string, ...any)) *Service {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Service{st: st, threshold: threshold, logf: logf}
}

// Process labels the unlabeled ids in one job. It sets no label when the
// workspace has no labeled rows, when a row has no text, or when the score is
// below the threshold. A label set by a user is never changed.
func (s *Service) Process(ctx context.Context, job Job) error {
	labels, err := s.st.ListLabels(ctx, job.UserID)
	if err != nil {
		return err
	}
	byClass := make(map[string]int64, len(labels))
	for _, label := range labels {
		key := class{Name: NormalizeName(label.Name), Kind: label.Kind}.key()
		byClass[key] = label.ID
	}

	rows, err := s.st.ListClassifyTrainingRows(ctx)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		s.logf("classify skip: no training rows")
		return nil
	}
	trained, err := s.currentModel(rows, trainingVersion(rows))
	if err != nil {
		return err
	}
	if trained == nil {
		s.logf("classify skip: no usable training text")
		return nil
	}

	targets, err := s.st.ListClassifyTargets(ctx, job.UserID, job.IDs)
	if err != nil {
		return err
	}
	updates := make([]db.LabelUpdate, 0, len(targets))
	for _, target := range targets {
		pred, ok := trained.predict(target.Payee, target.Memo, target.Amount)
		if !ok || pred.Score < s.threshold {
			continue
		}
		labelID, ok := byClass[pred.Class.key()]
		if !ok {
			continue
		}
		updates = append(updates, db.LabelUpdate{ID: target.ID, LabelID: labelID})
	}
	if len(updates) == 0 {
		s.logf("classify done: user=%d considered=%d labeled=0", job.UserID, len(targets))
		return nil
	}
	n, err := s.st.SetTransactionLabels(ctx, job.UserID, updates)
	if err != nil {
		return err
	}
	s.logf("classify done: user=%d considered=%d labeled=%d", job.UserID, len(targets), n)
	return nil
}

// currentModel rebuilds the cached model when the training data changes. The
// version is the row count plus the newest update time, so an edit to a row
// also forces a rebuild.
func (s *Service) currentModel(rows []db.TrainingRow, version string) (*model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.model != nil && s.version == version {
		return s.model, nil
	}
	training := make([]TrainingRow, 0, len(rows))
	for _, row := range rows {
		training = append(training, TrainingRow{
			Payee:  row.Payee,
			Memo:   row.Memo,
			Amount: row.Amount,
			Class: class{
				Name: NormalizeName(row.LabelName),
				Kind: row.LabelKind,
			},
		})
	}
	trained := train(training)
	s.model = trained
	s.version = version
	return trained, nil
}

// trainingVersion includes label names because a rename changes the predicted
// class without changing the row count or the newest update time.
func trainingVersion(rows []db.TrainingRow) string {
	newest := ""
	classes := map[string]struct{}{}
	for _, row := range rows {
		if row.UpdatedAt > newest {
			newest = row.UpdatedAt
		}
		key := string(row.LabelKind) + "\x00" + NormalizeName(row.LabelName)
		classes[key] = struct{}{}
	}
	keys := make([]string, 0, len(classes))
	for key := range classes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return fmt.Sprintf("%d|%s|%s", len(rows), newest, strings.Join(keys, ","))
}

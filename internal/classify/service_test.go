package classify

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

const classifySeed = `
INSERT INTO users (id, name, created_at) VALUES
    (1, 'Alex', '2026-01-01T00:00:00Z'),
    (2, 'Sam', '2026-01-01T00:00:00Z');
`

func classifyStore(t *testing.T) *db.Store {
	t.Helper()
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyScript(ctx, classifySeed); err != nil {
		t.Fatal(err)
	}
	return st
}

func classifyAccount(t *testing.T, st *db.Store, userID int64) domain.Account {
	t.Helper()
	a, err := st.CreateAccount(context.Background(), domain.Account{
		UserID:   userID,
		Name:     fmt.Sprintf("Account %d", userID),
		Type:     domain.AccountCreditCard,
		Currency: "CAD",
		Format:   domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func classifyLabel(
	t *testing.T,
	st *db.Store,
	userID int64,
	name string,
	kind domain.LabelKind,
) domain.Label {
	t.Helper()
	l, err := st.CreateLabelWithKind(context.Background(), userID, name, kind)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func classifyTx(
	t *testing.T,
	st *db.Store,
	accountID int64,
	payee string,
	amount int64,
	labelID *int64,
) domain.Transaction {
	t.Helper()
	tx, err := st.CreateTransaction(context.Background(), domain.Transaction{
		AccountID:   accountID,
		PostedOn:    "2026-10-01",
		AmountMinor: amount,
		Currency:    "CAD",
		Payee:       payee,
		LabelID:     labelID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func labelOf(t *testing.T, st *db.Store, id int64) *int64 {
	t.Helper()
	tx, err := st.GetTransaction(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return tx.LabelID
}

func TestProcessSkipsWithoutTrainingRows(t *testing.T) {
	st := classifyStore(t)
	acct := classifyAccount(t, st, 1)
	target := classifyTx(t, st, acct.ID, "Starbucks Coffee", -500, nil)

	svc := NewService(st, 0.5, nil)
	if err := svc.Process(context.Background(), Job{UserID: 1, IDs: []int64{target.ID}}); err != nil {
		t.Fatal(err)
	}
	if got := labelOf(t, st, target.ID); got != nil {
		t.Fatalf("want no label, got %d", *got)
	}
}

func TestProcessLabelsUnlabeledRowsOnly(t *testing.T) {
	st := classifyStore(t)
	acct1 := classifyAccount(t, st, 1)
	groceries := classifyLabel(t, st, 1, "Groceries", domain.LabelKindOut)
	misc := classifyLabel(t, st, 1, "Misc", domain.LabelKindOut)

	classifyTx(t, st, acct1.ID, "Starbucks Coffee House", -500, &groceries.ID)
	first := classifyTx(t, st, acct1.ID, "Starbucks Coffee Shop", -600, nil)
	second := classifyTx(t, st, acct1.ID, "Coffee Starbucks", -700, &misc.ID)

	svc := NewService(st, 0.5, nil)
	err := svc.Process(context.Background(), Job{UserID: 1, IDs: []int64{first.ID, second.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if got := labelOf(t, st, first.ID); got == nil || *got != groceries.ID {
		t.Fatalf("unlabeled row: want groceries %d, got %v", groceries.ID, got)
	}
	if got := labelOf(t, st, second.ID); got == nil || *got != misc.ID {
		t.Fatalf("labeled row changed: want misc %d, got %v", misc.ID, got)
	}
}

func TestProcessRebuildsAfterLabelRename(t *testing.T) {
	st := classifyStore(t)
	acct := classifyAccount(t, st, 1)
	groceries := classifyLabel(t, st, 1, "Groceries", domain.LabelKindOut)
	classifyTx(t, st, acct.ID, "Starbucks Coffee House", -500, &groceries.ID)
	ctx := context.Background()

	svc := NewService(st, 0.5, nil)
	first := classifyTx(t, st, acct.ID, "Starbucks Coffee Shop", -600, nil)
	if err := svc.Process(ctx, Job{UserID: 1, IDs: []int64{first.ID}}); err != nil {
		t.Fatal(err)
	}
	if got := labelOf(t, st, first.ID); got == nil || *got != groceries.ID {
		t.Fatalf("first label: want %d, got %v", groceries.ID, got)
	}

	if _, err := st.RenameLabel(ctx, groceries.ID, "Food"); err != nil {
		t.Fatal(err)
	}
	second := classifyTx(t, st, acct.ID, "Starbucks Coffee Shop", -700, nil)
	if err := svc.Process(ctx, Job{UserID: 1, IDs: []int64{second.ID}}); err != nil {
		t.Fatal(err)
	}
	if got := labelOf(t, st, second.ID); got == nil || *got != groceries.ID {
		t.Fatalf("label after rename: want %d, got %v", groceries.ID, got)
	}
}

func TestProcessUsesGlobalTrainingAndOwnLabel(t *testing.T) {
	st := classifyStore(t)
	acct1 := classifyAccount(t, st, 1)
	acct2 := classifyAccount(t, st, 2)
	mine := classifyLabel(t, st, 1, "Groceries", domain.LabelKindOut)
	theirs := classifyLabel(t, st, 2, "Groceries", domain.LabelKindOut)

	classifyTx(t, st, acct2.ID, "Coffee Shop Specialty", -500, &theirs.ID)
	target := classifyTx(t, st, acct1.ID, "Coffee Shop Specialty", -600, nil)

	svc := NewService(st, 0.5, nil)
	if err := svc.Process(context.Background(), Job{UserID: 1, IDs: []int64{target.ID}}); err != nil {
		t.Fatal(err)
	}
	got := labelOf(t, st, target.ID)
	if got == nil || *got != mine.ID {
		t.Fatalf("want the caller's label %d, got %v", mine.ID, got)
	}
}

func TestProcessRespectsThreshold(t *testing.T) {
	st := classifyStore(t)
	acct := classifyAccount(t, st, 1)
	groceries := classifyLabel(t, st, 1, "Groceries", domain.LabelKindOut)
	classifyTx(t, st, acct.ID, "Starbucks Coffee House", -500, &groceries.ID)
	target := classifyTx(t, st, acct.ID, "Starbucks Coffee Shop", -600, nil)

	svc := NewService(st, 0.99, nil)
	if err := svc.Process(context.Background(), Job{UserID: 1, IDs: []int64{target.ID}}); err != nil {
		t.Fatal(err)
	}
	if got := labelOf(t, st, target.ID); got != nil {
		t.Fatalf("want no label below the threshold, got %d", *got)
	}
}

func TestTargetsAndWritesStayWithinOwner(t *testing.T) {
	st := classifyStore(t)
	acct1 := classifyAccount(t, st, 1)
	acct2 := classifyAccount(t, st, 2)
	mine := classifyLabel(t, st, 1, "Mine", domain.LabelKindOut)
	theirs := classifyLabel(t, st, 2, "Theirs", domain.LabelKindOut)
	foreign := classifyTx(t, st, acct2.ID, "Foreign", -100, &theirs.ID)
	own := classifyTx(t, st, acct1.ID, "Own", -100, nil)

	targets, err := st.ListClassifyTargets(context.Background(), 1, []int64{foreign.ID, own.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0].ID != own.ID {
		t.Fatalf("want only the owned target, got %+v", targets)
	}

	n, err := st.SetTransactionLabels(context.Background(), 1, []db.LabelUpdate{
		{ID: foreign.ID, LabelID: mine.ID},
		{ID: own.ID, LabelID: theirs.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("want no cross-user writes, got %d", n)
	}
	if got := labelOf(t, st, foreign.ID); got == nil || *got != theirs.ID {
		t.Fatalf("foreign label changed: %v", got)
	}
	if got := labelOf(t, st, own.ID); got != nil {
		t.Fatalf("own row got a foreign label: %v", got)
	}
}

func TestWorkerEnqueueAndRun(t *testing.T) {
	st := classifyStore(t)
	acct := classifyAccount(t, st, 1)
	groceries := classifyLabel(t, st, 1, "Groceries", domain.LabelKindOut)
	classifyTx(t, st, acct.ID, "Starbucks Coffee House", -500, &groceries.ID)
	target := classifyTx(t, st, acct.ID, "Starbucks Coffee Shop", -600, nil)

	svc := NewService(st, 0.5, nil)
	worker := NewWorker(svc, 1, nil)
	if err := worker.Enqueue(Job{UserID: 1, IDs: []int64{target.ID}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { worker.Run(ctx); close(done) }()
	for i := 0; i < 100; i++ {
		if got := labelOf(t, st, target.ID); got != nil {
			cancel()
			<-done
			return
		}
	}
	cancel()
	<-done
	t.Fatal("worker did not label the target")
}

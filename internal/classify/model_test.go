package classify

import (
	"reflect"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func TestTokens(t *testing.T) {
	got := tokens("STARBUCKS COFFEE", "card 123", -100)
	want := []string{
		"starbucks", "coffee", "card", "123",
		"starbucks_coffee", "coffee_card", "card_123", "amt_neg",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokens: got %v want %v", got, want)
	}
	if tokens("!", "", -100) != nil {
		t.Fatal("want no tokens for empty text")
	}
}

func TestTrainAndPredict(t *testing.T) {
	m := train([]TrainingRow{
		{
			Payee: "Starbucks Coffee", Memo: "morning", Amount: -500,
			Class: class{Name: "groceries", Kind: domain.LabelKindOut},
		},
		{
			Payee: "Shell Gas Station", Memo: "fuel", Amount: -6000,
			Class: class{Name: "transport", Kind: domain.LabelKindOut},
		},
	})
	if m == nil {
		t.Fatal("want a model")
	}
	pred, ok := m.predict("Starbucks Coffee Shop", "latte", -700)
	if !ok || pred.Class.Name != "groceries" {
		t.Fatalf("want groceries, got %+v ok=%v", pred, ok)
	}
	if pred.Score <= 0 {
		t.Fatalf("want a positive score, got %f", pred.Score)
	}
}

func TestPredictSkipsMissingDirection(t *testing.T) {
	m := train([]TrainingRow{
		{
			Payee: "Shell Gas Station", Memo: "fuel", Amount: -6000,
			Class: class{Name: "transport", Kind: domain.LabelKindOut},
		},
	})
	_, ok := m.predict("Shell Gas Station", "fuel", 6000)
	if ok {
		t.Fatal("want no prediction when no class matches the money direction")
	}
}

func TestTrainReturnsNilWithoutText(t *testing.T) {
	if train([]TrainingRow{{Payee: "!", Memo: "", Class: class{Name: "x"}}}) != nil {
		t.Fatal("want no model without usable text")
	}
}

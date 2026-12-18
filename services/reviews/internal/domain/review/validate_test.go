package review

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateAcceptsAWellFormedReview(t *testing.T) {
	if err := Validate("HM-BM-001", "Владимир", 4, "Звук тёплый, посадка удобная."); err != nil {
		t.Fatalf("valid review rejected: %v", err)
	}
}

func TestValidateRejectsMalformedReviews(t *testing.T) {
	cases := []struct {
		name        string
		sku, author string
		rating      int32
		text        string
	}{
		{"empty sku", "", "Владимир", 4, "текст"},
		{"empty author", "HM-BM-001", "", 4, "текст"},
		{"rating below range", "HM-BM-001", "Владимир", 0, "текст"},
		{"rating above range", "HM-BM-001", "Владимир", 6, "текст"},
		{"empty text", "HM-BM-001", "Владимир", 4, ""},
		{"oversized text", "HM-BM-001", "Владимир", 4, strings.Repeat("я", 2001)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := Validate(tc.sku, tc.author, tc.rating, tc.text); !errors.Is(err, ErrInvalid) {
				t.Fatalf("expected ErrInvalid, got %v", err)
			}
		})
	}
}

func TestValidateQuestionAcceptsAWellFormedQuestion(t *testing.T) {
	if err := ValidateQuestion("HM-CPU-001", "Никита", "Подойдёт ли кулер из комплекта для разгона?"); err != nil {
		t.Fatalf("valid question rejected: %v", err)
	}
}

func TestValidateQuestionRejectsMalformedQuestions(t *testing.T) {
	cases := []struct {
		name        string
		sku, author string
		text        string
	}{
		{"empty sku", "", "Никита", "текст"},
		{"empty author", "HM-CPU-001", "", "текст"},
		{"empty text", "HM-CPU-001", "Никита", ""},
		{"oversized text", "HM-CPU-001", "Никита", strings.Repeat("я", 1001)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateQuestion(tc.sku, tc.author, tc.text); !errors.Is(err, ErrInvalid) {
				t.Fatalf("expected ErrInvalid, got %v", err)
			}
		})
	}
}

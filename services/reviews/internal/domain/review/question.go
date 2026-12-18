package review

// Question is one buyer question on a SKU (S5): the merchant answers once;
// both the question and the answer are public on the product card.
type Question struct {
	ID         string
	SKU        string
	Author     string
	UserID     string
	Text       string
	AnswerText string
	AnsweredAt string // RFC 3339; empty until answered
	CreatedAt  string // RFC 3339
}

// ValidateQuestion enforces the same input discipline as reviews: a SKU,
// an author and a non-empty text within reasonable limits.
func ValidateQuestion(sku, author, text string) error {
	if sku == "" {
		return ErrInvalid
	}
	if author == "" {
		return ErrInvalid
	}
	if n := len([]rune(text)); n == 0 || n > 1000 {
		return ErrInvalid
	}
	return nil
}

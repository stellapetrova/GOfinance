package domain

import "errors"

type Budget struct {
	UserID   int64
	Category string
	Limit    float64
}

func (b *Budget) Validate() error {
	if b.Category == "" {
		return errors.New("category is required")
	}
	if b.Limit <= 0 {
		return errors.New("limit must be positive")
	}
	return nil
}
package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestTransactionValidate(t *testing.T) {
	tests := []struct {
		name    string
		tx      Transaction
		wantErr bool
	}{
		{"valid", Transaction{Amount: 100, Category: "food", Date: time.Now()}, false},
		{"zero", Transaction{Amount: 0, Category: "food", Date: time.Now()}, true},
		{"negative", Transaction{Amount: -50, Category: "food", Date: time.Now()}, true},
		{"empty cat", Transaction{Amount: 100, Category: "", Date: time.Now()}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.tx.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBudgetValidate(t *testing.T) {
	tests := []struct {
		name    string
		b       Budget
		wantErr bool
	}{
		{"valid", Budget{Category: "food", Limit: 1000}, false},
		{"zero", Budget{Category: "food", Limit: 0}, true},
		{"negative", Budget{Category: "food", Limit: -100}, true},
		{"empty cat", Budget{Category: "", Limit: 1000}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.b.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
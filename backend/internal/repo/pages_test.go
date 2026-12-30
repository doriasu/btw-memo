package repo

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestValidateBlockSyncInputs(t *testing.T) {
	id1 := uuid.MustParse("01900000-0000-7000-8000-000000000011")
	id2 := uuid.MustParse("01900000-0000-7000-8000-000000000012")
	nilID := uuid.Nil

	tests := []struct {
		name    string
		inputs  []BlockSyncInput
		wantErr error
	}{
		{
			name:    "empty slice rejected (N >= 1)",
			inputs:  []BlockSyncInput{},
			wantErr: ErrInvalidInput,
		},
		{
			name: "negative position rejected",
			inputs: []BlockSyncInput{
				{ID: nil, Position: -1, Text: "a"},
			},
			wantErr: ErrInvalidInput,
		},
		{
			name: "non-contiguous position gap rejected",
			inputs: []BlockSyncInput{
				{ID: &id1, Position: 0, Text: "a"},
				{ID: nil, Position: 2, Text: "b"},
			},
			wantErr: ErrInvalidInput,
		},
		{
			name: "duplicate position rejected",
			inputs: []BlockSyncInput{
				{ID: &id1, Position: 0, Text: "a"},
				{ID: &id2, Position: 0, Text: "b"},
			},
			wantErr: ErrInvalidInput,
		},
		{
			name: "nil UUID pointer rejected",
			inputs: []BlockSyncInput{
				{ID: &nilID, Position: 0, Text: "a"},
			},
			wantErr: ErrInvalidInput,
		},
		{
			name: "duplicate non-nil block ID rejected",
			inputs: []BlockSyncInput{
				{ID: &id1, Position: 0, Text: "a"},
				{ID: &id1, Position: 1, Text: "b"},
			},
			wantErr: ErrInvalidInput,
		},
		{
			name: "valid mix of existing and new blocks in arbitrary input order",
			inputs: []BlockSyncInput{
				{ID: nil, Position: 1, Text: "new"},
				{ID: &id1, Position: 0, Text: "existing"},
			},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seen, err := validateBlockSyncInputs(tt.inputs)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("validateBlockSyncInputs() err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && len(seen) != 1 {
				t.Fatalf("expected 1 seen existing ID, got %d", len(seen))
			}
		})
	}
}

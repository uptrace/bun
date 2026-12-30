package bun

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/uptrace/bun/internal"
	"github.com/uptrace/bun/schema"
)

type relationParent struct {
	ID       int64           `bun:",pk"`
	Children []relationChild `bun:"rel:has-many,join:id=parent_id"`
}

type relationChild struct {
	ParentID int64
}

func TestBaseValuesSharedDestinations(t *testing.T) {
	db := NewDB(nil, schema.NewNopQueryGen().Dialect())
	type parent struct {
		ID int64 `bun:",pk"`
		*relationParent
	}

	// Both keys refer to the same embedded fields. Repeat each address
	// while its group grows, then revisit all of them in reverse order.
	var parents []parent
	var targets [12]relationParent
	for i := range targets {
		for _, id := range []int64{1, 2} {
			p := parent{ID: id, relationParent: &targets[i]}
			parents = append(parents, p, p)
		}
	}
	for i := len(parents) - 1; i >= 0; i-- {
		parents = append(parents, parents[i])
	}
	q := db.NewSelect().Model(&parents).Relation("Children")
	j := q.tableModel.getJoins()[0]
	values := baseValues(j.JoinModel, j.Relation.BasePKs)

	require.Len(t, values, 2)
	for _, id := range []int64{1, 2} {
		got := values[internal.NewMapKey([]any{id})]
		require.Len(t, got, len(targets))
		for i := range targets {
			require.Same(t, &targets[i].Children, got[i].Addr().Interface())
		}
	}
}

func BenchmarkBaseValues(b *testing.B) {
	db := NewDB(nil, schema.NewNopQueryGen().Dialect())
	for _, tt := range []struct {
		name    string
		keys    int
		parents int
	}{
		{"Unique", 4096, 4096},
		{"SharedPointers", 512, 512},
		{"Pairs", 2048, 4096},
		{"RepeatedPairs", 1, 2},
		{"SharedKeys", 512, 4096},
		{"SingleKey", 1, 4096},
	} {
		b.Run(tt.name, func(b *testing.B) {
			parents := make([]*relationParent, 4096)
			for i := range parents {
				if i < tt.parents {
					parents[i] = &relationParent{ID: int64(i%tt.keys + 1)}
				} else {
					parents[i] = parents[i%tt.parents]
				}
			}
			q := db.NewSelect().Model(&parents).Relation("Children")
			j := q.tableModel.getJoins()[0]
			b.ReportAllocs()
			for b.Loop() {
				if n := len(baseValues(j.JoinModel, j.Relation.BasePKs)); n != tt.keys {
					b.Fatalf("got %d keys, want %d", n, tt.keys)
				}
			}
		})
	}
}

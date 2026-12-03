package dbtest_test

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dbfixture"
	"github.com/uptrace/bun/dialect"
	"github.com/uptrace/bun/dialect/feature"
	"github.com/uptrace/bun/schema"
)

func TestORM(t *testing.T) {
	type Test struct {
		fn func(*testing.T, *bun.DB)
	}

	tests := []Test{
		{testBookRelations},
		{testAuthorRelations},
		{testGenreRelations},
		{testTranslationRelations},
		{testBulkUpdate},
		{testRelationColumn},
		{testRelationExcludeAll},
		{testM2MRelationExcludeColumn},
		{testRelationBelongsToSelf},
		{testCompositeHasMany},
		{testCompositeM2M},
		{testHasOneRelationWithOpts},
		{testHasManyRelationWithOpts},
		{testM2MRelationOnEmbeddedBaseModel},
		{testRelationsOnSharedBaseModel},
	}

	testEachDB(t, func(t *testing.T, dbName string, db *bun.DB) {
		createTestSchema(t, db)

		for _, test := range tests {
			t.Run(funcName(test.fn), func(t *testing.T) {
				loadTestData(t, ctx, db)
				test.fn(t, db)
			})
		}
	})
}

func testBookRelations(t *testing.T, db *bun.DB) {
	book := new(Book)
	err := db.NewSelect().
		Model(book).
		Column("book.id").
		Relation("Author").
		Relation("Author.Avatar").
		Relation("Editor").
		Relation("Editor.Avatar").
		Relation("Genres", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("id", "name", "genre__rating")
		}).
		Relation("Comments").
		Relation("Translations", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Order("id")
		}).
		Relation("Translations.Comments", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Order("text")
		}).
		Order("book.id ASC").
		Limit(1).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, 100, book.ID)
	require.Equal(t, &Book{
		ID:    100,
		Title: "",
		Author: Author{
			ID:       10,
			Name:     "author 1",
			AvatarID: 1,
			Avatar: Image{
				ID:   1,
				Path: "/path/to/1.jpg",
			},
		},
		Editor: &Author{
			ID:       11,
			Name:     "author 2",
			AvatarID: 2,
			Avatar: Image{
				ID:   2,
				Path: "/path/to/2.jpg",
			},
		},
		CreatedAt: time.Time{},
		Genres: []Genre{
			{ID: 1, Name: "genre 1", Rating: 999},
			{ID: 2, Name: "genre 2", Rating: 9999},
		},
		Translations: []Translation{{
			ID:     1000,
			BookID: 100,
			Lang:   "ru",
			Comments: []Comment{
				{TrackableID: 1000, TrackableType: "translation", Text: "comment3"},
			},
		}, {
			ID:       1001,
			BookID:   100,
			Lang:     "md",
			Comments: nil,
		}},
		Comments: []Comment{
			{TrackableID: 100, TrackableType: "book", Text: "comment1"},
			{TrackableID: 100, TrackableType: "book", Text: "comment2"},
		},
	}, book)
}

func testAuthorRelations(t *testing.T, db *bun.DB) {
	var author Author
	err := db.NewSelect().
		Model(&author).
		Column("author.*").
		Relation("Books", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("book.id", "book.author_id", "book.editor_id").Order("book.id ASC")
		}).
		Relation("Books.Author").
		Relation("Books.Editor").
		Relation("Books.Translations", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Order("tr.id ASC")
		}).
		Order("author.id ASC").
		Limit(1).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, Author{
		ID:       10,
		Name:     "author 1",
		AvatarID: 1,
		Books: []*Book{{
			ID:        100,
			Title:     "",
			AuthorID:  10,
			Author:    Author{ID: 10, Name: "author 1", AvatarID: 1},
			EditorID:  11,
			Editor:    &Author{ID: 11, Name: "author 2", AvatarID: 2},
			CreatedAt: time.Time{},
			Genres:    nil,
			Translations: []Translation{
				{ID: 1000, BookID: 100, Book: nil, Lang: "ru", Comments: nil},
				{ID: 1001, BookID: 100, Book: nil, Lang: "md", Comments: nil},
			},
		}, {
			ID:        101,
			Title:     "",
			AuthorID:  10,
			Author:    Author{ID: 10, Name: "author 1", AvatarID: 1},
			EditorID:  12,
			Editor:    &Author{ID: 12, Name: "author 3", AvatarID: 3},
			CreatedAt: time.Time{},
			Genres:    nil,
			Translations: []Translation{
				{ID: 1002, BookID: 101, Book: nil, Lang: "ua", Comments: nil},
			},
		}},
	}, author)
}

func testGenreRelations(t *testing.T, db *bun.DB) {
	var genre Genre
	err := db.NewSelect().
		Model(&genre).
		Column("genre.*").
		Relation("Books", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("book.id")
		}).
		Relation("Books.Translations", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Order("tr.id ASC")
		}).
		Order("genre.id ASC").
		Limit(1).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, Genre{
		ID:     1,
		Name:   "genre 1",
		Rating: 0,
		Books: []Book{{
			ID: 100,
			Translations: []Translation{
				{ID: 1000, BookID: 100, Book: nil, Lang: "ru", Comments: nil},
				{ID: 1001, BookID: 100, Book: nil, Lang: "md", Comments: nil},
			},
		}, {
			ID: 101,
			Translations: []Translation{
				{ID: 1002, BookID: 101, Book: nil, Lang: "ua", Comments: nil},
			},
		}},
		ParentID:  0,
		Subgenres: nil,
	}, genre)
}

func testTranslationRelations(t *testing.T, db *bun.DB) {
	var translation Translation
	err := db.NewSelect().
		Model(&translation).
		Column("tr.*").
		Relation("Book", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.ColumnExpr("? AS ?", bun.Ident("book.id"), bun.Ident("book__id"))
		}).
		Relation("Book.Author").
		Relation("Book.Editor").
		Order("tr.id ASC").
		Limit(1).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, Translation{
		ID:     1000,
		BookID: 100,
		Book: &Book{
			ID:     100,
			Author: Author{ID: 10, Name: "author 1", AvatarID: 1},
			Editor: &Author{ID: 11, Name: "author 2", AvatarID: 2},
		},
		Lang: "ru",
	}, translation)
}

func testBulkUpdate(t *testing.T, db *bun.DB) {
	if db.Dialect().Name() == dialect.DB2 {
		t.Skip("Db2 does not support this WITH ... UPDATE ... FROM syntax; MERGE is covered by TestDB2NativeSQL")
	}
	if !db.Dialect().Features().Has(feature.CTE) {
		t.Skip()
	}

	var books []Book
	err := db.NewSelect().Model(&books).Scan(ctx)
	require.NoError(t, err)

	res, err := db.NewUpdate().
		With("_data", db.NewValues(&books)).
		Model((*Book)(nil)).
		Table("_data").
		Apply(func(q *bun.UpdateQuery) *bun.UpdateQuery {
			return q.
				SetColumn("title", "UPPER(?)", q.FQN("title")).
				Where("? = _data.id", q.FQN("id"))
		}).
		Exec(ctx)
	require.NoError(t, err)

	n, err := res.RowsAffected()
	require.NoError(t, err)
	require.Equal(t, len(books), int(n))

	var books2 []Book
	err = db.NewSelect().Model(&books2).Scan(ctx)
	require.NoError(t, err)

	for i := range books {
		require.Equal(t, strings.ToUpper(books[i].Title), books2[i].Title)
	}
}

func testRelationColumn(t *testing.T, db *bun.DB) {
	book := new(Book)
	err := db.NewSelect().
		Model(book).
		ExcludeColumn("created_at").
		Relation("Author", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Column("name")
		}).
		Order("book.id").
		Limit(1).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, &Book{
		ID:       100,
		Title:    "book 1",
		AuthorID: 10,
		Author: Author{
			Name: "author 1",
		},
		EditorID: 11,
	}, book)
}

func testRelationExcludeAll(t *testing.T, db *bun.DB) {
	book := new(Book)
	err := db.NewSelect().
		Model(book).
		ExcludeColumn("created_at").
		Relation("Author", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.ExcludeColumn("*")
		}).
		Relation("Author.Avatar").
		Relation("Editor").
		Order("book.id").
		Limit(1).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, &Book{
		ID:       100,
		Title:    "book 1",
		AuthorID: 10,
		Author: Author{
			Avatar: Image{
				ID:   1,
				Path: "/path/to/1.jpg",
			},
		},
		EditorID: 11,
		Editor: &Author{
			ID:       11,
			Name:     "author 2",
			AvatarID: 2,
		},
	}, book)

	book = new(Book)
	err = db.NewSelect().
		Model(book).
		ExcludeColumn("*").
		Relation("Author", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.ExcludeColumn("*")
		}).
		Relation("Author.Avatar").
		Relation("Editor").
		Order("book.id").
		Limit(1).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, &Book{
		Author: Author{
			Avatar: Image{
				ID:   1,
				Path: "/path/to/1.jpg",
			},
		},
		Editor: &Author{
			ID:       11,
			Name:     "author 2",
			AvatarID: 2,
		},
	}, book)
}

func testRelationBelongsToSelf(t *testing.T, db *bun.DB) {
	type Model struct {
		bun.BaseModel `bun:"alias:m"`

		ID      int64 `bun:",pk,autoincrement"`
		ModelID int64
		Model   *Model `bun:"rel:belongs-to"`
	}

	mustResetModel(t, ctx, db, (*Model)(nil))

	models := []Model{
		{ID: 1},
		{ID: 2, ModelID: 1},
	}
	_, err := db.NewInsert().Model(&models).Exec(ctx)
	require.NoError(t, err)

	models = nil
	err = db.NewSelect().Model(&models).Relation("Model").Order("m.id ASC").Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, []Model{
		{ID: 1},
		{ID: 2, ModelID: 1, Model: &Model{ID: 1}},
	}, models)
}

func testM2MRelationExcludeColumn(t *testing.T, db *bun.DB) {
	type Item struct {
		ID        int64     `bun:",pk,autoincrement"`
		CreatedAt time.Time `bun:",notnull,nullzero"`
		UpdatedAt time.Time `bun:",notnull,nullzero"`
	}

	type Order struct {
		ID    int64 `bun:",pk,autoincrement"`
		Text  string
		Items []Item `bun:"m2m:order_to_items"`
	}

	type OrderToItem struct {
		OrderID   int64     `bun:",pk"`
		Order     *Order    `bun:"rel:has-one,join:order_id=id"`
		ItemID    int64     `bun:",pk"`
		Item      *Item     `bun:"rel:has-one,join:item_id=id"`
		CreatedAt time.Time `bun:",notnull,nullzero"`
	}

	db.RegisterModel((*OrderToItem)(nil))
	mustResetModel(t, ctx, db, (*Order)(nil), (*Item)(nil), (*OrderToItem)(nil))

	items := []Item{
		{ID: 1, CreatedAt: time.Unix(1, 0), UpdatedAt: time.Unix(1, 0)},
		{ID: 2, CreatedAt: time.Unix(2, 0), UpdatedAt: time.Unix(1, 0)},
	}
	_, err := db.NewInsert().Model(&items).Exec(ctx)
	require.NoError(t, err)

	orders := []Order{
		{ID: 1},
		{ID: 2},
	}
	_, err = db.NewInsert().Model(&orders).Exec(ctx)
	require.NoError(t, err)

	orderItems := []OrderToItem{
		{OrderID: 1, ItemID: 1, CreatedAt: time.Unix(3, 0)},
		{OrderID: 2, ItemID: 2, CreatedAt: time.Unix(4, 0)},
	}
	_, err = db.NewInsert().Model(&orderItems).Exec(ctx)
	require.NoError(t, err)

	order := new(Order)
	err = db.NewSelect().
		Model(order).
		Where("? = ?", bun.Ident("id"), 1).
		Relation("Items", func(sq *bun.SelectQuery) *bun.SelectQuery {
			return sq.ExcludeColumn("updated_at")
		}).
		Scan(ctx)
	require.NoError(t, err)
}

func testCompositeHasMany(t *testing.T, db *bun.DB) {
	department := new(Department)
	err := db.NewSelect().
		Model(department).
		Where("? = ? AND ? = ?", bun.Ident("company_no"), "company one", bun.Ident("no"), "hr").
		Relation("Employees").
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, "hr", department.No)
	require.Equal(t, 2, len(department.Employees))
}

func testCompositeM2M(t *testing.T, db *bun.DB) {
	if db.Dialect().Name() == dialect.MSSQL {
		t.Skip()
	}

	type Item struct {
		ID     int64 `bun:",pk"`
		ShopID int64 `bun:",pk"`
	}

	type Order struct {
		ID     int64  `bun:",pk"`
		ShopID int64  `bun:",pk"`
		Items  []Item `bun:"m2m:orders_to_items,join:Order=Item"`
	}

	type OrderToItem struct {
		bun.BaseModel `bun:"table:orders_to_items"`

		ShopID int64 `bun:""`

		OrderID int64  `bun:""`
		Order   *Order `bun:"rel:belongs-to,join:shop_id=shop_id,join:order_id=id"`
		ItemID  int64  `bun:""`
		Item    *Item  `bun:"rel:belongs-to,join:shop_id=shop_id,join:item_id=id"`
	}

	db.RegisterModel((*OrderToItem)(nil))
	mustResetModel(t, ctx, db, (*Order)(nil), (*Item)(nil), (*OrderToItem)(nil))

	items := []Item{
		{ID: 1, ShopID: 22},
		{ID: 2, ShopID: 22},
		{ID: 3, ShopID: 22},
	}
	_, err := db.NewInsert().Model(&items).Exec(ctx)
	require.NoError(t, err)

	orders := []Order{
		{ID: 12, ShopID: 22},
		{ID: 13, ShopID: 22},
	}
	_, err = db.NewInsert().Model(&orders).Exec(ctx)
	require.NoError(t, err)

	orderItems := []OrderToItem{
		{OrderID: 12, ItemID: 1, ShopID: 22},
		{OrderID: 12, ItemID: 2, ShopID: 22},
		{OrderID: 13, ItemID: 3, ShopID: 22},
	}
	_, err = db.NewInsert().Model(&orderItems).Exec(ctx)
	require.NoError(t, err)

	var ordersOut []Order

	err = db.NewSelect().
		Model(&ordersOut).
		Where("? = ?", bun.Ident("id"), 12).
		Relation("Items").
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, len(ordersOut))
	require.Equal(t, 2, len(ordersOut[0].Items))

	var ordersOut2 []Order

	err = db.NewSelect().
		Model(&ordersOut2).
		Where("? = ?", bun.Ident("id"), 13).
		Relation("Items").
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, len(ordersOut2))
	require.Equal(t, 1, len(ordersOut2[0].Items))
}

func testHasOneRelationWithOpts(t *testing.T, db *bun.DB) {
	type Profile struct {
		ID     int64 `bun:",pk"`
		Lang   string
		UserID int64
	}

	type User struct {
		bun.BaseModel `bun:"alias:u"`
		ID            int64 `bun:",pk"`
		Name          string
		Profile       *Profile `bun:"rel:has-one,join:id=user_id"`
	}

	mustResetModel(t, ctx, db, (*User)(nil), (*Profile)(nil))

	users := []*User{
		{ID: 1, Name: "user 1"},
		{ID: 2, Name: "user 2"},
		{ID: 3, Name: "user 3"},
	}
	_, err := db.NewInsert().Model(&users).Exec(ctx)
	require.NoError(t, err)

	profiles := []*Profile{
		{ID: 1, Lang: "en", UserID: 1},
		{ID: 2, Lang: "ru", UserID: 2},
		{ID: 3, Lang: "md", UserID: 3},
	}
	_, err = db.NewInsert().Model(&profiles).Exec(ctx)
	require.NoError(t, err)

	var outUsers1 []*User
	err = db.
		NewSelect().
		Model(&outUsers1).
		RelationWithOpts("Profile", bun.RelationOpts{
			AdditionalJoinOnConditions: []schema.QueryWithArgs{
				{
					Query: "? = ?",
					Args:  []any{bun.Ident("profile.lang"), "ru"},
				},
			},
		}).
		Where("? IN ?", bun.Ident("u.id"), bun.Tuple([]int64{1, 2})).
		Scan(ctx)
	require.NoError(t, err)
	require.Len(t, outUsers1, 2)
	require.ElementsMatch(t, []*User{
		{ID: 1, Name: "user 1", Profile: nil},
		{ID: 2, Name: "user 2", Profile: &Profile{ID: 2, Lang: "ru", UserID: 2}},
	}, outUsers1)

	var outUsers2 []*User
	err = db.
		NewSelect().
		Model(&outUsers2).
		RelationWithOpts("Profile", bun.RelationOpts{
			Apply: func(q *bun.SelectQuery) *bun.SelectQuery {
				return q.Where("? = ?", bun.Ident("profile.lang"), "ru")
			},
		}).
		Where("? IN ?", bun.Ident("u.id"), bun.Tuple([]int64{1, 2})).
		Scan(ctx)
	require.NoError(t, err)
	require.Len(t, outUsers2, 1)
	require.ElementsMatch(t, []*User{
		{ID: 2, Name: "user 2", Profile: &Profile{ID: 2, Lang: "ru", UserID: 2}},
	}, outUsers2)
}

func testHasManyRelationWithOpts(t *testing.T, db *bun.DB) {
	type Profile struct {
		ID     int64 `bun:",pk"`
		Name   string
		Lang   string
		Active bool
		UserID int64
	}

	type User struct {
		bun.BaseModel `bun:"alias:u"`
		ID            int64 `bun:",pk"`
		Name          string
		Profiles      []*Profile `bun:"rel:has-many,join:id=user_id"`
	}

	mustResetModel(t, ctx, db, (*User)(nil), (*Profile)(nil))

	users := []*User{
		{ID: 1, Name: "user 1"},
		{ID: 2, Name: "user 2"},
		{ID: 3, Name: "user 3"},
	}
	_, err := db.NewInsert().Model(&users).Exec(ctx)
	require.NoError(t, err)

	profiles := []*Profile{
		{ID: 1, Name: "name1-en", Lang: "en", UserID: 1},
		{ID: 2, Name: "name2-ru", Lang: "ru", UserID: 2},
		{ID: 3, Name: "name2-ja", Lang: "ja", UserID: 2},
		{ID: 4, Name: "name3-md", Lang: "md", UserID: 3},
		{ID: 5, Name: "name3-en", Lang: "en", UserID: 3},
	}
	_, err = db.NewInsert().Model(&profiles).Exec(ctx)
	require.NoError(t, err)

	var outUsers1 []*User
	err = db.
		NewSelect().
		Model(&outUsers1).
		RelationWithOpts("Profiles", bun.RelationOpts{
			AdditionalJoinOnConditions: []schema.QueryWithArgs{
				{
					Query: "? = ?",
					Args:  []any{bun.Ident("profile.lang"), "ru"},
				},
			},
		}).
		Where("? IN ?", bun.Ident("u.id"), bun.Tuple([]int64{1, 2})).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, []*User{
		{ID: 1, Name: "user 1", Profiles: nil},
		{ID: 2, Name: "user 2", Profiles: []*Profile{{ID: 2, Name: "name2-ru", Lang: "ru", UserID: 2}}},
	}, outUsers1)

	var outUsers2 []*User
	err = db.
		NewSelect().
		Model(&outUsers2).
		RelationWithOpts("Profiles", bun.RelationOpts{
			Apply: func(q *bun.SelectQuery) *bun.SelectQuery {
				return q.Where("? = ?", bun.Ident("profile.lang"), "ru")
			},
		}).
		Where("? IN ?", bun.Ident("u.id"), bun.Tuple([]int64{1, 2})).
		Scan(ctx)
	require.NoError(t, err)
	require.Equal(t, []*User{
		{ID: 1, Name: "user 1", Profiles: nil},
		{ID: 2, Name: "user 2", Profiles: []*Profile{{ID: 2, Name: "name2-ru", Lang: "ru", UserID: 2}}},
	}, outUsers2)
}

func testM2MRelationOnEmbeddedBaseModel(t *testing.T, db *bun.DB) {
	type Item struct {
		ID int64 `bun:",pk"`
	}

	type Order struct {
		bun.BaseModel `bun:"table:orders"`

		ID    int64  `bun:",pk"`
		Items []Item `bun:"m2m:order_to_items,join:Order=Item"`
	}

	type OrderToItem struct {
		bun.BaseModel `bun:"table:order_to_items"`

		OrderID int64  `bun:",pk"`
		Order   *Order `bun:"rel:belongs-to,join:order_id=id"`
		ItemID  int64  `bun:",pk"`
		Item    *Item  `bun:"rel:belongs-to,join:item_id=id"`
	}

	type OrderWrap struct {
		bun.BaseModel `bun:"table:orders,alias:orders"`
		*Order

		Extra bool `bun:"extra,scanonly"`
	}

	db.RegisterModel((*OrderToItem)(nil))
	mustResetModel(t, ctx, db, (*Item)(nil), (*Order)(nil), (*OrderToItem)(nil))

	items := []Item{
		{ID: 1},
		{ID: 2},
	}
	_, err := db.NewInsert().Model(&items).Exec(ctx)
	require.NoError(t, err)

	orders := []Order{
		{ID: 10},
		{ID: 11},
	}
	_, err = db.NewInsert().Model(&orders).Exec(ctx)
	require.NoError(t, err)

	orderItems := []OrderToItem{
		{OrderID: 10, ItemID: 1},
		{OrderID: 10, ItemID: 2},
		{OrderID: 11, ItemID: 2},
	}
	_, err = db.NewInsert().Model(&orderItems).Exec(ctx)
	require.NoError(t, err)

	var bare []Order
	err = db.NewSelect().Model(&bare).Relation("Items").Order("id").Scan(ctx)
	require.NoError(t, err)
	require.Len(t, bare, 2)
	require.Len(t, bare[0].Items, 2)
	require.Len(t, bare[1].Items, 1)

	var wrapped []OrderWrap
	err = db.NewSelect().Model(&wrapped).Relation("Items").Order("id").Scan(ctx)
	require.NoError(t, err)
	require.Len(t, wrapped, 2)
	require.Len(t, wrapped[1].Items, 1)
}

// testRelationsOnSharedBaseModel checks that relations loaded on a model that is
// reachable from several base rows are not appended once per row. See #1386.
func testRelationsOnSharedBaseModel(t *testing.T, db *bun.DB) {
	type Tag struct {
		bun.BaseModel `bun:"table:tags,alias:tag"`

		ID   int64 `bun:",pk"`
		Name string
	}

	type Note struct {
		bun.BaseModel `bun:"table:notes,alias:note"`

		ID     int64 `bun:",pk"`
		NodeID int64
	}

	type Node struct {
		bun.BaseModel `bun:"table:nodes,alias:node"`

		ID    int64   `bun:",pk"`
		Tags  []*Tag  `bun:"m2m:node_to_tags,join:Node=Tag"`
		Notes []*Note `bun:"rel:has-many,join:id=node_id"`
	}

	type NodeToTag struct {
		bun.BaseModel `bun:"table:node_to_tags,alias:node_to_tag"`

		NodeID int64 `bun:",pk"`
		Node   *Node `bun:"rel:belongs-to,join:node_id=id"`
		TagID  int64 `bun:",pk"`
		Tag    *Tag  `bun:"rel:belongs-to,join:tag_id=id"`
	}

	type ParentNode struct {
		bun.BaseModel `bun:"table:parent_nodes,alias:parent_node"`

		ID       int64 `bun:",pk"`
		ParentID int64
		NodeID   int64
		Node     *Node `bun:"rel:belongs-to,join:node_id=id"`
	}

	type Parent struct {
		bun.BaseModel `bun:"table:parents,alias:parent"`

		ID    int64         `bun:",pk"`
		Nodes []*ParentNode `bun:"rel:has-many,join:id=parent_id"`
	}

	type Child struct {
		bun.BaseModel `bun:"table:children,alias:child"`

		ID       int64 `bun:",pk"`
		ParentID int64
		Parent   *Parent `bun:"rel:belongs-to,join:parent_id=id"`
	}

	db.RegisterModel((*NodeToTag)(nil))

	// Every child points at the same parent, so all children end up sharing
	// a single node: the number of children must not affect the node relations.
	for _, numChildren := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("children=%d", numChildren), func(t *testing.T) {
			mustResetModel(t, ctx, db,
				(*Tag)(nil),
				(*Note)(nil),
				(*Node)(nil),
				(*NodeToTag)(nil),
				(*ParentNode)(nil),
				(*Parent)(nil),
				(*Child)(nil),
			)

			_, err := db.NewInsert().
				Model(&[]*Tag{{ID: 1, Name: "tag 1"}, {ID: 2, Name: "tag 2"}}).Exec(ctx)
			require.NoError(t, err)

			_, err = db.NewInsert().Model(&[]*Node{{ID: 1}}).Exec(ctx)
			require.NoError(t, err)

			_, err = db.NewInsert().
				Model(&[]*NodeToTag{{NodeID: 1, TagID: 1}, {NodeID: 1, TagID: 2}}).Exec(ctx)
			require.NoError(t, err)

			_, err = db.NewInsert().
				Model(&[]*Note{{ID: 1, NodeID: 1}, {ID: 2, NodeID: 1}}).Exec(ctx)
			require.NoError(t, err)

			_, err = db.NewInsert().Model(&[]*Parent{{ID: 1}}).Exec(ctx)
			require.NoError(t, err)

			_, err = db.NewInsert().
				Model(&[]*ParentNode{{ID: 1, ParentID: 1, NodeID: 1}}).Exec(ctx)
			require.NoError(t, err)

			children := make([]*Child, 0, numChildren)
			for i := 1; i <= numChildren; i++ {
				children = append(children, &Child{ID: int64(i), ParentID: 1})
			}
			_, err = db.NewInsert().Model(&children).Exec(ctx)
			require.NoError(t, err)

			var out []*Child
			err = db.NewSelect().
				Model(&out).
				Relation("Parent").
				Relation("Parent.Nodes").
				Relation("Parent.Nodes.Node").
				Relation("Parent.Nodes.Node.Tags").
				Relation("Parent.Nodes.Node.Notes").
				Scan(ctx)
			require.NoError(t, err)
			require.Len(t, out, numChildren)

			for i, child := range out {
				require.Len(t, child.Parent.Nodes, 1, "child %d", i)

				node := child.Parent.Nodes[0].Node
				require.NotNil(t, node, "child %d", i)
				require.Len(t, node.Tags, 2, "child %d", i)
				require.Len(t, node.Notes, 2, "child %d", i)
			}
		})
	}
}

type Genre struct {
	ID     int `bun:",pk"`
	Name   string
	Rating int `bun:",scanonly"`

	Books []Book `bun:"m2m:book_genres"`

	ParentID  int
	Subgenres []Genre `bun:"rel:has-many,join:id=parent_id"`
}

func (g Genre) String() string {
	return fmt.Sprintf("Genre<Id=%d Name=%q>", g.ID, g.Name)
}

type Image struct {
	ID   int `bun:",pk"`
	Path string
}

type Author struct {
	ID    int     `bun:",pk"`
	Name  string  `bun:",notnull,unique"`
	Books []*Book `bun:"rel:has-many"`

	AvatarID int
	Avatar   Image `bun:"rel:belongs-to"`
}

func (a Author) String() string {
	return fmt.Sprintf("Author<ID=%d Name=%q>", a.ID, a.Name)
}

var _ bun.BeforeAppendModelHook = (*Author)(nil)

func (*Author) BeforeAppendModel(ctx context.Context, query bun.Query) error {
	return nil
}

type BookGenre struct {
	bun.BaseModel `bun:"alias:bg"` // custom table alias

	BookID  int    `bun:",pk"`
	Book    *Book  `bun:"rel:belongs-to"`
	GenreID int    `bun:",pk"`
	Genre   *Genre `bun:"rel:belongs-to"`

	Genre_Rating int // is copied to Genre.Rating
}

type Book struct {
	ID        int `bun:",pk"`
	Title     string
	AuthorID  int
	Author    Author `bun:"rel:belongs-to"`
	EditorID  int
	Editor    *Author   `bun:"rel:belongs-to"`
	CreatedAt time.Time `bun:",nullzero,default:current_timestamp"`
	UpdatedAt time.Time `bun:",nullzero"`

	Genres       []Genre       `bun:"m2m:book_genres"` // many to many relation
	Translations []Translation `bun:"rel:has-many"`
	Comments     []Comment     `bun:"rel:has-many,join:id=trackable_id,join:type=trackable_type,polymorphic"`
}

func (b Book) String() string {
	return fmt.Sprintf("Book<Id=%d Title=%q>", b.ID, b.Title)
}

var _ bun.BeforeAppendModelHook = (*Book)(nil)

func (*Book) BeforeAppendModel(ctx context.Context, query bun.Query) error {
	return nil
}

// BookWithCommentCount is like Book model, but has additional CommentCount
// field that is used to select data into it. The use of `bun:",extend"` tag
// is essential here.
type BookWithCommentCount struct {
	Book `bun:",extend"`

	CommentCount int
}

type Translation struct {
	bun.BaseModel `bun:"alias:tr"`

	ID     int    `bun:",pk"`
	BookID int    `bun:",notnull,unique:book_id_lang"`
	Book   *Book  `bun:"rel:belongs-to"`
	Lang   string `bun:",notnull,unique:book_id_lang"`

	Comments []Comment `bun:"rel:has-many,join:id=trackable_id,join:type=trackable_type,polymorphic"`
}

type Comment struct {
	TrackableID   int    // Book.ID or Translation.ID
	TrackableType string // "book" or "translation"
	Text          string
}

type Department struct {
	bun.BaseModel `bun:"alias:d"`
	CompanyNo     string     `bun:",pk"`
	No            string     `bun:",pk"`
	Employees     []Employee `bun:"rel:has-many,join:company_no=company_no,join:no=department_no"`
}

type Employee struct {
	bun.BaseModel `bun:"alias:p"`
	CompanyNo     string `bun:",pk"`
	DepartmentNo  string `bun:",pk"`
	Name          string `bun:",pk"`
}

func createTestSchema(t *testing.T, db *bun.DB) {
	_ = db.Table(reflect.TypeFor[BookGenre]())

	models := []any{
		(*Image)(nil),
		(*Author)(nil),
		(*Book)(nil),
		(*Genre)(nil),
		(*BookGenre)(nil),
		(*Translation)(nil),
		(*Comment)(nil),
		(*Department)(nil),
		(*Employee)(nil),
	}
	for _, model := range models {
		mustResetModel(t, ctx, db, model)
	}
}

func loadTestData(t *testing.T, ctx context.Context, db *bun.DB) {
	fixture := dbfixture.New(db, dbfixture.WithTruncateTables())
	err := fixture.Load(ctx, os.DirFS("testdata"), "fixture.yaml")
	require.NoError(t, err)
}

package migrations

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Helpers for the account tables (app.*), which the schema builder makes.
// Their conventions: a UUID v7 id Postgres makes, so a row's id is known
// before the model reads it back and ids sort by creation like the job
// tables'; times in milliseconds (the cursors keep them exactly).

// lockTimeout makes a migration that must lock a crawler table (a foreign key
// to app.jobs or app.employers takes a share lock on it) fail after 10s
// instead of queueing behind a long crawler transaction, with every crawler
// write queued behind it in turn. Lasts until the migration's transaction ends.
func lockTimeout(ctx context.Context) error {
	_, err := db.Exec(ctx, "set local lock_timeout = '10s'")
	return err
}

// id adds the primary key: a UUID v7 made by Postgres.
func id(table *schema.Blueprint) {
	table.UUID("id").Primary().Default(db.Raw("uuidv7()"))
}

// moment adds a time column in milliseconds (UTC: every connection's session
// is UTC).
func moment(table *schema.Blueprint, name string) *db.Column {
	return table.Timestamp(name).Precision(3)
}

// createdAt adds created_at, filled on insert: for rows never changed after.
func createdAt(table *schema.Blueprint) {
	moment(table, "created_at").UseCurrent()
}

// timestamps adds created_at and updated_at, filled on insert (raw inserts
// leave them out), so neither is ever null.
func timestamps(table *schema.Blueprint) {
	moment(table, "created_at").UseCurrent()
	moment(table, "updated_at").UseCurrent()
}

// belongsTo adds a uuid key column with its foreign key to table's id.
func belongsTo(table *schema.Blueprint, column, references string) *db.ForeignKey {
	table.UUID(column)
	return table.Foreign(column).References(references)
}

// mayBelongTo is belongsTo for a column that may be null.
func mayBelongTo(table *schema.Blueprint, column, references string) *db.ForeignKey {
	table.UUID(column).Nullable()
	return table.Foreign(column).References(references)
}

// textArrays adds text[] columns, never null (empty is '{}'). The schema
// builder has no array type, so they are added by one plain statement.
func textArrays(ctx context.Context, table string, columns ...string) error {
	adds := make([]string, len(columns))
	for i, c := range columns {
		adds[i] = fmt.Sprintf("add column %s text[] not null default '{}'", c)
	}
	_, err := db.Exec(ctx, "alter table "+table+" "+strings.Join(adds, ", "))
	return err
}

package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// indexAccountForeignKeys indexes the foreign keys nothing else covers, so
// deleting a CV, an employer or a person doesn't scan the whole child table.
func indexAccountForeignKeys(ctx context.Context) error {
	for table, column := range map[string]string{
		"app.applications":          "resume_id",
		"app.prepared_applications": "employer_id",
		"app.admin_log_entries":     "actor_id",
		"app.job_reports":           "user_id",
	} {
		if err := schema.Alter(ctx, table, func(t *schema.Blueprint) { t.Index(column) }); err != nil {
			return err
		}
	}
	return nil
}

package pg

import "strings"

// Where gathers the conditions of a query built from filters, each with its
// own bound values (? placeholders), joined with "and".
//
//	var w pg.Where
//	w.Add("j.status = ?", status)
//	db.Select[Row](ctx, "select … from app.jobs j where "+w.SQL()+" order by …", w.Args()...)
type Where struct {
	conds []string
	args  []any
}

// Add appends one condition and the values its placeholders take.
func (w *Where) Add(cond string, args ...any) {
	w.conds = append(w.conds, "("+cond+")")
	w.args = append(w.args, args...)
}

// SQL is the conditions joined with "and"; "true" when there are none.
func (w *Where) SQL() string {
	if len(w.conds) == 0 {
		return "true"
	}
	return strings.Join(w.conds, " and ")
}

// Args are the bound values, in placeholder order.
func (w *Where) Args() []any { return w.args }

// Clone copies the conditions, so a variant can add its own.
func (w *Where) Clone() Where {
	return Where{conds: append([]string(nil), w.conds...), args: append([]any(nil), w.args...)}
}

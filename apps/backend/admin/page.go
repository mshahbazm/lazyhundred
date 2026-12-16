package admin

import "go.laravel.com/pagination"

// Page is one page of an admin list: its rows and the cursor of the next
// (nil on the last). It is a page Inertia's <InfiniteScroll> can follow
// (inertia.Scroll): the next page is asked for as ?cursor=.
type Page[T any] struct {
	Data       []T     `json:"data"`
	NextCursor *string `json:"nextCursor"`
	current    string
}

func pageOf[T any](current string, rows []T, next *string) Page[T] {
	if rows == nil {
		rows = []T{}
	}
	return Page[T]{Data: rows, NextCursor: next, current: current}
}

// ScrollMetadata tells Inertia where this page stands.
func (p Page[T]) ScrollMetadata() pagination.ScrollMetadata {
	m := pagination.ScrollMetadata{PageName: "cursor"}
	if p.current != "" {
		m.CurrentPage = p.current
	}
	if p.NextCursor != nil {
		m.NextPage = *p.NextCursor
	}
	return m
}

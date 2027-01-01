package service

import "github.com/51open-net/stocknest/pkg/db"

// listPaging returns the paging option for a list request. A page size of
// zero keeps every matching row.
func listPaging(page, size int) []db.Option {
	if size <= 0 {
		return nil
	}
	return []db.Option{db.WithPaging(int64(page), int64(size))}
}

// pageRows returns the rows of one page for a list that is already in memory.
func pageRows[T any](rows []T, page, size int) []T {
	if size <= 0 {
		return rows
	}
	offset := (page - 1) * size
	if offset < 0 {
		offset = 0
	}
	if offset >= len(rows) {
		return nil
	}
	end := offset + size
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end]
}

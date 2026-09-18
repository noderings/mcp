package backend

import "fmt"

// collectPaged walks 0-indexed pages until a short page, totalCount is met, or
// maxListPages. Hitting the page cap with more results is an error (fail closed)
// so membership does not silently miss item 101+.
func collectPaged[T any](pageSize int32, fetch func(page int32) ([]T, int32, error)) ([]T, error) {
	if pageSize <= 0 {
		pageSize = defaultListPageSize
	}
	var out []T
	for page := int32(0); page < maxListPages; page++ {
		items, total, err := fetch(page)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		if int32(len(items)) < pageSize {
			return out, nil
		}
		if total > 0 && int32(len(out)) >= total {
			return out, nil
		}
	}
	return nil, fmt.Errorf("list exceeded %d pages", maxListPages)
}

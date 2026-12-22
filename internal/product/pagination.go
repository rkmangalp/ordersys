package product

import (
	"net/url"
	"strconv"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

// Only omitted parameters receive defaults. Supplied invalid values are errors.
func parsePagination(rawQuery string) (int, int, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, 0, &ValidationError{Field: "query", Message: "query string is malformed"}
	}
	page, err := parseInteger(query, "page", defaultPage)
	if err != nil {
		return 0, 0, err
	}
	size, err := parseInteger(query, "page_size", defaultPageSize)
	if err != nil {
		return 0, 0, err
	}
	if err := validatePagination(page, size); err != nil {
		return 0, 0, err
	}
	return page, size, nil
}

func parseInteger(query url.Values, key string, fallback int) (int, error) {
	values, supplied := query[key]
	if !supplied {
		return fallback, nil
	}
	if len(values) != 1 {
		return 0, &ValidationError{Field: key, Message: key + " must be supplied once"}
	}
	value, err := strconv.Atoi(values[0])
	if err != nil {
		return 0, &ValidationError{Field: key, Message: key + " must be an integer"}
	}
	return value, nil
}

func validatePagination(page, size int) error {
	if page < 1 {
		return &ValidationError{Field: "page", Message: "page must be at least 1"}
	}
	if size < 1 || size > maxPageSize {
		return &ValidationError{Field: "page_size", Message: "page_size must be between 1 and 100"}
	}
	maxInt := int(^uint(0) >> 1)
	if page-1 > maxInt/size {
		return &ValidationError{Field: "page", Message: "page is too large"}
	}
	return nil
}

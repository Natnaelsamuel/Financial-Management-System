package httpapi

import (
	"errors"
	"net/url"
	"strconv"
)

func Pagination(query url.Values) (page, size int32, err error) {
	page = 1
	size = 25
	if value := query.Get("page"); value != "" {
		number, err := strconv.ParseInt(value, 10, 32)
		if err != nil || number < 1 {
			return 0, 0, errors.New("invalid page")
		}
		page = int32(number)
	}
	if value := query.Get("page_size"); value != "" {
		number, err := strconv.ParseInt(value, 10, 32)
		if err != nil || number < 1 || number > 100 {
			return 0, 0, errors.New("invalid page_size")
		}
		size = int32(number)
	}
	return page, size, nil
}

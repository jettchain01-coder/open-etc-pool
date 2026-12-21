package proxy

import (
	"sort"
	"strconv"
)

func oldestHexJobID(ids []string) string {
	var oldest string
	var lowest uint64
	for _, id := range ids {
		n, err := strconv.ParseUint(id, 16, 64)
		if err != nil {
			continue
		}
		if oldest == "" || n < lowest {
			oldest = id
			lowest = n
		}
	}
	if oldest != "" {
		return oldest
	}
	if len(ids) == 0 {
		return ""
	}
	sort.Strings(ids)
	return ids[0]
}

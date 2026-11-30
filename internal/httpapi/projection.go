package httpapi

import "github.com/XiBeiChuiWang/cclow/internal/core"

func mapValues[A, B any](items []A, project func(A) B) []B {
	result := make([]B, 0, len(items))
	for _, item := range items {
		result = append(result, project(item))
	}
	return result
}
func mapPage[A, B any](page core.Page[A], project func(A) B) core.Page[B] {
	return core.Page[B]{Items: mapValues(page.Items, project), NextCursor: page.NextCursor, HasMore: page.HasMore}
}

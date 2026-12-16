package uidata

import "github.com/lukassto/zaslon/internal/uiapi"

type bucketIn struct {
	key   string
	count int
}

func toBuckets(in []bucketIn) []uiapi.Bucket {
	out := make([]uiapi.Bucket, len(in))
	for i, b := range in {
		out[i] = uiapi.Bucket{Key: b.key, Count: b.count}
	}
	return out
}

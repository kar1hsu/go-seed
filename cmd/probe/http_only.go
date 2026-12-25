//go:build http_probe

package main

import (
	"context"
	"fmt"
)

func check(ctx context.Context, url string) error {
	if url == "" {
		return fmt.Errorf("pass -http")
	}
	return checkHTTP(ctx, url)
}

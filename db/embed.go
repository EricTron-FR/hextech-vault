// Package db embeds the SQL migrations.
package db

import (
	"embed"
	"sort"
)

//go:embed schema.sql migrations/*.sql
var files embed.FS

// Migrations returns the SQL of every migration in order; index 0 is schema.sql.
func Migrations() []string {
	entries, err := files.ReadDir("migrations")
	if err != nil {
		panic(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, "migrations/"+e.Name())
	}
	sort.Strings(names)
	out := []string{}
	for _, n := range append([]string{"schema.sql"}, names...) {
		b, err := files.ReadFile(n)
		if err != nil {
			panic(err)
		}
		out = append(out, string(b))
	}
	return out
}

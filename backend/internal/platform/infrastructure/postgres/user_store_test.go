package postgres_test

import (
	"context"
	"testing"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/infrastructure/postgres"
)

func TestLikePattern(t *testing.T) {
	tests := []struct{ query, want string }{
		{"", ""},
		{"amy", `%amy%`},
		{"50%", `%50\%%`},
		{"a_b", `%a\_b%`},
		{`a\b`, `%a\\b%`},
		{`\%_`, `%\\\%\_%`},
	}
	for _, tt := range tests {
		if got := postgres.LikePattern(tt.query); got != tt.want {
			t.Errorf("LikePattern(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}

// ListUsers refuses a sort key or page it does not know before it queries.
func TestListUsersRejectsUnknownSortAndPage(t *testing.T) {
	valid := application.UserFilter{Sort: application.UserSort{Key: application.UserSortEmail}, Page: 1, PageSize: 10}
	tests := map[string]func(f *application.UserFilter){
		"empty sort key": func(f *application.UserFilter) { f.Sort.Key = "" },
		"column name":    func(f *application.UserFilter) { f.Sort.Key = "display_name" },
		"page 0":         func(f *application.UserFilter) { f.Page = 0 },
		"page size 0":    func(f *application.UserFilter) { f.PageSize = 0 },
		"negative page":  func(f *application.UserFilter) { f.Page = -1 },
		"negative size":  func(f *application.UserFilter) { f.PageSize = -1 },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			f := valid
			change(&f)
			if _, err := (postgres.UserStore{}).ListUsers(context.Background(), f); err == nil {
				t.Errorf("ListUsers(%+v) = nil error, want one", f)
			}
		})
	}
}

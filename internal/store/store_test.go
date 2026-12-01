package store

import (
	"context"
	"os"
	"testing"
)

func openIntegrationTest(t *testing.T) *Store {
	t.Helper()
	url := testDatabaseURL()
	if url == "" {
		t.Skip("UMATCH_TEST_DATABASE_URL не задан")
	}
	s, err := Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func testDatabaseURL() string { return os.Getenv("UMATCH_TEST_DATABASE_URL") }

func TestPostgresStorePlaceholder(t *testing.T) {
	s := openIntegrationTest(t)
	var one int
	if err := s.DB().QueryRow(context.Background(), "SELECT 1").Scan(&one); err != nil {
		t.Fatal(err)
	}
	if one != 1 {
		t.Fatalf("got %d", one)
	}
}

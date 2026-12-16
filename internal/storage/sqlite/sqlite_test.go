package sqlite

import (
	"testing"

	"github.com/restful-otaku/j3/internal/storage"
	"github.com/restful-otaku/j3/internal/storage/storagetest"
)

func TestSQLiteContract(t *testing.T) {
	storagetest.RunContract(t, func(t *testing.T) storage.DB {
		d, err := Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	})
}

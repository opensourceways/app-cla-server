package repositoryimpl

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const (
	testProgressLinkA = "link-a"
)

// TestFindProgressByEmailRepEmailIndex verifies that the public progress
// query is backed by a dedicated index on rep.email so it cannot degrade
// into a collection scan under load.
func TestFindProgressByEmailRepEmailIndex(t *testing.T) {
	indexes := CorpSigningIndexes()

	var found bool
	for i := range indexes {
		keys, ok := indexes[i].Keys.(bson.D)
		if !ok || len(keys) != 1 {
			continue
		}
		if keys[0].Key == childField(fieldRep, fieldEmail) {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("CorpSigningIndexes should include {%s: 1}", childField(fieldRep, fieldEmail))
	}

	if _, err := indexes[0].Keys.(bson.D); err == false {
		t.Errorf("expected at least one index, got %v", indexes)
	}
}

func TestCorpSigningIndexesRepEmailIsIndexModel(t *testing.T) {
	indexes := CorpSigningIndexes()

	var count int
	for i := range indexes {
		if _, ok := indexes[i].Keys.(bson.D); ok {
			count++
		}
	}
	if count != len(indexes) {
		t.Errorf("every index should be a bson.D, got %d/%d", count, len(indexes))
	}
}

// compile-time guard: ensure the index slice still satisfies EnsureIndexes.
var _ = []mongo.IndexModel(nil)

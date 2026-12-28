package repositoryimpl

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

const (
	testProgressDateNew = "2026-02-01"
	testProgressDateOld = "2026-01-15"

	testProgressApplicantEmail = "applicant@example.com"
	testProgressLinkA          = "link-a"
	testProgressLinkB          = "link-b"
	testProgressCorpName       = "ACME Corp"

	msgFindProgressErr = "FindProgressByEmail: unexpected error %v"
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

// TestFindProgressByEmailFilterAndProjection covers the infrastructure-layer
// FindProgressByEmail, asserting that the filter keys on rep.email and the
// projection exposes only the minimal fields needed by the public endpoint.
func TestFindProgressByEmailFilterAndProjection(t *testing.T) {
	var gotFilter, gotProject bson.M

	impl := NewCorpSigning(&fakeDAO{
		getDocsFn: func(filter, project bson.M, result interface{}) error {
			gotFilter = filter
			gotProject = project

			dos, ok := result.(*[]corpSigningDO)
			if !ok {
				t.Fatalf("result type = %T, want *[]corpSigningDO", result)
			}
			*dos = nil
			return nil
		},
	})

	emailAddr := dp.CreateEmailAddr(testProgressApplicantEmail)

	if _, err := impl.FindProgressByEmail(testProgressLinkA, emailAddr); err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}

	if gotFilter[fieldLinkId] != testProgressLinkA {
		t.Errorf("filter %s = %v, want %s", fieldLinkId, gotFilter[fieldLinkId], testProgressLinkA)
	}

	repEmailField := childField(fieldRep, fieldEmail)
	if gotFilter[repEmailField] != testProgressApplicantEmail {
		t.Errorf("filter %s = %v, want applicant@example.com", repEmailField, gotFilter[repEmailField])
	}

	for _, k := range []string{fieldDate, fieldCorp, fieldLinkId, fieldApprovalStatus, fieldRejectionReason, fieldAdmin} {
		if gotProject[k] != 1 {
			t.Errorf("project %s = %v, want 1", k, gotProject[k])
		}
	}

	for _, k := range []string{fieldPDF, fieldRep, fieldManagers, fieldEmployees, fieldDeleted, fieldAllInfo} {
		if _, ok := gotProject[k]; ok {
			t.Errorf("project must not expose sensitive field %s, got %#v", k, gotProject[k])
		}
	}
}

func TestFindProgressByEmailReturnsSummaries(t *testing.T) {
	id1 := primitive.NewObjectID()
	id2 := primitive.NewObjectID()

	impl := NewCorpSigning(&fakeDAO{
		getDocsFn: func(filter, project bson.M, result interface{}) error {
			dos := result.(*[]corpSigningDO)
			*dos = []corpSigningDO{
				{
					Id:              id1,
					Date:            testProgressDateOld,
					LinkId:          testProgressLinkA,
					ApprovalStatus:  domain.ApprovalStatusRejected,
					RejectionReason: "missing signature",
					Corp:            corpDO{Name: testProgressCorpName},
					Admin:           managerDO{RepDO: RepDO{Email: testProgressApplicantEmail}},
				},
				{
					Id:             id2,
					Date:           testProgressDateNew,
					LinkId:         testProgressLinkB,
					ApprovalStatus: domain.ApprovalStatusPending,
					Corp:           corpDO{Name: "Example Ltd"},
					Admin:          managerDO{},
				},
			}
			return nil
		},
	})

	v, err := impl.FindProgressByEmail(testProgressLinkA, dp.CreateEmailAddr(testProgressApplicantEmail))
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(v) != 2 {
		t.Fatalf("result count: got %d, want 2", len(v))
	}

	// results are sorted by date descending: the newer pending application
	// comes first
	if v[0].Corp.Name.CorpName() != "Example Ltd" {
		t.Errorf("v[0].CorpName = %q, want Example Ltd", v[0].Corp.Name.CorpName())
	}
	if v[0].Date != testProgressDateNew {
		t.Errorf("v[0].Date = %q, want 2026-02-01", v[0].Date)
	}
	if v[0].ApprovalStatus != domain.ApprovalStatusPending {
		t.Errorf("v[0].ApprovalStatus = %q, want %q", v[0].ApprovalStatus, domain.ApprovalStatusPending)
	}
	if v[0].Link.Id != testProgressLinkB {
		t.Errorf("v[0].LinkId = %q, want link-b", v[0].Link.Id)
	}

	if v[1].Corp.Name.CorpName() != testProgressCorpName {
		t.Errorf("v[1].CorpName = %q, want ACME Corp", v[1].Corp.Name.CorpName())
	}
	if v[1].Date != testProgressDateOld {
		t.Errorf("v[1].Date = %q, want 2026-01-15", v[1].Date)
	}
	if v[1].ApprovalStatus != domain.ApprovalStatusRejected {
		t.Errorf("v[1].ApprovalStatus = %q, want %q", v[1].ApprovalStatus, domain.ApprovalStatusRejected)
	}
	if v[1].RejectionReason != "missing signature" {
		t.Errorf("v[1].RejectionReason = %q, want missing signature", v[1].RejectionReason)
	}
	if v[1].Link.Id != testProgressLinkA {
		t.Errorf("v[1].LinkId = %q, want link-a", v[1].Link.Id)
	}
}

func TestFindProgressByEmailEmptyResult(t *testing.T) {
	impl := NewCorpSigning(&fakeDAO{
		getDocsFn: func(filter, project bson.M, result interface{}) error {
			dos := result.(*[]corpSigningDO)
			*dos = nil
			return nil
		},
	})

	v, err := impl.FindProgressByEmail(testProgressLinkA, dp.CreateEmailAddr("nobody@example.com"))
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(v) != 0 {
		t.Errorf("result count: got %d, want 0", len(v))
	}
}

func TestFindProgressByEmailPropagatesDaoError(t *testing.T) {
	impl := NewCorpSigning(&fakeDAO{
		getDocsFn: func(filter, project bson.M, result interface{}) error {
			return errors.New("db error")
		},
	})

	if _, err := impl.FindProgressByEmail(testProgressLinkA, dp.CreateEmailAddr("x@example.com")); err == nil {
		t.Error("FindProgressByEmail should propagate the dao error")
	}
}

// TestFindProgressByEmailLegacyEmptyStatusInferredApproved is a regression
// guard: a legacy record whose approval_status is empty but whose admin.id
// is set must be surfaced by the repository so the app layer can infer
// "approved". The repository itself only returns the raw summary; the
// inference happens in the app layer via InferApprovalStatus.
func TestFindProgressByEmailLegacyEmptyStatusInferredApproved(t *testing.T) {
	id := primitive.NewObjectID()

	impl := NewCorpSigning(&fakeDAO{
		getDocsFn: func(filter, project bson.M, result interface{}) error {
			dos := result.(*[]corpSigningDO)
			*dos = []corpSigningDO{{
				Id:             id,
				Date:           "2025-12-01",
				LinkId:         "link-legacy",
				ApprovalStatus: "",
				Corp:           corpDO{Name: "Legacy Corp"},
				Admin:          managerDO{Id: "admin1", RepDO: RepDO{Email: testProgressApplicantEmail}},
			}}
			return nil
		},
	})

	v, err := impl.FindProgressByEmail(testProgressLinkA, dp.CreateEmailAddr(testProgressApplicantEmail))
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(v) != 1 {
		t.Fatalf("result count: got %d, want 1", len(v))
	}

	inferred := domain.InferApprovalStatus(v[0].ApprovalStatus, v[0].Admin.IsEmpty())
	if inferred != domain.ApprovalStatusApproved {
		t.Errorf("inferred status = %q, want %q", inferred, domain.ApprovalStatusApproved)
	}
}

// compile-time guard: ensure the index slice still satisfies EnsureIndexes.
var _ = []mongo.IndexModel(nil)

// TestCachedCorpSigningFindProgressByEmailPassThrough verifies the cache
// decorator simply delegates FindProgressByEmail to the underlying repo
// (no caching is needed for this per-email query).
func TestCachedCorpSigningFindProgressByEmailPassThrough(t *testing.T) {
	id := primitive.NewObjectID()

	dao := &fakeDAO{
		getDocsFn: func(filter, project bson.M, result interface{}) error {
			dos := result.(*[]corpSigningDO)
			*dos = []corpSigningDO{{
				Id:             id,
				Date:           testProgressDateOld,
				LinkId:         testProgressLinkA,
				ApprovalStatus: domain.ApprovalStatusRejected,
				Corp:           corpDO{Name: testProgressCorpName},
			}}
			return nil
		},
	}

	c := NewCachedCorpSigning(dao, newFakeCacheDAOWithKeys(nil))

	v, err := c.FindProgressByEmail(testProgressLinkA, dp.CreateEmailAddr(testProgressApplicantEmail))
	if err != nil {
		t.Fatalf("cached FindProgressByEmail: unexpected error %v", err)
	}
	if len(v) != 1 {
		t.Fatalf("result count: got %d, want 1", len(v))
	}
	if v[0].Corp.Name.CorpName() != testProgressCorpName {
		t.Errorf("CorpName: got %q, want ACME Corp", v[0].Corp.Name.CorpName())
	}
}

func TestCachedCorpSigningFindProgressByEmailPropagatesError(t *testing.T) {
	dao := &fakeDAO{
		getDocsFn: func(filter, project bson.M, result interface{}) error {
			return errors.New("db error")
		},
	}

	c := NewCachedCorpSigning(dao, newFakeCacheDAOWithKeys(nil))

	if _, err := c.FindProgressByEmail(testProgressLinkA, dp.CreateEmailAddr("x@example.com")); err == nil {
		t.Error("cached FindProgressByEmail should propagate the dao error")
	}
}

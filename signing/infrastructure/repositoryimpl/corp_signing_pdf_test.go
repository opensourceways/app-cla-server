package repositoryimpl

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"

	commonRepo "github.com/opensourceways/app-cla-server/common/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

const testPDFBytes = "%PDF-1.4 fake pdf content"

type fakeDAOForPDF struct {
	dao

	insertIfNotExistsDoc bson.M
	insertIfNotExistsId  string

	updateDocFilter bson.M
	updateDocDoc    bson.M
	updateDocVer    int
}

func (f *fakeDAOForPDF) IsDocExists(err error) bool { return false }

func (f *fakeDAOForPDF) IsDocNotExists(err error) bool { return false }

func (f *fakeDAOForPDF) DocIdFilter(s string) (bson.M, error) {
	return bson.M{"_id": s}, nil
}

func (f *fakeDAOForPDF) InsertDocIfNotExists(filter, doc bson.M) (string, error) {
	f.insertIfNotExistsDoc = doc
	return f.insertIfNotExistsId, nil
}

func (f *fakeDAOForPDF) UpdateDoc(filter bson.M, doc bson.M, version int) error {
	f.updateDocFilter = filter
	f.updateDocDoc = doc
	f.updateDocVer = version
	return nil
}

func newCorpSigningForPDFTest() *domain.CorpSigning {
	return &domain.CorpSigning{
		Link: domain.LinkInfo{
			Id:      "link1",
			CLAInfo: domain.CLAInfo{CLAId: "cla1", Language: dp.CreateLanguage("en")},
		},
		Rep:  domain.Representative{Name: dp.CreateName("Rep"), EmailAddr: dp.CreateEmailAddr("rep@test.com")},
		Corp: domain.Corporation{Name: dp.CreateCorpName("Corp"), PrimaryEmailDomain: "test.com"},
	}
}

func TestAddWithPDF_StoresPDFAndHasPDF(t *testing.T) {
	fake := &fakeDAOForPDF{insertIfNotExistsId: "new-id"}
	impl := &corpSigning{dao: fake}

	cs := newCorpSigningForPDFTest()
	pdf := []byte(testPDFBytes)

	if err := impl.AddWithPDF(cs, pdf); err != nil {
		t.Fatalf("AddWithPDF: unexpected error %v", err)
	}

	doc := fake.insertIfNotExistsDoc
	if doc == nil {
		t.Fatal("InsertDocIfNotExists was not called")
	}

	pdfField, ok := doc[fieldPDF]
	if !ok {
		t.Fatal("doc should contain pdf field")
	}
	pdfBytes, ok := pdfField.([]byte)
	if !ok || string(pdfBytes) != testPDFBytes {
		t.Errorf("doc pdf field: got %v, want %q", pdfField, testPDFBytes)
	}

	hasPDFField, ok := doc[fieldHasPDF]
	if !ok {
		t.Fatal("doc should contain has_pdf field")
	}
	hasPDF, ok := hasPDFField.(bool)
	if !ok || !hasPDF {
		t.Errorf("doc has_pdf field: got %v, want true", hasPDFField)
	}

	if v, ok := doc[fieldVersion]; !ok || v != 0 {
		t.Errorf("doc version: got %v, want 0", v)
	}
}

func TestAddWithPDF_PropagatesDuplicateError(t *testing.T) {
	fake := &fakeDAOForPDFDup{}
	impl := &corpSigning{dao: fake}

	cs := newCorpSigningForPDFTest()
	err := impl.AddWithPDF(cs, []byte(testPDFBytes))
	if err == nil {
		t.Fatal("AddWithPDF: expected error for duplicate")
	}
}

type fakeDAOForPDFDup struct {
	dao
}

func (f *fakeDAOForPDFDup) IsDocExists(err error) bool { return true }

func (f *fakeDAOForPDFDup) DocIdFilter(s string) (bson.M, error) {
	return bson.M{"_id": s}, nil
}

func (f *fakeDAOForPDFDup) InsertDocIfNotExists(filter, doc bson.M) (string, error) {
	return "", errDuplicate
}

var errDuplicate = &simpleErr{msg: "duplicate"}

type simpleErr struct{ msg string }

func (e *simpleErr) Error() string { return e.msg }

func TestUpdateApplicationWithPDF_SetsPDFAndHasPDF(t *testing.T) {
	fake := &fakeDAOForPDF{}
	impl := &corpSigning{dao: fake}

	cs := newCorpSigningForPDFTest()
	cs.Id = "cs-id-1"
	cs.Version = 3
	pdf := []byte(testPDFBytes)

	if err := impl.UpdateApplicationWithPDF(cs, pdf); err != nil {
		t.Fatalf("UpdateApplicationWithPDF: unexpected error %v", err)
	}

	if fake.updateDocDoc == nil {
		t.Fatal("UpdateDoc was not called")
	}

	pdfField, ok := fake.updateDocDoc[fieldPDF]
	if !ok {
		t.Fatal("updateDoc should contain pdf field")
	}
	pdfBytes, ok := pdfField.([]byte)
	if !ok || string(pdfBytes) != testPDFBytes {
		t.Errorf("updateDoc pdf field: got %v, want %q", pdfField, testPDFBytes)
	}

	hasPDFField, ok := fake.updateDocDoc[fieldHasPDF]
	if !ok {
		t.Fatal("updateDoc should contain has_pdf field")
	}
	hasPDF, ok := hasPDFField.(bool)
	if !ok || !hasPDF {
		t.Errorf("updateDoc has_pdf field: got %v, want true", hasPDFField)
	}

	if fake.updateDocVer != 3 {
		t.Errorf("UpdateDoc version: got %d, want 3", fake.updateDocVer)
	}
}

func TestUpdateApplicationWithPDF_SetsCorrectFields(t *testing.T) {
	fake := &fakeDAOForPDF{}
	impl := &corpSigning{dao: fake}

	cs := newCorpSigningForPDFTest()
	cs.Id = "cs-id-2"
	cs.Date = "2024-06-01"
	cs.ApprovalStatus = domain.ApprovalStatusPending

	if err := impl.UpdateApplicationWithPDF(cs, []byte(testPDFBytes)); err != nil {
		t.Fatalf("UpdateApplicationWithPDF: unexpected error %v", err)
	}

	doc := fake.updateDocDoc

	if doc[fieldDate] != "2024-06-01" {
		t.Errorf("updateDoc date: got %v, want 2024-06-01", doc[fieldDate])
	}

	if doc[fieldApprovalStatus] != domain.ApprovalStatusPending {
		t.Errorf("updateDoc approval_status: got %v, want %q", doc[fieldApprovalStatus], domain.ApprovalStatusPending)
	}
}

type fakeDAOForPDFNotFound struct {
	dao
}

func (f *fakeDAOForPDFNotFound) IsDocNotExists(err error) bool { return true }

func (f *fakeDAOForPDFNotFound) DocIdFilter(s string) (bson.M, error) {
	return bson.M{"_id": s}, nil
}

func (f *fakeDAOForPDFNotFound) UpdateDoc(filter bson.M, doc bson.M, version int) error {
	return errDocNotExists
}

var errDocNotExists = &simpleErr{msg: "doc not exists"}

func TestUpdateApplicationWithPDF_DocNotExistsReturnsConcurrentUpdating(t *testing.T) {
	fake := &fakeDAOForPDFNotFound{}
	impl := &corpSigning{dao: fake}

	cs := newCorpSigningForPDFTest()
	cs.Id = "cs-id-3"

	err := impl.UpdateApplicationWithPDF(cs, []byte(testPDFBytes))
	if err == nil {
		t.Fatal("UpdateApplicationWithPDF: expected error for doc not exists")
	}

	if !commonRepo.IsErrorConcurrentUpdating(err) {
		t.Errorf("expected concurrent updating error, got %v", err)
	}
}

func TestCachedAddWithPDFInvalidatesCacheOnSuccess(t *testing.T) {
	cache := newFakeCacheDAOWithKeys([]string{"corp_signing:page:link1:1:10:false:"})
	cache.delWg.Add(1)

	fake := &fakeDAOForPDF{insertIfNotExistsId: "new-id"}
	c := NewCachedCorpSigning(fake, cache)

	cs := newCorpSigningForPDFTest()

	if err := c.AddWithPDF(cs, []byte(testPDFBytes)); err != nil {
		t.Fatalf("cached AddWithPDF: unexpected error %v", err)
	}

	done := make(chan struct{})
	go func() {
		cache.delWg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for cache invalidation after AddWithPDF")
	}

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if !cache.delCalled {
		t.Error("Del should be called after successful AddWithPDF")
	}
}

func TestCachedUpdateApplicationWithPDFInvalidatesCacheOnSuccess(t *testing.T) {
	cache := newFakeCacheDAOWithKeys([]string{"corp_signing:page:link1:1:10:false:"})
	cache.delWg.Add(1)

	fake := &fakeDAOForPDF{}
	c := NewCachedCorpSigning(fake, cache)

	cs := newCorpSigningForPDFTest()
	cs.Id = "cs-id-cache"

	if err := c.UpdateApplicationWithPDF(cs, []byte(testPDFBytes)); err != nil {
		t.Fatalf("cached UpdateApplicationWithPDF: unexpected error %v", err)
	}

	done := make(chan struct{})
	go func() {
		cache.delWg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for cache invalidation after UpdateApplicationWithPDF")
	}

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if !cache.delCalled {
		t.Error("Del should be called after successful UpdateApplicationWithPDF")
	}
}

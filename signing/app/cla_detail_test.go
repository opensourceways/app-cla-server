package app

import (
	"testing"

	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/claservice"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
	"github.com/stretchr/testify/assert"
)

type fakeCLAServiceForCLADetail struct {
	claservice.CLAService

	localFilePathFn func(*domain.CLAIndex) string
	getClaIdFn      func(linkId string, claType dp.CLAType, language dp.Language) string

	localFilePathCalledWith *domain.CLAIndex
	getClaIdCalledWith      struct {
		linkId   string
		claType  dp.CLAType
		language dp.Language
	}
}

func (f *fakeCLAServiceForCLADetail) CLALocalFilePath(idx *domain.CLAIndex) string {
	f.localFilePathCalledWith = idx
	if f.localFilePathFn != nil {
		return f.localFilePathFn(idx)
	}
	return "/tmp/fake_cla.pdf"
}

func (f *fakeCLAServiceForCLADetail) GetClaId(linkId string, claType dp.CLAType, language dp.Language) string {
	f.getClaIdCalledWith.linkId = linkId
	f.getClaIdCalledWith.claType = claType
	f.getClaIdCalledWith.language = language
	if f.getClaIdFn != nil {
		return f.getClaIdFn(linkId, claType, language)
	}
	return ""
}

func newCLAServiceForDetailTest(linkRepo repository.Link, claSvc claservice.CLAService) *claService {
	return &claService{
		repo: linkRepo,
		cla:  claSvc,
	}
}

// ---- CorpCLADetail ----

func TestCorpCLADetailNotManager(t *testing.T) {
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{Id: linkId, Submitter: "other-user"}, nil
		},
	}

	s := newCLAServiceForDetailTest(linkRepo, &fakeCLAServiceForCLADetail{})

	_, err := s.CorpCLADetail(testCommunityManagerUserId, testLinkId, "0")
	assert.Error(t, err)
}

func TestCorpCLADetailCLANotFound(t *testing.T) {
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{
				Id:        linkId,
				Submitter: testCommunityManagerUserId,
				CLAs:      []domain.CLA{},
			}, nil
		},
	}

	s := newCLAServiceForDetailTest(linkRepo, &fakeCLAServiceForCLADetail{})

	_, err := s.CorpCLADetail(testCommunityManagerUserId, testLinkId, "99")
	assert.Error(t, err)
}

func TestCorpCLADetailIndividualType(t *testing.T) {
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{
				Id:        linkId,
				Submitter: testCommunityManagerUserId,
				CLAs: []domain.CLA{
					{
						Id:       "0",
						Type:     dp.CreateCLAType("individual"),
						Language: dp.CreateLanguage("zh"),
					},
				},
			}, nil
		},
	}

	s := newCLAServiceForDetailTest(linkRepo, &fakeCLAServiceForCLADetail{})

	_, err := s.CorpCLADetail(testCommunityManagerUserId, testLinkId, "0")
	assert.Error(t, err)
}

func TestCorpCLADetailSuccess(t *testing.T) {
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{
				Id:        linkId,
				Submitter: testCommunityManagerUserId,
				CLAs: []domain.CLA{
					{
						Id:       "1",
						Type:     dp.CreateCLAType("corporation"),
						Language: dp.CreateLanguage("zh"),
						Fields: []domain.Field{
							{Id: "f1", Required: true},
						},
					},
				},
			}, nil
		},
	}

	fakeCla := &fakeCLAServiceForCLADetail{}
	s := newCLAServiceForDetailTest(linkRepo, fakeCla)

	dto, err := s.CorpCLADetail(testCommunityManagerUserId, testLinkId, "1")
	assert.NoError(t, err)
	assert.Equal(t, "1", dto.Id)
	assert.Equal(t, "zh", dto.Language)
	assert.Len(t, dto.Fileds, 1)
	assert.NotEmpty(t, dto.LocalFile)
	assert.NotNil(t, fakeCla.localFilePathCalledWith)
	assert.Equal(t, testLinkId, fakeCla.localFilePathCalledWith.LinkId)
	assert.Equal(t, "1", fakeCla.localFilePathCalledWith.CLAId)
}

// ---- DiffPreviewCLA ----

func TestDiffPreviewCLANotManager(t *testing.T) {
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{Id: linkId, Submitter: "other-user"}, nil
		},
	}

	s := newCLAServiceForDetailTest(linkRepo, &fakeCLAServiceForCLADetail{})

	_, _, err := s.DiffPreviewCLA(testCommunityManagerUserId, testLinkId, dp.CreateCLAType("corporation"), dp.CreateLanguage("zh"))
	assert.Error(t, err)
}

func TestDiffPreviewCLANoExistingCLA(t *testing.T) {
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{Id: linkId, Submitter: testCommunityManagerUserId}, nil
		},
	}

	fakeCla := &fakeCLAServiceForCLADetail{
		getClaIdFn: func(linkId string, claType dp.CLAType, language dp.Language) string {
			return ""
		},
	}
	s := newCLAServiceForDetailTest(linkRepo, fakeCla)

	oldId, oldFile, err := s.DiffPreviewCLA(testCommunityManagerUserId, testLinkId, dp.CreateCLAType("corporation"), dp.CreateLanguage("zh"))
	assert.NoError(t, err)
	assert.Empty(t, oldId)
	assert.Empty(t, oldFile)
}

func TestDiffPreviewCLAWithExistingCLA(t *testing.T) {
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{Id: linkId, Submitter: testCommunityManagerUserId}, nil
		},
	}

	fakeCla := &fakeCLAServiceForCLADetail{
		getClaIdFn: func(linkId string, claType dp.CLAType, language dp.Language) string {
			return "2"
		},
	}
	s := newCLAServiceForDetailTest(linkRepo, fakeCla)

	oldId, oldFile, err := s.DiffPreviewCLA(testCommunityManagerUserId, testLinkId, dp.CreateCLAType("corporation"), dp.CreateLanguage("zh"))
	assert.NoError(t, err)
	assert.Equal(t, "2", oldId)
	assert.NotEmpty(t, oldFile)
	assert.NotNil(t, fakeCla.localFilePathCalledWith)
	assert.Equal(t, testLinkId, fakeCla.localFilePathCalledWith.LinkId)
	assert.Equal(t, "2", fakeCla.localFilePathCalledWith.CLAId)
}

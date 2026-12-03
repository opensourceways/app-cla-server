package app

import (
	"github.com/opensourceways/obs-sdk/go/log"

	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/claservice"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/watch"
)

func NewCLAService(
	repo repository.Link,
	cla claservice.CLAService,
	cs repository.CorpSigning,
	individual repository.IndividualSigning,
) *claService {
	return &claService{
		repo:       repo,
		cla:        cla,
		cs:         cs,
		individual: individual,
	}
}

type CLAService interface {
	Add(cmd *CmdToAddCLA) error
	Update(cmd *CmdToUpdateCLA) error
	Remove(cmd *CmdToRemoveCLA) error
	CLALocalFilePath(domain.CLAIndex) string
	List(userId, linkId string) ([]CLADTO, []CLADTO, error)
	CorpCLADetail(userId, linkId, claId string) (CLADetailDTO, error)
	DiffPreviewCLA(userId, linkId string, claType dp.CLAType, language dp.Language) (string, string, error)
}

type claService struct {
	repo       repository.Link
	cla        claservice.CLAService
	cs         repository.CorpSigning
	individual repository.IndividualSigning
}

func (s *claService) Add(cmd *CmdToAddCLA) error {
	link, err := checkIfCommunityManager(cmd.UserId, cmd.LinkId, s.repo)
	if err != nil {
		return err
	}

	cla := cmd.toCLA()

	return s.cla.Add(link, &cla)
}

func (s *claService) Update(cmd *CmdToUpdateCLA) error {
	link, err := checkIfCommunityManager(cmd.UserId, cmd.LinkId, s.repo)
	if err != nil {
		return err
	}

	cla := cmd.newCLA()

	if err = s.cla.Update(link, &cla); err != nil {
		return err
	}

	if err = s.cs.SetPendingCLAForLink(cmd.LinkId, cla.Id); err != nil {
		log.Error("set pending CLA for link failed", "link_id", cmd.LinkId, "error", err)
	}

	watch.TriggerNotify()

	return nil
}

func (s *claService) Remove(cmd *CmdToRemoveCLA) error {
	link, err := checkIfCommunityManager(cmd.UserId, cmd.LinkId, s.repo)
	if err != nil {
		return err
	}

	cla := link.FindCLA(cmd.CLAId)
	if cla == nil {
		return domain.NewDomainError(domain.ErrorCodeCLANotExists)
	}

	if err := s.checkIfCanRemove(&cmd.CLAIndex, cla.Type); err != nil {
		return err
	}

	err = s.repo.RemoveCLA(link, cla)
	if err == nil {
		s.cla.RemoveCLA(link.Id, cla.Id)
	}

	return err
}

func (s *claService) checkIfCanRemove(cmd *domain.CLAIndex, t dp.CLAType) error {
	var v bool
	var err error

	if dp.IsCLATypeIndividual(t) {
		v, err = s.checkIfCanRemoveIndividualCLA(cmd)
	} else {
		v, err = s.checkIfCanRemoveCorpCLA(cmd)
	}

	if err != nil {
		return err
	}

	if !v {
		return domain.NewDomainError(domain.ErrorCodeCLACanNotRemove)
	}

	return nil
}

func (s *claService) checkIfCanRemoveIndividualCLA(cmd *domain.CLAIndex) (bool, error) {
	v, err := s.individual.HasSignedCLA(cmd)
	if err != nil {
		return v, err
	}
	if v {
		return false, nil
	}

	v, err = s.cs.HasSignedCLA(cmd, dp.CLATypeIndividual)

	return !v, err
}

func (s *claService) checkIfCanRemoveCorpCLA(cmd *domain.CLAIndex) (bool, error) {
	v, err := s.cs.HasSignedCLA(cmd, dp.CLATypeCorp)

	return !v, err
}

func (s *claService) List(userId, linkId string) (individuals []CLADTO, corps []CLADTO, err error) {
	v, err := checkIfCommunityManager(userId, linkId, s.repo)
	if err != nil {
		return
	}

	corps = make([]CLADTO, 0, len(v.CLAs))
	individuals = make([]CLADTO, 0, len(v.CLAs))

	for i := range v.CLAs {
		item := &v.CLAs[i]

		dto := CLADTO{
			Id:        item.Id,
			URL:       item.URL.URL(),
			Type:      item.Type.CLAType(),
			Language:  item.Language.Language(),
			UpdatedAt: item.UpdatedAt,
		}

		if dp.IsCLATypeIndividual(item.Type) {
			individuals = append(individuals, dto)
		} else {
			corps = append(corps, dto)
		}
	}

	return
}

func (s *claService) CLALocalFilePath(index domain.CLAIndex) string {
	return s.cla.CLALocalFilePath(&index)
}

func (s *claService) CorpCLADetail(userId, linkId, claId string) (CLADetailDTO, error) {
	link, err := checkIfCommunityManager(userId, linkId, s.repo)
	if err != nil {
		return CLADetailDTO{}, err
	}

	cla := link.FindCLA(claId)
	if cla == nil {
		return CLADetailDTO{}, domain.NewNotFoundDomainError(domain.ErrorCodeCLANotExists)
	}

	if dp.IsCLATypeIndividual(cla.Type) {
		return CLADetailDTO{}, domain.NewDomainError(domain.ErrorCodeCLANotCorp)
	}

	return CLADetailDTO{
		Id:        cla.Id,
		Fileds:    cla.Fields,
		Language:  cla.Language.Language(),
		LocalFile: s.cla.CLALocalFilePath(&domain.CLAIndex{LinkId: linkId, CLAId: claId}),
	}, nil
}

func (s *claService) DiffPreviewCLA(userId, linkId string, claType dp.CLAType, language dp.Language) (string, string, error) {
	if _, err := checkIfCommunityManager(userId, linkId, s.repo); err != nil {
		return "", "", err
	}

	oldId := s.cla.GetClaId(linkId, claType, language)
	if oldId == "" {
		return "", "", nil
	}

	oldFile := s.cla.CLALocalFilePath(&domain.CLAIndex{LinkId: linkId, CLAId: oldId})

	return oldId, oldFile, nil
}

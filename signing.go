package main

import (
	"github.com/opensourceways/app-cla-server/common/infrastructure/mongodb"
	"github.com/opensourceways/app-cla-server/common/infrastructure/redisdb"
	"github.com/opensourceways/app-cla-server/config"
	"github.com/opensourceways/app-cla-server/controllers"
	"github.com/opensourceways/app-cla-server/models"
	"github.com/opensourceways/app-cla-server/signing/adapter"
	"github.com/opensourceways/app-cla-server/signing/app"
	"github.com/opensourceways/app-cla-server/signing/domain/accesstokenservice"
	"github.com/opensourceways/app-cla-server/signing/domain/claservice"
	"github.com/opensourceways/app-cla-server/signing/domain/emailcredential"
	"github.com/opensourceways/app-cla-server/signing/domain/loginservice"
	"github.com/opensourceways/app-cla-server/signing/domain/randomcode"
	"github.com/opensourceways/app-cla-server/signing/domain/userservice"
	"github.com/opensourceways/app-cla-server/signing/domain/vcservice"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/accesstokenimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/captchaimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/claconfirmtokenimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/encryptionimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/limiterimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/localclaimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/loginimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/messageimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/passwordimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/pdfratelimitimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/progressratelimitimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/randombytesimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/randomcodeimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/repositoryimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/smtpimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/symmetricencryptionimpl"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/vcratelimitimpl"
	"github.com/opensourceways/app-cla-server/signing/watch"
)

func initSigning(cfg *config.Config) error {
	symmetric, err := symmetricencryptionimpl.NewSymmetricEncryptionImpl(&cfg.Symmetric)
	if err != nil {
		return err
	}

	privacyVersion, err := parsePrivacyVersion(cfg.API.PrivacyENFile)
	if err != nil {
		return err
	}

	if err := mongodb.EnsureIndexes(
		cfg.Mongodb.Collections.CorpSigning,
		repositoryimpl.CorpSigningIndexes(),
	); err != nil {
		return err
	}

	if err := mongodb.EnsureIndexes(
		cfg.Mongodb.Collections.IndividualSigning,
		repositoryimpl.IndividualSigningIndexes(),
	); err != nil {
		return err
	}

	repo := repositoryimpl.NewCachedCorpSigning(
		mongodb.DAO(cfg.Mongodb.Collections.CorpSigning),
		redisdb.DAO(),
	)

	linkRepo := repositoryimpl.NewLink(
		mongodb.DAO(cfg.Mongodb.Collections.Link),
		mongodb.DAO(cfg.Mongodb.Collections.CLA),
	)

	pi := passwordimpl.NewPasswordImpl(&cfg.Password)
	ur := repositoryimpl.NewUser(
		mongodb.DAO(cfg.Mongodb.Collections.User),
	)
	userService := userservice.NewUserService(
		ur,
		encryptionimpl.NewEncryptionImpl(),
		pi,
	)

	loginService := loginservice.NewLoginService(
		ur,
		loginimpl.NewLoginImpl(redisdb.DAO(), &cfg.Redisdb.Login),
		encryptionimpl.NewEncryptionImpl(),
		pi,
	)

	vcService := vcservice.NewVCService(
		repositoryimpl.NewVerificationCode(
			mongodb.DAO(cfg.Mongodb.Collections.VerificationCode),
		),
		limiterimpl.NewLimiterImpl(redisdb.DAO()),
		// 根据配置选择验证码实现
		func() randomcode.RandomCode {
			if cfg.Domain.Config.IsTestEnvironment {
				return randomcode.NewTestRandomCode(cfg.Domain.Config.TestVerificationCode)
			}
			return randomcodeimpl.NewRandomCodeImpl()
		}(),
	)

	models.RegisterCorpAdminAdatper(
		adapter.NewCorpAdminAdapter(app.NewCorpAdminService(repo, linkRepo, userService)),
	)

	interval := cfg.Domain.Config.GetIntervalOfCreatingVC()

	// link
	localCLA := localclaimpl.NewLocalCLAImpl(&cfg.LocalCLA)
	cla, err := claservice.NewCLAService(linkRepo, localCLA, messageimpl.NewMessageImpl())
	if err != nil {
		return err
	}

	models.RegisterCorpSigningAdapter(
		adapter.NewCorpSigningAdapter(
			app.NewCorpSigningService(repo, vcService, interval, linkRepo, cla, userService),
			cfg.Domain.Config.InvalidCorpEmailDomains(),
		),
	)

	models.RegisterEmployeeSigningAdapter(
		adapter.NewEmployeeSigningAdapter(
			app.NewEmployeeSigningService(repo, vcService, interval),
		),
	)

	models.RegisterEmployeeManagerAdapter(
		adapter.NewEmployeeManagerAdapter(app.NewEmployeeManagerService(repo, userService)),
	)

	models.RegisterCorpEmailDomainAdapter(
		adapter.NewCorpEmailDomainAdapter(
			app.NewCorpEmailDomainService(vcService, repo),
			cfg.Domain.Config.InvalidCorpEmailDomains(),
		),
	)

	models.RegisterCorpPDFAdapter(
		adapter.NewCorpPDFAdapter(app.NewCorpPDFService(repo, linkRepo)),
	)

	models.RegisterUserAdapter(
		adapter.NewUserAdapter(
			app.NewUserService(
				userService, loginService, repo, symmetric, ur,
				interval, vcService,
				captchaimpl.NewCaptchaImpl(
					redisdb.DAO(),
					&cfg.Redisdb.Captcha,
				),
				privacyVersion,
			),
		),
	)

	individual := repositoryimpl.NewIndividualSigning(
		mongodb.DAO(cfg.Mongodb.Collections.IndividualSigning),
	)

	// email credential
	ecRepo := repositoryimpl.NewEmailCredential(
		mongodb.DAO(cfg.Mongodb.Collections.EmailCredential),
	)

	echelper := emailcredential.NewEmailCredential(ecRepo, symmetric)

	// smtp
	smtpimpl.RegisterEmailService(echelper.Find)

	models.RegisterSMTPAdapter(
		adapter.NewSMTPAdapter(app.NewSMTPService(vcService, echelper)),
	)

	// access token
	at := accesstokenservice.NewAccessTokenService(
		accesstokenimpl.NewAccessTokenImpl(redisdb.DAO(), &cfg.Redisdb.AccessToken),
		encryptionimpl.NewEncryptionImpl(),
		randombytesimpl.NewRandomBytesImpl(),
	)

	models.RegisterAccessTokenAdapter(
		adapter.NewAccessTokenAdapter(app.NewAccessTokenService(at)),
	)

	// cla confirm token (one-time link for individual CLA update confirmation)
	claConfirmToken := claconfirmtokenimpl.NewCLAConfirmTokenImpl(redisdb.DAO())

	models.RegisterIndividualSigningAdapter(
		adapter.NewIndividualSigningAdapter(app.NewIndividualSigningService(
			vcService,
			cla,
			individual,
			repo,
			linkRepo,
			claConfirmToken,
			interval,
			cfg.Domain.DefaultGracePeriodDays,
		)),
	)

	claAapter := adapter.NewCLAAdapter(
		app.NewCLAService(linkRepo, cla, repo, individual),
		cfg.Domain.MaxSizeOfCLAContent,
		cfg.Domain.FileTypeOfCLAContent,
		cfg.Domain.SourceOfCLAPDF,
		cfg.PDF.PythonBin,
		cfg.Watch.CLAUpdateConfig.PythonRetryTimes,
		cfg.PDF.PDFOutDir,
	)

	models.RegisterCLAAdapter(claAapter)

	models.RegisterLinkAdapter(
		adapter.NewLinkAdapter(
			app.NewLinkService(linkRepo, cla, repo, individual, echelper),
			claAapter,
		),
	)
	// migration
	models.RegisterMigrationAdapter(
		adapter.NewMigrationAdapter(
			app.NewMigrationService(linkRepo, repo, individual, ur, cla, localCLA)),
	)
	// controllers
	controllers.Init(
		&cfg.API,
		repositoryimpl.NewOrg(
			mongodb.DAO(cfg.Mongodb.Collections.Org),
		),
		privacyVersion,
		repositoryimpl.NewPrivacyConsentRecord(
			mongodb.DAO(cfg.Mongodb.Collections.PrivacyConsent),
		),
	)

	controllers.InitVCRateLimiter(
		vcratelimitimpl.NewVCRateLimiter(redisdb.DAO(), &cfg.Redisdb.VCRateLimit),
	)

	controllers.InitPDFRateLimiter(
		pdfratelimitimpl.NewPDFRateLimiter(redisdb.DAO(), &cfg.Redisdb.TemplatePDFRateLimit),
	)

	controllers.InitProgressRateLimiter(
		progressratelimitimpl.NewProgressRateLimiter(redisdb.DAO(), &cfg.Redisdb.ProgressRateLimit),
	)

	// watch
	watch.Start(&cfg.Watch, repo, individual)
	watch.CLAUpdatedWatchStart(linkRepo, localCLA, &cfg.Watch.CLAUpdateConfig, cfg.PDF.PythonBin)
	watch.NotifyAdminWatchStart(&cfg.Watch.SendEmailConfig, linkRepo, repo, individual, claConfirmToken, cfg.API.CLAPlatformURL, cfg.Domain.DefaultGracePeriodDays)

	return nil
}

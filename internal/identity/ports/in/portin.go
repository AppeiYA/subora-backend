package identityin

type IdentityPortIn struct {
	RegisterUserUseCase RegisterUserUseCaseInt
	LoginUserUsecase    LoginUserUsecaseInt
	LogoutUserUsecase   LogoutUsecaseInt
	GetMeUsecase        GetMeUsecaseInt
	RefreshTokenUsecase RefreshTokenUsecaseInt
}

func NewIdentityPortIn(
	registerUserUseCase RegisterUserUseCaseInt,
	loginUserUsecase LoginUserUsecaseInt,
	logoutUserUsecase LogoutUsecaseInt,
	getMeUsecase GetMeUsecaseInt,
	refreshTokenUsecase RefreshTokenUsecaseInt,
) *IdentityPortIn {
	return &IdentityPortIn{
		RegisterUserUseCase: registerUserUseCase,
		LoginUserUsecase:    loginUserUsecase,
		LogoutUserUsecase:   logoutUserUsecase,
		GetMeUsecase:        getMeUsecase,
		RefreshTokenUsecase: refreshTokenUsecase,
	}
}

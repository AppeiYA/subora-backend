package cardhttp

type createOrderRequest struct {
	AmountMinor int64  `json:"amount_minor" binding:"required,gt=0"`
	CardID      string `json:"card_id"`
}

type sandboxTransactionRequest struct {
	AmountMinor int64  `json:"amount_minor" binding:"required,gt=0"`
	Merchant    string `json:"merchant"`
	Outcome     string `json:"outcome"`
}

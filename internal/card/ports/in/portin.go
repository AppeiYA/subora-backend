package cardin

type PortIn struct {
	GetPricing       GetPricingUsecaseInt
	CreateOrder      CreateOrderUsecaseInt
	GetOrder         GetOrderUsecaseInt
	ListCards        ListCardsUsecaseInt
	GetCard          GetCardUsecaseInt
	FreezeCard       FreezeCardUsecaseInt
	UnfreezeCard     UnfreezeCardUsecaseInt
	RevealCard       RevealCardUsecaseInt
	ListCodes        ListCodesUsecaseInt
	ListTransactions ListTransactionsUsecaseInt
	ProcessWebhook   ProcessWebhookUsecaseInt
	PayOrder         PayOrderUsecaseInt
	SandboxTx        SandboxTransactionUsecaseInt
	ActivateCard     ActivateCardUsecaseInt
}

func NewPortIn(
	getPricing GetPricingUsecaseInt,
	createOrder CreateOrderUsecaseInt,
	getOrder GetOrderUsecaseInt,
	listCards ListCardsUsecaseInt,
	getCard GetCardUsecaseInt,
	freezeCard FreezeCardUsecaseInt,
	unfreezeCard UnfreezeCardUsecaseInt,
	revealCard RevealCardUsecaseInt,
	listCodes ListCodesUsecaseInt,
	listTransactions ListTransactionsUsecaseInt,
	processWebhook ProcessWebhookUsecaseInt,
	payOrder PayOrderUsecaseInt,
	sandboxTx SandboxTransactionUsecaseInt,
	activateCard ActivateCardUsecaseInt,
) *PortIn {
	return &PortIn{
		GetPricing:       getPricing,
		CreateOrder:      createOrder,
		GetOrder:         getOrder,
		ListCards:        listCards,
		GetCard:          getCard,
		FreezeCard:       freezeCard,
		UnfreezeCard:     unfreezeCard,
		RevealCard:       revealCard,
		ListCodes:        listCodes,
		ListTransactions: listTransactions,
		ProcessWebhook:   processWebhook,
		PayOrder:         payOrder,
		SandboxTx:        sandboxTx,
		ActivateCard:     activateCard,
	}
}

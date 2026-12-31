package cardhttp

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/authcontext"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
)

func authenticatedUserID(c *gin.Context) (string, bool) {
	userID, ok := authcontext.GetUserID(c)
	if !ok || userID == "" {
		response.Error(c, "missing or invalid authorization header", http.StatusUnauthorized, nil)
		return "", false
	}
	return userID, true
}

func (h *Handler) pricing(c *gin.Context) {
	if _, ok := authenticatedUserID(c); !ok {
		return
	}
	pricing, err := h.portIn.GetPricing.Execute(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "pricing retrieved", http.StatusOK, pricing)
}

func (h *Handler) createOrder(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	var req createOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithDetails(c, "VALIDATION_ERROR", "validation failed", http.StatusBadRequest, response.ValidationErrors(err))
		return
	}
	order, err := h.portIn.CreateOrder.Execute(c.Request.Context(), cardin.CreateOrderRequest{
		UserID:      userID,
		AmountMinor: req.AmountMinor,
		CardID:      req.CardID,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "card order created", http.StatusCreated, order)
}

func (h *Handler) getOrder(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	order, err := h.portIn.GetOrder.Execute(c.Request.Context(), cardin.GetOrderRequest{
		UserID:  userID,
		OrderID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "card order retrieved", http.StatusOK, order)
}

func (h *Handler) listCards(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	cards, err := h.portIn.ListCards.Execute(c.Request.Context(), cardin.ListCardsRequest{UserID: userID})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "cards retrieved", http.StatusOK, cards)
}

func (h *Handler) getCard(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	card, err := h.portIn.GetCard.Execute(c.Request.Context(), cardin.GetCardRequest{
		UserID: userID,
		CardID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "card retrieved", http.StatusOK, card)
}

func (h *Handler) freeze(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	card, err := h.portIn.FreezeCard.Execute(c.Request.Context(), cardin.GetCardRequest{
		UserID: userID,
		CardID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "card frozen", http.StatusOK, card)
}

func (h *Handler) unfreeze(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	card, err := h.portIn.UnfreezeCard.Execute(c.Request.Context(), cardin.GetCardRequest{
		UserID: userID,
		CardID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "card unfrozen", http.StatusOK, card)
}

func (h *Handler) reveal(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	revealed, err := h.portIn.RevealCard.Execute(c.Request.Context(), cardin.RevealCardRequest{
		UserID: userID,
		CardID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "card details retrieved", http.StatusOK, revealed)
}

func (h *Handler) listCodes(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	codes, err := h.portIn.ListCodes.Execute(c.Request.Context(), cardin.ListCodesRequest{
		UserID: userID,
		CardID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "verification codes retrieved", http.StatusOK, codes)
}

func (h *Handler) listTransactions(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	items, err := h.portIn.ListTransactions.Execute(c.Request.Context(), cardin.ListTransactionsRequest{
		UserID: userID,
		CardID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "card transactions retrieved", http.StatusOK, items)
}

func (h *Handler) devPayOrder(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	order, err := h.portIn.PayOrder.Execute(c.Request.Context(), cardin.PayOrderRequest{
		UserID:  userID,
		OrderID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "sandbox payment completed", http.StatusOK, order)
}

func (h *Handler) devTransaction(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	var req sandboxTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithDetails(c, "VALIDATION_ERROR", "validation failed", http.StatusBadRequest, response.ValidationErrors(err))
		return
	}
	tx, err := h.portIn.SandboxTx.Execute(c.Request.Context(), cardin.SandboxTransactionInput{
		UserID:      userID,
		CardID:      c.Param("id"),
		AmountMinor: req.AmountMinor,
		Merchant:    req.Merchant,
		Outcome:     req.Outcome,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "sandbox transaction created", http.StatusOK, tx)
}

func (h *Handler) devActivate(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		return
	}
	card, err := h.portIn.ActivateCard.Execute(c.Request.Context(), cardin.ActivateCardRequest{
		UserID: userID,
		CardID: c.Param("id"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "sandbox card activated", http.StatusOK, card)
}

// WebhookHandler receives signed Vibed webhook events.
type WebhookHandler struct {
	process cardin.ProcessWebhookUsecaseInt
}

func NewWebhookHandler(process cardin.ProcessWebhookUsecaseInt) *WebhookHandler {
	return &WebhookHandler{process: process}
}

func (h *WebhookHandler) Register(engine *gin.Engine) {
	engine.POST("/webhooks/vibed", h.handle)
}

func (h *WebhookHandler) handle(c *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	if err != nil {
		response.Error(c, "invalid webhook body", http.StatusBadRequest, nil)
		return
	}
	err = h.process.Execute(c.Request.Context(), cardin.ProcessWebhookRequest{
		RawBody:   body,
		Signature: c.GetHeader("X-Vibed-Signature"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, "webhook processed", http.StatusOK, nil)
}

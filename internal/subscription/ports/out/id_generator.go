package subscriptionout

type IDGenerator interface {
	GenerateID(prefix string) (string, error)
}

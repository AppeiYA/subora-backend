package cardout

type IDGenerator interface {
	GenerateID(prefix string) (string, error)
}

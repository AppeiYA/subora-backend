package cardin

// PortIn groups the card use cases. The card endpoints are added later, so no
// use case is exposed yet.
type PortIn struct{}

func NewPortIn() *PortIn {
	return &PortIn{}
}

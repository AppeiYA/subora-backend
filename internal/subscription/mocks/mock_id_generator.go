package subscriptionmocks

import subscriptionout "github.com/AppeiYA/subora-backend/internal/subscription/ports/out"

type MockIDGenerator struct {
	GenerateIDFunc func(prefix string) (string, error)
}

func NewMockIDGenerator() *MockIDGenerator {
	return &MockIDGenerator{
		GenerateIDFunc: func(prefix string) (string, error) {
			return prefix + "-generated", nil
		},
	}
}

func (m *MockIDGenerator) GenerateID(prefix string) (string, error) {
	return m.GenerateIDFunc(prefix)
}

var _ subscriptionout.IDGenerator = (*MockIDGenerator)(nil)

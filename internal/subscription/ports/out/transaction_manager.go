package subscriptionout

import "context"

// TransactionManager runs a function inside one database transaction. The
// transaction is stored in the context passed to fn.
type TransactionManager interface {
	WithinTransaction(ctx context.Context, fn func(context.Context) error) error
}

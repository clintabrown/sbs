package postgres

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"

	"github.com/clintabrown/sbs/internal/app/transferworker"
	"github.com/lib/pq"
)

// transientCodes are the PostgreSQL error codes that can succeed on a retry.
var transientCodes = map[string]bool{
	"08000": true, // connection exception
	"08001": true, // SQL client cannot connect
	"08003": true, // connection does not exist
	"08004": true, // server rejected the connection
	"08006": true, // connection failure
	"40001": true, // serialization failure
	"40P01": true, // deadlock detected
	"53300": true, // too many connections
	"57014": true, // query canceled, for example by a statement timeout
	"57P01": true, // admin shutdown
}

// wrapTransient marks an error that can succeed on a retry.
func wrapTransient(err error) error {
	if !isTransient(err) {
		return err
	}

	return fmt.Errorf("%w: %w", transferworker.ErrTransient, err)
}

// isTransient reports whether err is a temporary database or network error.
func isTransient(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, driver.ErrBadConn) {
		return true
	}

	var postgresError *pq.Error
	if errors.As(err, &postgresError) && transientCodes[string(postgresError.Code)] {
		return true
	}

	var netError net.Error

	return errors.As(err, &netError) && netError.Timeout()
}

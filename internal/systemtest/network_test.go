// Package systemtest checks properties of the running environment that no
// single package owns, such as network and database isolation.
package systemtest

import (
	"net"
	"testing"
	"time"
)

// The tests must never be able to reach Claude or any other outside service.
// The address is an IP so that the result does not depend on DNS.
func TestNoInternetAccess(t *testing.T) {
	conn, err := net.DialTimeout("tcp", "1.1.1.1:443", 2*time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("the test container reached the internet")
	}
}

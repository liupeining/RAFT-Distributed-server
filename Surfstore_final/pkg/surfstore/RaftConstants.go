package surfstore

import (
	"fmt"
	"time"
)

var ErrServerCrashedUnreachable = fmt.Errorf("server is crashed or unreachable")
var ErrServerCrashed = fmt.Errorf("server is crashed")
var ErrNotLeader = fmt.Errorf("server is not the leader")

const (
	rpcTimeout    = 300 * time.Millisecond // how long the leader waits for one follower
	retryInterval = 50 * time.Millisecond  // pause before trying to reach a majority again
)

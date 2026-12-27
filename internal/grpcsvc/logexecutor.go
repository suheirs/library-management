// logexecutor.go: the KVStore service on a replicated log (Part III). When
// Log is set, New runs the commands through an executor.LogExecutor instead
// of the single-server queue of Part II. Part III-A; Part III-B refactors it
// into smrapp.go (the service on the SMR library, SMRStore).

// The Book Library service on a replicated log (Part III-A).

package grpcsvc

import (
	"context"

	"google.golang.org/protobuf/proto"

	booklibraryv1 "github.com/your-team/kvs/gen/booklibrary/v1"
	"github.com/your-team/kvs/internal/sm"
	"github.com/your-team/kvs/pkg/smr/executor"
)

// Log, when set before New, is the replicated log the service runs on
// (Part III); nil = a single server (Part II).
var Log executor.Log

// newLogExecutor starts the Part III executor of nodeID on Log, over state.
func newLogExecutor(nodeID string, state *booklibraryv1.State) *executor.LogExecutor[*booklibraryv1.Command, *booklibraryv1.Result] {
	exec := executor.NewLogExecutor(nodeID, Log, commandMarshaling{},
		func(cmd *booklibraryv1.Command) *booklibraryv1.Result { return sm.Execute(state, cmd) })
	go exec.Run(context.Background())
	return exec
}

// commandMarshaling encodes a Command for the log, as protobuf.
type commandMarshaling struct{}

func (commandMarshaling) Marshal(c *booklibraryv1.Command) ([]byte, error) { return proto.Marshal(c) }

func (commandMarshaling) Unmarshal(b []byte) (*booklibraryv1.Command, error) {
	c := &booklibraryv1.Command{}
	return c, proto.Unmarshal(b, c)
}

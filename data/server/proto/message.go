package proto

import (
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
)

type Request struct {
	Sequence  int64  `msgpack:""`
	Module    string `msgpack:"mod"`
	Operation string `msgpack:"op"`
	Data      any    `msgpack:"data"`
}
type Response struct {
	Sequence int64 `msgpack:""`
	Code     any   `msgpack:"code,omitempty"`
	Data     any   `msgpack:"data"`
	Changed  []any `msgpack:"changed,omitempty"`
}
type Push struct {
	SixCampActivityID int64 `json:"-" msgpack:"-"`
	Sequence          int64 `msgpack:""`
	OpCode            int   `msgpack:"opCode"`
	Data              any   `msgpack:"data"`
}

func Refuse(sequence int64, reason string) Response {
	return Response{Sequence: sequence, Code: []any{900001, []any{reason}}, Data: nil}
}

func (q *Request) DecodeMsgpack(d *msgpack.Decoder) error {
	var fields map[string]any
	if err := d.Decode(&fields); err != nil {
		return err
	}
	switch v := fields[""].(type) {
	case int8:
		q.Sequence = int64(v)
	case int16:
		q.Sequence = int64(v)
	case int32:
		q.Sequence = int64(v)
	case int64:
		q.Sequence = v
	case uint8:
		q.Sequence = int64(v)
	case uint16:
		q.Sequence = int64(v)
	case uint32:
		q.Sequence = int64(v)
	case uint64:
		if v > 1<<53-1 {
			return fmt.Errorf("sequence out of range")
		}
		q.Sequence = int64(v)
	default:
		return fmt.Errorf("missing integer sequence")
	}
	q.Module, _ = fields["mod"].(string)
	q.Operation, _ = fields["op"].(string)
	q.Data = fields["data"]
	return nil
}
func (r Response) EncodeMsgpack(e *msgpack.Encoder) error {
	fields := map[string]any{"": r.Sequence, "data": r.Data}
	if r.Code != nil {
		fields["code"] = r.Code
	}
	if len(r.Changed) > 0 {
		fields["changed"] = r.Changed
	}
	return e.Encode(fields)
}
func (p Push) EncodeMsgpack(e *msgpack.Encoder) error {
	return e.Encode(map[string]any{"": p.Sequence, "opCode": p.OpCode, "data": p.Data})
}

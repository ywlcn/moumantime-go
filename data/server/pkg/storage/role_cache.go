package storage

import (
	"errors"
	"fmt"
)

// Fixed-width positive int64 decimal headers compare exactly as strings, even
// above Lua's 2^53 integer precision boundary. Equal versions never overwrite
// payloads or extend TTL; SQL is the only authority that advances the version.
const roleCacheUpdateScript = `
local incoming = ARGV[1]
local old = redis.call('GET', KEYS[1])
if old and #old >= 21 and string.sub(old,21,21) == '\n'
  and string.match(string.sub(old,1,20), '^%d+$') then
  if string.sub(old,1,20) >= string.sub(incoming,1,20) then return 0 end
end
redis.call('SET', KEYS[1], incoming, 'PX', ARGV[2])
return 1
`

func encodeRoleCache(version int64, payload []byte) []byte {
	return append([]byte(fmt.Sprintf("%020d\n", version)), payload...)
}

func decodeRoleCache(value []byte, version int64) ([]byte, error) {
	if version <= 0 || len(value) < 21 || string(value[:21]) != fmt.Sprintf("%020d\n", version) {
		return nil, errors.New("role cache version mismatch")
	}
	return value[21:], nil
}

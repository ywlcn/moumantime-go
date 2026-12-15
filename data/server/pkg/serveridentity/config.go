// Package serveridentity contains immutable deployment identity, separate from
// gameplay brackets, map IDs and round numbers. Its zero value is server 1.
package serveridentity

import (
	"fmt"
	"strconv"
	"strings"
)

type Config struct {
	serverID int64
	groupID  int64
	servers  []int64
}

func validID(id int64) bool { return id > 0 && id <= 2147483647 }

func New(serverID, groupID int64, servers []int64) (Config, error) {
	if !validID(serverID) || !validID(groupID) {
		return Config{}, fmt.Errorf("server-id and group-id must be positive 32-bit integers")
	}
	if len(servers) == 0 {
		servers = []int64{serverID}
	}
	seen := map[int64]bool{}
	for _, id := range servers {
		if !validID(id) || seen[id] {
			return Config{}, fmt.Errorf("server-list must contain unique positive 32-bit integers")
		}
		seen[id] = true
	}
	if !seen[serverID] {
		return Config{}, fmt.Errorf("server-list must include server-id")
	}
	return Config{serverID: serverID, groupID: groupID, servers: append([]int64(nil), servers...)}, nil
}

// Parse uses the current server as the default group member when list is empty.
func Parse(serverID, groupID int64, list string) (Config, error) {
	var ids []int64
	if strings.TrimSpace(list) != "" {
		for _, part := range strings.Split(list, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err != nil {
				return Config{}, fmt.Errorf("invalid server-list integer")
			}
			ids = append(ids, id)
		}
	}
	return New(serverID, groupID, ids)
}

func (c Config) ServerID() int64 {
	if c.serverID == 0 {
		return 1
	}
	return c.serverID
}
func (c Config) GroupID() int64 {
	if c.groupID == 0 {
		return 1
	}
	return c.groupID
}
func (c Config) ServerList() []int64 {
	if len(c.servers) == 0 {
		return []int64{c.ServerID()}
	}
	return append([]int64(nil), c.servers...)
}
func (c Config) ServerName() string {
	return Name(c.ServerID())
}

func Name(serverID int64) string {
	if serverID == 1 {
		return "一区"
	}
	return fmt.Sprintf("%d区", serverID)
}

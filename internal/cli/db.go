package cli

import (
	"os"
	"path/filepath"
)

// defaultDB is the database on a server, where peergate runs as root.
const defaultDB = "/var/lib/peergate/peergate.db"

// ownDB is the default for the commands that people also run on their own
// computer, where only root could write to defaultDB. It then holds the audit log
// of this person.
func ownDB() string { return dbFor(os.Geteuid(), os.UserConfigDir) }

func dbFor(uid int, configDir func() (string, error)) string {
	if uid == 0 {
		return defaultDB
	}
	dir, err := configDir()
	if err != nil {
		return defaultDB
	}
	return filepath.Join(dir, "peergate", "peergate.db")
}

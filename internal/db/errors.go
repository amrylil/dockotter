package db

import (
	"errors"
	"strings"
)

var (
	// ErrNotFound indicates the requested record does not exist.
	ErrNotFound = errors.New("record not found")
	// ErrConflict indicates a unique constraint violation.
	ErrConflict = errors.New("record already exists")
	// ErrLocalNodeProtected indicates the built-in local node cannot be modified or deleted.
	ErrLocalNodeProtected = errors.New("local node cannot be modified or deleted")
	// ErrNodeInUse indicates a node still has assigned projects and cannot be deleted.
	ErrNodeInUse = errors.New("node is still assigned to projects")
	// ErrComposeNameInUse indicates another target on the same node uses the Compose project name.
	ErrComposeNameInUse = errors.New("compose name is already used on this node")
	// ErrWorkDirInUse indicates another target of the project uses the same folder on the same node.
	ErrWorkDirInUse = errors.New("work_dir is already used by another target on this node")
	// ErrRegistryInUse indicates a registry is still selected by projects and cannot be deleted.
	ErrRegistryInUse = errors.New("registry is still used by projects")
	// ErrTargetHasDomains indicates domains are still served through the tunnel of the target.
	ErrTargetHasDomains = errors.New("target still has domains; delete them first")
	// ErrPrimaryTargetProtected indicates the primary target cannot be deleted.
	ErrPrimaryTargetProtected = errors.New("primary target cannot be deleted")
)

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

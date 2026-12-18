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
)

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

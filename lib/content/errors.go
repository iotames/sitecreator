package content

import "errors"

// 领域错误。
var (
	ErrScopeDenied      = errors.New("content: scope denied")
	ErrNotFound         = errors.New("content: not found")
	ErrRevisionConflict = errors.New("content: revision conflict")
	ErrDuplicateKey     = errors.New("content: duplicate key")
	ErrInvalid          = errors.New("content: invalid")
	ErrRightsBlocked    = errors.New("content: rights do not allow this use")
	ErrTransitionDenied = errors.New("content: workflow transition denied")
	ErrLocaleInvalid    = errors.New("content: invalid locale")
)

package game

import "fmt"

type CodeError struct {
	Code    string
	Message string
}

func (e *CodeError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

func Reject(code, msg string) *CodeError {
	return &CodeError{Code: code, Message: msg}
}

func AsCode(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	ce, ok := err.(*CodeError)
	if !ok {
		return "", false
	}
	return ce.Code, true
}

func (e *CodeError) Is(target error) bool {
	t, ok := target.(*CodeError)
	if !ok {
		return false
	}
	return e.Code == t.Code
}

var (
	ErrInsufficientFunds = Reject("insufficient_funds", "insufficient funds")
	ErrPhaseLocked       = Reject("phase_locked", "betting is closed")
	ErrUserLocked        = Reject("user_locked", "user is locked")
	ErrStakeRange        = Reject("stake_out_of_range", "stake out of range")
	ErrDuplicate         = Reject("duplicate", "duplicate client_bet_id")
	ErrUnknownMarket     = Reject("unknown_market", "unknown market")
	ErrNotJoined         = Reject("not_joined", "join a room before betting")
	ErrRoundNotVoidable  = Reject("round_not_voidable", "round cannot be voided")
)

func fmtReject(code, msg string, args ...any) error {
	return Reject(code, fmt.Sprintf(msg, args...))
}

func init() {
	_ = fmtReject
}
